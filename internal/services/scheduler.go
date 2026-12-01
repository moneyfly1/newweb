package services

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"
	"cboard/v2/internal/services/software_sync"
	"cboard/v2/internal/utils"

	"gorm.io/gorm"
)

// Scheduler manages all periodic background tasks.
type Scheduler struct {
	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

var (
	scheduler     *Scheduler
	schedulerOnce sync.Once
)

// GetScheduler returns the singleton scheduler instance.
func GetScheduler() *Scheduler {
	schedulerOnce.Do(func() {
		scheduler = &Scheduler{stopCh: make(chan struct{})}
	})
	return scheduler
}

// Start launches all background task loops.
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.running = true
	log.Println("[Scheduler] 后台任务调度器已启动")
	utils.SysInfo("scheduler", "后台任务调度器已启动")

	s.startLoop("EmailQueue", 30*time.Second, processEmailQueueTask)
	// 节点健康检查频率改为后台可配（默认 15 分钟）：5 分钟 × 数百节点会产生明显写放大，
	// 见 review/02-performance.md。修改后需重启生效（ticker 在 Start 时创建）。
	s.startLoop("NodeHealthCheck", nodeHealthCheckInterval(), nodeHealthCheckTask)
	// 专线节点订阅来源：按各来源自己的间隔判断是否到点（每 10 分钟检查一次），
	// 订阅内容一变节点就跟着更新，避免导入的专线节点长期不更新而失效。
	s.startLoop("CustomNodeSync", 10*time.Minute, customNodeSyncTask)
	s.startLoop("SoftwareSync", 1*time.Hour, softwareSyncTask)
	s.startLoop("DeactivateExpired", 30*time.Minute, deactivateExpiredTask)
	s.startLoop("ExpiryCheck", 1*time.Hour, checkExpiryStatusTask)
	s.startLoop("ExpiryReminder", 6*time.Hour, sendExpiryRemindersTask)
	s.startLoop("UnpaidOrderReminder", 1*time.Hour, sendUnpaidOrderRemindersTask)
	s.startLoop("CleanCodes", 2*time.Hour, cleanExpiredCodesTask)
	s.startLoop("CancelExpiredOrders", 2*time.Hour, cancelExpiredOrdersTask)
	s.startLoop("CleanPaymentNonces", 12*time.Hour, cleanPaymentNoncesTask)
	s.startLoop("CleanExpiredTokens", 6*time.Hour, cleanExpiredTokensTask)
	s.startLoop("CleanOldLogs", 1*time.Hour, cleanOldLogsTask)
	s.startLoop("AutoBackup", 30*time.Minute, autoBackupTask)
	// 每小时做一次 SQLite 完整性自检：尽早发现页损坏（本次线上事故即数据库 malformed 导致无法登录/订阅）
	s.startLoop("DBIntegrityCheck", 1*time.Hour, dbIntegrityCheckTask)
}

// Stop gracefully shuts down all background loops.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	close(s.stopCh)
	s.wg.Wait()
	s.running = false
	log.Println("[Scheduler] 后台任务调度器已停止")
}

func (s *Scheduler) startLoop(name string, interval time.Duration, fn func()) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		log.Printf("[Scheduler] 任务 %s 已启动 (间隔 %v)", name, interval)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		safeRun(name, fn)
		for {
			select {
			case <-ticker.C:
				safeRun(name, fn)
			case <-s.stopCh:
				log.Printf("[Scheduler] 任务 %s 已停止", name)
				return
			}
		}
	}()
}

func safeRun(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Scheduler] 任务 %s panic: %v", name, r)
			utils.SysError("scheduler", fmt.Sprintf("任务 %s panic", name), fmt.Sprintf("%v", r))
		}
	}()
	fn()
}

// ==================== Task Implementations ====================

// processEmailQueueTask processes pending emails in the queue.
func processEmailQueueTask() {
	ProcessEmailQueue()
}

// customNodeSyncTask 检查并同步到点的专线订阅来源
func customNodeSyncTask() {
	synced, failed := SyncDueCustomNodeSources()
	if synced > 0 || failed > 0 {
		log.Printf("[CustomNodeSync] 专线订阅同步: 成功 %d 个来源, 失败 %d 个", synced, failed)
	}
}

