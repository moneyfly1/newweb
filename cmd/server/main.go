package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"cboard/v2/internal/api/router"
	"cboard/v2/internal/cache"
	"cboard/v2/internal/config"
	"cboard/v2/internal/database"
	"cboard/v2/internal/models"
	"cboard/v2/internal/services"
	"cboard/v2/internal/utils"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	// 子命令: 重设管理员密码 (供安装脚本菜单「重设管理员密码」调用)
	if len(os.Args) >= 2 && os.Args[1] == "reset-password" {
		runResetPassword()
		return
	}
	// 子命令: 写入域名设置（站点/订阅/备用），供安装脚本在重装时一次配好
	if len(os.Args) >= 2 && os.Args[1] == "set-domain" {
		runSetDomain()
		return
	}

	log.Println("CBoard v2.0 启动中...")

	// 初始化日志系统
	if err := utils.InitLogger(); err != nil {
		log.Printf("初始化日志系统失败: %v", err)
	}
	defer utils.CloseLogger()

	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	log.Printf("项目: %s v%s", cfg.ProjectName, cfg.Version)
	utils.LogInfo("项目: %s v%s", cfg.ProjectName, cfg.Version)

	// 初始化数据库
	if err := database.InitDatabase(cfg); err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}

	// 初始化 Redis 缓存
	if err := database.InitRedis(cfg); err != nil {
		log.Printf("初始化 Redis 失败: %v", err)
	}

	// 自动迁移
	if err := database.AutoMigrate(); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	// 创建默认管理员
	createDefaultAdmin()

	// 确保所有用户都有订阅记录
	ensureUserSubscriptions()

	// 回填节点来源订阅链接（兼容旧数据，source_index -> source_url）
	services.GetConfigUpdateService().BackfillNodeSourceURLs()

	// 启动时清一次订阅 payload 缓存：保证「换了校验规则/修了 bug 之后」不会继续
	// 下发旧代码生成的（可能含不合规节点的）订阅内容。缓存只是加速，清掉无副作用。
	cache.ClearAllSubscriptionCache()

	// 启动节点自动更新定时任务
	services.GetConfigUpdateService().StartSchedule()

	// 启动 GitHub 节点文件定时同步
	services.GetGithubNodesService().StartSchedule()

	// 启动后台任务调度器（邮件队列、订阅过期检查、到期提醒等）
	services.GetScheduler().Start()

	// 初始化可信代理列表（仅在可信代理后才信任 X-Forwarded-For 等头）
	trustedProxies := []string{
		"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128",
		// Cloudflare IPv4
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
		"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
		"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
		"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	}
	utils.SetTrustedProxies(trustedProxies)

	// 设置路由
	r := router.SetupRouter(cfg)

	// 启动 HTTP 服务（graceful shutdown）
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("服务启动: http://%s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务启动失败: %v", err)
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("正在关闭服务...")

	// 停止后台任务
	services.GetScheduler().Stop()
	services.GetConfigUpdateService().Stop()
	services.GetGithubNodesService().StopSchedule()

	// 给活跃请求 10 秒完成
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("服务关闭异常: %v", err)
	}

	// 关闭数据库连接
	database.Close()
	database.CloseRedis()

	log.Println("服务已安全退出")
}

func createDefaultAdmin() {
	db := database.GetDB()
	var count int64
	db.Model(&models.User{}).Where("is_admin = ?", true).Count(&count)
	if count > 0 {
		return
	}

	// 读取 .env 中的 ADMIN_EMAIL，用用户安装时指定的邮箱创建管理员
	adminEmail := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if adminEmail == "" {
		adminEmail = "admin@example.com"
	}

	username := "admin"
	if adminEmail != "admin@example.com" {
		localPart := adminEmail
		if idx := strings.Index(adminEmail, "@"); idx > 0 {
			localPart = strings.ReplaceAll(adminEmail[:idx], ".", "_")
		}
		if len(localPart) > 45 {
			localPart = localPart[:45]
		}
		username = "admin_" + localPart
	}

	randomPass := utils.GenerateRandomString(12)
	hash, err := bcrypt.GenerateFromPassword([]byte(randomPass), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("生成管理员密码失败: %v", err)
		return
	}

	admin := models.User{
		Username:                    username,
		Email:                       adminEmail,
		Password:                    string(hash),
		IsActive:                    true,
		IsVerified:                  true,
		IsAdmin:                     true,
		Theme:                       "light",
		Language:                    "zh-CN",
		Timezone:                    "Asia/Shanghai",
		EmailNotifications:          true,
		AbnormalLoginAlertEnabled:   true,
		PushNotifications:           true,
		DataSharing:                 true,
		Analytics:                   true,
		SpecialNodeSubscriptionType: "both",
	}
	if err := db.Create(&admin).Error; err != nil {
		log.Printf("创建默认管理员失败: %v", err)
		return
	}
	log.Printf("========================================")
	log.Printf("  默认管理员账户已创建")
	log.Printf("  邮箱: %q", adminEmail)
	log.Printf("  初始密码已生成，请使用 --reset-password 命令重置密码")
	log.Printf("  请登录后立即修改密码！")
	log.Printf("========================================")

	// Auto-create subscription for admin
	subURL := utils.GenerateHexToken()
	db.Create(&models.Subscription{
		UserID:          admin.ID,
		SubscriptionURL: subURL,
		DeviceLimit:     3,
		IsActive:        true,
		Status:          "active",
		ExpireTime:      time.Now(),
	})

	log.Printf("已创建默认管理员: %q（请立即修改密码）", adminEmail)
}