// nodeHealthCheckTask auto-refreshes active node status (like Xboard's node reporting).
func nodeHealthCheckTask() {
	tested, online := AutoTestActiveNodes()
	if tested > 0 {
		utils.SysInfo("scheduler", fmt.Sprintf("节点健康检查完成: 已测 %d 个, 在线 %d 个", tested, online))
	}
}

// defaultNodeHealthIntervalMinutes 节点健康检查默认间隔（分钟）。
// 原实现硬编码 5 分钟；节点规模上来后（线上 ~571 节点）会产生持续写放大，
// 现改为后台可配 `node_health_check_interval_minutes`，未配置/非法/<=0 时用 15 分钟。
const defaultNodeHealthIntervalMinutes = 15

// nodeHealthCheckInterval 解析节点健康检查间隔（供 Start 与单测使用）。
func nodeHealthCheckInterval() time.Duration {
	minutes := utils.GetIntSetting("node_health_check_interval_minutes", defaultNodeHealthIntervalMinutes)
	if minutes <= 0 {
		minutes = defaultNodeHealthIntervalMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// softwareSyncTask 软件版本自动检测：按配置间隔检查 GitHub 最新版（启用时）
func softwareSyncTask() {
	cfg := software_sync.LoadSyncConfig()
	if !cfg.Enabled {
		return
	}
	software_sync.TriggerAsync()
}

// deactivateExpiredTask marks expired subscriptions as inactive.
func deactivateExpiredTask() {
	db := database.GetDB()
	result := db.Model(&models.Subscription{}).
		Where("is_active = ? AND expire_time < ?", true, time.Now()).
		Updates(map[string]interface{}{"is_active": false, "status": models.SubStatusExpired})
	if result.RowsAffected > 0 {
		log.Printf("[Scheduler] 已停用 %d 个过期订阅", result.RowsAffected)
		utils.SysInfo("scheduler", fmt.Sprintf("已停用 %d 个过期订阅", result.RowsAffected))
	}
}

// checkExpiryStatusTask marks subscriptions expiring within 24h.
func checkExpiryStatusTask() {
	db := database.GetDB()
	db.Model(&models.Subscription{}).
		Where("is_active = ? AND status = ? AND expire_time BETWEEN ? AND ?",
			true, models.SubStatusActive, time.Now(), time.Now().Add(24*time.Hour)).
		Update("status", models.SubStatusExpiring)
}

// expirySubUser 到期提醒订阅信息（包级，供辅助函数复用）
type expirySubUser struct {
	Email      string
	Username   string
	ExpireTime time.Time
	PackageID  *int64
}

// sendExpiryRemindersTask sends reminder emails for expiring subscriptions.
func sendExpiryRemindersTask() {
	db := database.GetDB()

	// 3-day reminder (check a 1-hour window to avoid duplicates)
	now := time.Now()
	var remind3 []expirySubUser
	db.Model(&models.Subscription{}).
		Select("users.email, users.username, subscriptions.expire_time, subscriptions.package_id").
		Joins("JOIN users ON users.id = subscriptions.user_id").
		Where("subscriptions.is_active = ? AND subscriptions.expire_time BETWEEN ? AND ? AND users.email_notifications = ?",
			true, now.Add(72*time.Hour), now.Add(73*time.Hour), true).
		Scan(&remind3)
	pkgMap := loadPackageNames(db, appendPackageIDs(remind3))
	for _, r := range remind3 {
		pkgName := ""
		if r.PackageID != nil {
			pkgName = pkgMap[*r.PackageID]
		}
		if pkgName == "" {
			pkgName = "订阅套餐"
		}
		subject, body := RenderEmail("expiry_reminder", map[string]string{
			"username": r.Username, "days": "3", "expire_time": r.ExpireTime.Format(utils.LayoutDateTimeShort), "package_name": pkgName,
		})
		QueueEmail(r.Email, subject, body, "expiry_reminder")
		go NotifyAdmin("expiry_reminder", map[string]string{
			"username": r.Username, "expire_time": r.ExpireTime.Format(utils.LayoutDateTimeShort), "package_name": pkgName,
		})
	}

	// 1-day reminder
	var remind1 []expirySubUser
	db.Model(&models.Subscription{}).
		Select("users.email, users.username, subscriptions.expire_time, subscriptions.package_id").
		Joins("JOIN users ON users.id = subscriptions.user_id").
		Where("subscriptions.is_active = ? AND subscriptions.expire_time BETWEEN ? AND ? AND users.email_notifications = ?",
			true, now.Add(24*time.Hour), now.Add(25*time.Hour), true).
		Scan(&remind1)
	pkgMap = loadPackageNames(db, appendPackageIDs(remind3, remind1))
	for _, r := range remind1 {
		pkgName := ""
		if r.PackageID != nil {
			pkgName = pkgMap[*r.PackageID]
		}
		if pkgName == "" {
			pkgName = "订阅套餐"
		}
		subject, body := RenderEmail("expiry_reminder", map[string]string{
			"username": r.Username, "days": "1", "expire_time": r.ExpireTime.Format(utils.LayoutDateTimeShort), "package_name": pkgName,
		})
		QueueEmail(r.Email, subject, body, "expiry_reminder")
		go NotifyAdmin("expiry_reminder", map[string]string{
			"username": r.Username, "expire_time": r.ExpireTime.Format(utils.LayoutDateTimeShort), "package_name": pkgName,
		})
	}

	// Expired notice (within last hour)
	var expired []expirySubUser
	db.Model(&models.Subscription{}).
		Select("users.email, subscriptions.expire_time").
		Joins("JOIN users ON users.id = subscriptions.user_id").
		Where("subscriptions.status = ? AND subscriptions.expire_time BETWEEN ? AND ? AND users.email_notifications = ?",
			models.SubStatusExpired, now.Add(-1*time.Hour), now, true).
		Scan(&expired)
	pkgMap = loadPackageNames(db, appendPackageIDs(remind3, remind1, expired))
	for _, r := range expired {
		pkgName := ""
		if r.PackageID != nil {
			pkgName = pkgMap[*r.PackageID]
		}
		if pkgName == "" {
			pkgName = "订阅套餐"
		}
		subject, body := RenderEmail("expiry_notice", map[string]string{
			"username": r.Username, "expire_time": r.ExpireTime.Format(utils.LayoutDateTimeShort), "package_name": pkgName,
		})
		QueueEmail(r.Email, subject, body, "expiry_notice")
	}

	total := len(remind3) + len(remind1) + len(expired)
	if total > 0 {
		log.Printf("[Scheduler] 到期提醒: 3天=%d, 1天=%d, 已过期=%d", len(remind3), len(remind1), len(expired))
		utils.SysInfo("scheduler", fmt.Sprintf("到期提醒: 3天=%d, 1天=%d, 已过期=%d", len(remind3), len(remind1), len(expired)))
	}
}

// cleanExpiredCodesTask removes old verification codes.
func cleanExpiredCodesTask() {
	db := database.GetDB()
	result := db.Where("expires_at < ? OR used = ?", time.Now().Add(-24*time.Hour), 1).
		Delete(&models.VerificationCode{})
	if result.RowsAffected > 0 {
		log.Printf("[Scheduler] 已清理 %d 条过期验证码", result.RowsAffected)
		utils.SysInfo("scheduler", fmt.Sprintf("已清理 %d 条过期验证码", result.RowsAffected))
	}
}

// cancelExpiredOrdersTask cancels pending orders past their expire_time.
// cancelExpiredOrdersTask cancels pending orders past their expire_time.
//
// 修复 review/01-backend.md P1-2/P1-3：
//   - 过期前先把「用余额抵扣过」的订单余额退回（原实现直接置 expired，用户余额白扣）；
//   - 有网关流水但仍是 pending 的过期订单独告警（回调可能晚到/丢失），不自动退款（需对账）；
//   - 状态更新仍是条件 UPDATE（status=pending），不会覆盖并发回调刚置为 paid 的订单。
func cancelExpiredOrdersTask() {
	db := database.GetDB()
	now := time.Now()

	// 1) 退还余额抵扣（幂等；已退过的订单退款函数返回 0，不会重复退）
	var balanceOrders []models.Order
	if err := db.Select("id", "order_no", "user_id", "extra_data").
		Where("status = ? AND expire_time < ? AND extra_data LIKE ?",
			models.OrderStatusPending, now, "%balance_deducted%").
		Find(&balanceOrders).Error; err != nil {
		utils.SysError("scheduler", fmt.Sprintf("查询待过期订单（余额抵扣）失败: %v", err))
	} else {
		for i := range balanceOrders {
			refunded, rerr := RefundOrderBalanceDeduction(db, balanceOrders[i].ID)
			if rerr != nil {
				utils.SysError("scheduler", fmt.Sprintf("过期订单退还余额抵扣失败: order=%s err=%v", balanceOrders[i].OrderNo, rerr))
				continue
			}
			if refunded > 0 {
				utils.SysInfo("scheduler", fmt.Sprintf("过期订单已退还余额抵扣 %.2f 元: order=%s", refunded, balanceOrders[i].OrderNo))
			}
		}
	}

	// 2) 已创建网关支付但未完成支付的过期订单：告警，交由人工/对账任务核验
	var gatewayPending int64
	db.Model(&models.Order{}).
		Where("status = ? AND expire_time < ? AND payment_transaction_id IS NOT NULL AND payment_transaction_id <> ?",
			models.OrderStatusPending, now, "").
		Count(&gatewayPending)
	if gatewayPending > 0 {
		utils.SysWarn("scheduler", fmt.Sprintf("有 %d 个已创建网关支付但已过期的待支付订单，请核对网关流水与回调是否丢失（晚到回调会按支付成功补开通）", gatewayPending))
	}

	// 3) 批量置过期
	result := db.Model(&models.Order{}).
		Where("status = ? AND expire_time < ?", models.OrderStatusPending, now).
		Update("status", models.OrderStatusExpired)
	if result.RowsAffected > 0 {
		log.Printf("[Scheduler] 已取消 %d 个过期订单", result.RowsAffected)
		utils.SysInfo("scheduler", fmt.Sprintf("已取消 %d 个过期订单", result.RowsAffected))
	}
}

// cleanPaymentNoncesTask removes expired payment nonces.
func cleanPaymentNoncesTask() {
	db := database.GetDB()
	result := db.Where("expires_at < ?", time.Now()).Delete(&models.PaymentNonce{})
	if result.Error != nil {
		log.Printf("[Scheduler] 清理支付 nonce 失败: %v", result.Error)
		utils.SysError("scheduler", "清理支付 nonce 失败", result.Error.Error())
		return
	}
	if result.RowsAffected > 0 {
		log.Printf("[Scheduler] 已清理 %d 条过期支付 nonce", result.RowsAffected)
	}
}

// sendUnpaidOrderRemindersTask sends reminders for orders pending 15+ minutes.
func sendUnpaidOrderRemindersTask() {
	db := database.GetDB()
	now := time.Now()

	type orderUser struct {
		OrderNo     string
		UserID      uint
		Username    string
		Email       string
		Amount      float64
		FinalAmount *float64
		PackageID   uint
	}

	var orders []orderUser
	db.Model(&models.Order{}).
		Select("orders.order_no, orders.user_id, users.username, users.email, orders.amount, orders.final_amount, orders.package_id").
		Joins("JOIN users ON users.id = orders.user_id").
		Where("orders.status = ? AND orders.created_at BETWEEN ? AND ? AND users.email_notifications = ?",
			models.OrderStatusPending, now.Add(-20*time.Minute), now.Add(-15*time.Minute), true).
		Scan(&orders)

	// 批量加载所有涉及的套餐名称，避免循环内逐条查询
	pkgMap := make(map[uint]string)
	if len(orders) > 0 {
		var pkgIDs []uint
		for _, o := range orders {
			pkgIDs = append(pkgIDs, o.PackageID)
		}
		var pkgs []models.Package
		db.Where("id IN ?", pkgIDs).Select("id, name").Find(&pkgs)
		for _, p := range pkgs {
			pkgMap[p.ID] = p.Name
		}
	}

	for _, o := range orders {
		amount := o.Amount
		if o.FinalAmount != nil {
			amount = *o.FinalAmount
		}
		pkgName := pkgMap[o.PackageID]
		if pkgName == "" {
			pkgName = "未知套餐"
		}
		subject, body := RenderEmail("unpaid_order", map[string]string{
			"username": o.Username, "order_no": o.OrderNo, "package_name": pkgName,
			"amount": fmt.Sprintf("%.2f", amount),
		})
		QueueEmail(o.Email, subject, body, "unpaid_order")
		go NotifyAdmin("unpaid_order", map[string]string{
			"order_no": o.OrderNo,
			"username": o.Username,
			"amount":   fmt.Sprintf("%.2f", amount),
		})
	}

	if len(orders) > 0 {
		log.Printf("[Scheduler] 未付款订单提醒: %d 条", len(orders))
		utils.SysInfo("scheduler", fmt.Sprintf("未付款订单提醒: %d 条", len(orders)))
	}
}

// cleanExpiredTokensTask removes expired JWT tokens from the blacklist.
func cleanExpiredTokensTask() {
	db := database.GetDB()
	result := db.Where("expires_at < ?", time.Now()).Delete(&models.TokenBlacklist{})
	if result.RowsAffected > 0 {
		log.Printf("[Scheduler] 已清理 %d 条过期令牌", result.RowsAffected)
	}
}

var lastLogCleanTime time.Time

// cleanOldLogsTask removes log records older than the configured retention period.
// 受系统设置控制：log_auto_clean_enabled（总开关）+ log_clean_interval_hours（自动清理间隔小时）
func cleanOldLogsTask() {
	// 总开关：关闭时跳过
	if !utils.IsBoolSettingDefault("log_auto_clean_enabled", true) {
		return
	}
	// 间隔控制：距上次清理不足配置间隔时跳过
	intervalHours := utils.GetIntSetting("log_clean_interval_hours", 24)
	if intervalHours <= 0 {
		intervalHours = 24
	}
	if !lastLogCleanTime.IsZero() && time.Since(lastLogCleanTime) < time.Duration(intervalHours)*time.Hour {
		return
	}
	lastLogCleanTime = time.Now()

	retentionDays := utils.GetIntSetting("log_retention_days", 90)
	if retentionDays <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	db := database.GetDB()
	totalDeleted := int64(0)

	// 使用 models.RetentionLogTables 单一清单（含各自时间列），
	// 与后台手动清理(AdminCleanOldLogs)保持一致，避免两处维护分叉。
	for _, t := range models.RetentionLogTables {
		result := db.Where(t.TimeColumn+" < ?", cutoff).Delete(t.Model)
		if result.Error != nil {
			log.Printf("[Scheduler] 清理 %s 失败: %v", t.Table, result.Error)
			continue
		}
		if result.RowsAffected > 0 {
			totalDeleted += result.RowsAffected
		}
	}

	// Also clean old file-based logs
	cleanOldLogFiles(retentionDays)

	if totalDeleted > 0 {
		log.Printf("[Scheduler] 日志清理完成: 共删除 %d 条 %d 天前的记录", totalDeleted, retentionDays)
		utils.SysInfo("scheduler", fmt.Sprintf("日志清理完成: 共删除 %d 条 %d 天前的记录", totalDeleted, retentionDays))
	}
}

// cleanOldLogFiles removes app log files older than the given number of days.
func cleanOldLogFiles(retentionDays int) {
	logDir := "logs"
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	deleted := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Match app-YYYY-MM-DD.log pattern
		if !strings.HasPrefix(name, "app-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		dateStr := strings.TrimSuffix(strings.TrimPrefix(name, "app-"), ".log")
		fileDate, err := time.Parse(utils.LayoutDate, dateStr)
		if err != nil {
			continue
		}
		if fileDate.Before(cutoff) {
			filePath := filepath.Join(logDir, name)
			if err := os.Remove(filePath); err == nil {
				deleted++
			}
		}
	}
	if deleted > 0 {
		log.Printf("[Scheduler] 已清理 %d 个过期日志文件", deleted)
	}
}

// dbIntegrityCheckTask 定期执行 PRAGMA quick_check。
// 页面级损坏在 SQLite 里不会立刻报错，往往等到某次写入/读取才暴露（表现为登录/订阅 500）；
// 每小时自检可以把「发现时间」提前到小时级，并通过 SysWarn 提醒管理员。
func dbIntegrityCheckTask() {
	var result string
	if err := database.GetDB().Raw("PRAGMA quick_check").Scan(&result).Error; err != nil {
		utils.SysWarn("database", fmt.Sprintf("数据库完整性检查执行失败: %v", err))
		return
	}
	if result != "ok" {
		if len(result) > 300 {
			result = result[:300]
		}
		utils.SysWarn("database", "数据库完整性检查发现异常（请尽快从 backups 恢复）: "+result)
		return
	}
	log.Printf("[DBIntegrity] quick_check ok")
}

var lastAutoBackupDate string

// autoBackupTask checks if auto backup is enabled and if it's time to run.
func autoBackupTask() {
	if !utils.IsBoolSetting("backup_auto_enabled") {
		return
	}

	settings := utils.GetSettings("backup_auto_time")
	autoTime := settings["backup_auto_time"]
	if autoTime == "" {
		autoTime = "03:00"
	}

	now := time.Now()
	today := now.Format(utils.LayoutDate)

	if lastAutoBackupDate == today {
		return
	}

	parts := strings.SplitN(autoTime, ":", 2)
	if len(parts) != 2 {
		return
	}
	// 解析失败时保持默认 03:00，但要留下告警：否则后台把时间填错（例如 "3点:0"）
	// 会被静默当成 03:00，备份在用户没预期的时间点执行，谁也查不出原因。
	hour, minute := 3, 0
	parsedHour, errHour := strconv.Atoi(strings.TrimSpace(parts[0]))
	parsedMinute, errMinute := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errHour != nil || errMinute != nil || parsedHour < 0 || parsedHour > 23 || parsedMinute < 0 || parsedMinute > 59 {
		utils.SysWarn("backup", fmt.Sprintf("自动备份时间配置无效: %q，已按默认 03:00 执行（正确格式如 03:30）", autoTime))
	} else {
		hour, minute = parsedHour, parsedMinute
	}

	targetTime := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if now.Before(targetTime) {
		return
	}
	// 原逻辑只允许在 target+35 分钟窗口内执行：一旦服务在窗口后才启动
	// （升级、事故恢复、迁移），当天就不会再备份，可能连续多天没有可用恢复点。
	// 现在改为「当天尚未备份就补一次」，仍由 lastAutoBackupDate 保证每天最多一次。
	if now.After(targetTime.Add(35*time.Minute)) && lastAutoBackupDate == today {
		return
	}

	log.Printf("[AutoBackup] 开始自动备份...")
	utils.SysInfo("backup", "自动备份任务开始执行")

	result, err := PerformBackup()
	if err != nil {
		log.Printf("[AutoBackup] 自动备份失败: %v", err)
		utils.SysError("backup", "自动备份失败", err.Error())
		return
	}

	lastAutoBackupDate = today
	log.Printf("[AutoBackup] 自动备份完成: %s (%.2f MB)", result.Filename, float64(result.ZipSize)/1024/1024)
	utils.SysInfo("backup", fmt.Sprintf("自动备份完成: %s (%.2f MB)", result.Filename, float64(result.ZipSize)/1024/1024))

	go UploadBackupToGitHub(result.ZipPath)
}

// appendPackageIDs 收集多个到期订阅列表的 PackageID（去重）
func appendPackageIDs(lists ...[]expirySubUser) []*int64 {
	seen := make(map[int64]bool)
	var out []*int64
	for _, list := range lists {
		for _, r := range list {
			if r.PackageID != nil && !seen[*r.PackageID] {
				seen[*r.PackageID] = true
				out = append(out, r.PackageID)
			}
		}
	}
	return out
}

// loadPackageNames 批量查询套餐名称，返回 packageID → name 映射
func loadPackageNames(db *gorm.DB, pkgIDs []*int64) map[int64]string {
	result := make(map[int64]string)
	if len(pkgIDs) == 0 {
		return result
	}
	ids := make([]int64, 0, len(pkgIDs))
	for _, id := range pkgIDs {
		ids = append(ids, *id)
	}
	var pkgs []models.Package
	db.Where("id IN ?", ids).Select("id, name").Find(&pkgs)
	for _, p := range pkgs {
		result[int64(p.ID)] = p.Name
	}
	return result
}