// runResetPassword 从命令行参数解析 --email 和 --password，重置管理员密码后退出
func runResetPassword() {
	var email, password string
	for i := 2; i < len(os.Args); i++ {
		if os.Args[i] == "--email" && i+1 < len(os.Args) {
			email = strings.TrimSpace(os.Args[i+1])
			i++
		} else if os.Args[i] == "--password" && i+1 < len(os.Args) {
			password = strings.TrimSpace(os.Args[i+1])
			i++
		}
	}
	if password == "" {
		log.Fatal("请提供 --password 参数")
	}
	if len(password) < 8 {
		log.Fatal("密码至少 8 位")
	}

	// 避免生产环境校验 CORS 导致无法执行
	if os.Getenv("CORS_ORIGINS") == "" {
		_ = os.Setenv("CORS_ORIGINS", "http://localhost")
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if err := database.InitDatabase(cfg); err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	if err := database.AutoMigrate(); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("生成密码哈希失败: %v", err)
	}

	db := database.GetDB()
	var user models.User
	q := db.Model(&models.User{}).Where("is_admin = ?", true)
	if email != "" && email != "admin" {
		q = q.Where("email = ?", email)
	}
	// 先尝试按邮箱精确匹配管理员
	err = q.First(&user).Error
	if err != nil {
		// 指定了邮箱但该邮箱没有管理员
		if email != "" && email != "admin" {
			// 如果存在默认管理员 admin@example.com，替换它而不是新建第二个
			var defaultAdmin models.User
			if db.Where("email = ? AND is_admin = ?", "admin@example.com", true).First(&defaultAdmin).Error == nil {
				// 更新默认管理员的邮箱、用户名和密码，使其变为用户指定的管理员
				localPart := email
				if idx := strings.Index(email, "@"); idx > 0 {
					localPart = strings.ReplaceAll(email[:idx], ".", "_")
				}
				if len(localPart) > 45 {
					localPart = localPart[:45]
				}
				username := "admin_" + localPart
				db.Model(&defaultAdmin).Updates(map[string]interface{}{
					"email":    email,
					"username": username,
					"password": string(hash),
				})
				log.Printf("已将默认管理员替换为 %q 并设置密码", email)
				return
			}

			// 没有任何管理员存在，创建新管理员
			localPart := email
			if idx := strings.Index(email, "@"); idx > 0 {
				localPart = strings.ReplaceAll(email[:idx], ".", "_")
			}
			if len(localPart) > 45 {
				localPart = localPart[:45]
			}
			username := "admin_" + localPart
			user = models.User{
				Username:                    username,
				Email:                       email,
				Password:                    string(hash),
				IsActive:                    true,
				IsVerified:                  true,
				IsAdmin:                     true,
				Theme:                       "light",
				Language:                    "zh-CN",
				Timezone:                    "Asia/Shanghai",
				EmailNotifications:          true,
				AbnormalLoginAlertEnabled:   true,
				PushNotifications:           true,
				DataSharing:                 true,
				Analytics:                   true,
				SpecialNodeSubscriptionType: "both",
			}
			if err := db.Create(&user).Error; err != nil {
				log.Fatalf("创建管理员失败: %v", err)
			}
			subURL := utils.GenerateHexToken()
			db.Create(&models.Subscription{
				UserID:          user.ID,
				SubscriptionURL: subURL,
				DeviceLimit:     3,
				IsActive:        true,
				Status:          "active",
				ExpireTime:      time.Now(),
			})
			log.Printf("已创建管理员 %q 并设置密码", user.Email)
			return
		}
		log.Fatalf("未找到管理员账号（可指定 --email 或留空使用第一个管理员）: %v", err)
	}

	if err := db.Model(&user).Update("password", string(hash)).Error; err != nil {
		log.Fatalf("更新密码失败: %v", err)
	}
	log.Printf("管理员 %q 密码已重置成功", user.Email)
}

func ensureUserSubscriptions() {
	db := database.GetDB()
	// Find all users without a subscription
	var users []models.User
	db.Where("id NOT IN (SELECT user_id FROM subscriptions)").Find(&users)
	for _, user := range users {
		subURL := utils.GenerateHexToken()
		sub := models.Subscription{
			UserID:          user.ID,
			SubscriptionURL: subURL,
			DeviceLimit:     3,
			IsActive:        true,
			Status:          "active",
			ExpireTime:      time.Now(),
		}
		if err := db.Create(&sub).Error; err == nil {
			log.Printf("为用户 %s (ID:%d) 创建了订阅记录", user.Email, user.ID)
		}
	}
}
