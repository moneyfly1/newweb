package router

import (
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cboard/v2/internal/api/handlers"
	"cboard/v2/internal/api/middleware"
	"cboard/v2/internal/config"
	"cboard/v2/internal/services"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func SetupRouter(cfg *config.Config) *gin.Engine {
	if !cfg.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	// 请求体上限：仅限制 JSON / form-urlencoded（8 MiB），multipart 上传不经过此限制；
	// 必须在 RequestLogger 之前，避免回调日志读取超大 body 造成内存放大。
	r.Use(middleware.JSONBodyLimit(middleware.DefaultJSONBodyLimit))
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.RequestLogger())
	r.Use(gzip.Gzip(
		gzip.DefaultCompression,
		gzip.WithExcludedPathsRegexs([]string{`^/assets/.*`}),
	))

	// CORS
	corsConfig := cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept", "X-CSRF-Token", "X-App-Device-Id"},
		ExposeHeaders:    []string{"Content-Length", "Content-Disposition", "Subscription-Userinfo", "Profile-Title", "Subscription-Title", "Profile-Update-Interval"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
	if len(cfg.CorsOrigins) > 0 {
		corsConfig.AllowOrigins = cfg.CorsOrigins
	} else {
		corsConfig.AllowOrigins = []string{"http://localhost:5173", "http://localhost:3000", "http://localhost:3080", "http://localhost:8000", "http://localhost:9000"}
	}
	r.Use(cors.New(corsConfig))

	api := r.Group("/api/v1")

	// ===== 公开路由（无需认证）=====
	auth := api.Group("/auth")
	{
		auth.POST("/register", middleware.RateLimit(5, time.Minute), handlers.Register)
		auth.POST("/login", middleware.RateLimit(10, time.Minute), handlers.Login)
		auth.POST("/refresh", middleware.RateLimit(10, time.Minute), handlers.RefreshToken)
		auth.POST("/logout", middleware.AuthRequired(), handlers.Logout)
		auth.POST("/verification/send", middleware.RateLimit(3, time.Minute), handlers.SendVerificationCode)
		auth.POST("/verification/verify", middleware.RateLimit(5, time.Minute), handlers.VerifyCode)
		auth.POST("/forgot-password", middleware.RateLimit(3, time.Minute), handlers.ForgotPassword)
		auth.POST("/reset-password", middleware.RateLimit(5, time.Minute), handlers.ResetPassword)
		auth.POST("/telegram", middleware.RateLimit(10, time.Minute), handlers.TelegramLogin)
	}

	// 订阅链接 - token 参数风格（业界标准）
	// 通用订阅（自动识别客户端）：GET /api/v1/client/subscribe?token=TOKEN
	// Clash 订阅：GET /api/v1/client/subscribe?token=TOKEN&type=clash
	// 通用链接：GET /api/v1/client/subscribe?token=TOKEN&type=universal
	subRL := middleware.RateLimit(20, time.Minute)
	api.GET("/client/subscribe", subRL, handlers.GetSubscription)

	// XBoard 兼容订阅入口（与主入口同逻辑）

	api.GET("/client/subscribe/xboard", subRL, handlers.GetClientSubscribeXBoardCompat)
	// 兼容旧订阅地址，旧 token 会映射到当前订阅记录，并继续受订阅状态、到期时间、设备数控制。
	api.GET("/subscribe/:url", subRL, handlers.GetSubscription)
	api.GET("/sub/*path", subRL, handlers.GetSubscription)
	// 更短的中性别名（同一 token）：域名/路径特征被针对性封锁时多一层冗余。
	// nginx 只需反代 /api/，无需额外配置。
	api.GET("/s/:url", subRL, handlers.GetSubscription)

	// 客户端在线心跳（自有客户端 Mclash/MoneyFly/ClashMi 定时上报）
	// 订阅拉取无法反映「此刻是否在用」，在线状态由心跳判定。
	// 无需登录：凭订阅 token + 设备标识（X-App-Device-Id / x-hwid）识别设备。
	hbRL := middleware.RateLimit(60, time.Minute)
	api.POST("/client/heartbeat", hbRL, handlers.ClientHeartbeat)
	api.GET("/client/heartbeat", hbRL, handlers.ClientHeartbeat)

	// 公开配置
	api.GET("/config", handlers.GetPublicConfig)
	api.GET("/packages", handlers.ListPackages)
	api.GET("/packages/:id", handlers.GetPackage)
	api.GET("/announcements", handlers.ListPublicAnnouncements)

	// 支付回调（无需认证，支持 GET 和 POST）
	api.POST("/payment/notify/:type", handlers.PaymentNotify)
	api.GET("/payment/notify/:type", handlers.PaymentNotify)

	// 支付宝同步回调（重定向到前端页面）
	api.GET("/payment/success", handlers.PaymentReturn)
	api.POST("/payment/success", handlers.PaymentReturn)

	api.GET("/payment/methods", handlers.GetPaymentMethods)

	// 邀请码验证（公开）
	api.GET("/invites/validate/:code", handlers.ValidateInviteCode)

	// 软件下载解析（公开）：GitHub Release 直链 + 国内加速镜像 302
	// 下载解析：按 IP 限流（60 次/分钟）。
	// 原来是在 handler 里用一个「全局 50ms 闸门」，任何两个请求挨得近就回 429 ——
	// 页面上有多个下载按钮、用户连点、或两个用户同时点，都会莫名报「请求过于频繁」。
	// GitHub API 结果本身有 30 分钟缓存，这里放开到按 IP 的宽松限制即可。
	downloadRL := middleware.RateLimit(60, time.Minute)
	api.GET("/download/resolve", downloadRL, handlers.ResolveDownload)
	api.GET("/download/gh", downloadRL, handlers.GitHubResolve)
	// 软件版本（公开，前台显示"最新版"）
	api.GET("/software/versions", handlers.SoftwareVersions)

	// ===== 需要认证的路由 =====
	authorized := api.Group("")
	authorized.Use(middleware.AuthRequired(), middleware.CSRFProtection())
	{
		// CSRF token
		authorized.GET("/csrf-token", middleware.GetCSRFToken)
		// 用户
		// 促销活动（用户端）
		authorized.GET("/promotions", handlers.GetActivePromotions)
		authorized.GET("/promotions/participations", handlers.GetMyPromotionParticipations)
		// 知识库（用户端）
		knowledgePublic := authorized.Group("/knowledge")
		{
			knowledgePublic.GET("/categories", handlers.GetKnowledgeCategories)
			knowledgePublic.GET("/articles", handlers.GetKnowledgeArticles)
			knowledgePublic.GET("/articles/:id", handlers.GetKnowledgeArticle)
		}

		// XBoard 兼容（第三方面板/客户端按固定路径读取）
		authorized.GET("/user/info", handlers.GetCurrentUserXBoardCompat)
		authorized.GET("/user/subscribe", handlers.GetUserSubscriptionXBoardCompat)

		users := authorized.Group("/users")
		{
			users.GET("/me", handlers.GetCurrentUser)
			users.PUT("/me", handlers.UpdateCurrentUser)
			users.POST("/change-password", handlers.ChangePassword)
			users.PUT("/preferences", handlers.UpdatePreferences)
			users.GET("/notification-settings", handlers.GetNotificationSettings)
			users.PUT("/notification-settings", handlers.UpdateNotificationSettings)
			users.GET("/privacy-settings", handlers.GetPrivacySettings)
			users.PUT("/privacy-settings", handlers.UpdatePrivacySettings)
			users.GET("/my-level", handlers.GetMyLevel)
			users.GET("/login-history", handlers.GetLoginHistory)
			users.GET("/activities", handlers.GetActivities)
			users.GET("/dashboard-info", handlers.GetDashboardInfo)
			users.GET("/subscription-resets", handlers.GetSubscriptionResets)
			users.GET("/devices", handlers.GetUserDevices)
			users.POST("/bind-telegram", handlers.BindTelegram)
			users.POST("/unbind-telegram", handlers.UnbindTelegram)
		}

		// 订阅
		subs := authorized.Group("/subscriptions")
		{
			subs.GET("/user-subscription", handlers.GetUserSubscription)
			subs.GET("/devices", handlers.GetSubscriptionDevices)
			subs.POST("/reset-subscription", middleware.RateLimit(3, 30*time.Minute), handlers.ResetSubscription)
			subs.POST("/send-subscription-email", handlers.SendSubscriptionEmail)
			subs.DELETE("/devices/:id", handlers.DeleteSubscriptionDevice)
			subs.PUT("/devices/:id/remark", handlers.UpdateDeviceRemark)
		}

		// 订单
		orders := authorized.Group("/orders")
		{
			orders.GET("", handlers.ListOrders)
			orders.POST("", middleware.RateLimit(10, time.Minute), handlers.CreateOrder)
			orders.POST("/custom", middleware.RateLimit(10, time.Minute), handlers.CreateCustomOrder)
			orders.POST("/upgrade/calc", handlers.CalcUpgradePrice)
			orders.POST("/upgrade", middleware.RateLimit(10, time.Minute), handlers.CreateUpgradeOrder)
			orders.POST("/:orderNo/pay", middleware.RateLimit(10, time.Minute), handlers.PayOrder)
			orders.POST("/:orderNo/cancel", handlers.CancelOrder)
			orders.GET("/:orderNo/status", handlers.GetOrderStatus)
		}

		// 支付
		authorized.POST("/payment", middleware.RateLimit(10, time.Minute), handlers.CreatePayment)
		authorized.GET("/payment/status/:id", handlers.GetPaymentStatus)

		// 卡密兑换（添加频率限制防暴力破解）
		authorized.POST("/redeem", middleware.RateLimit(5, time.Minute), handlers.RedeemCode)
		authorized.GET("/redeem/history", handlers.GetRedeemHistory)

		// 节点
		nodes := authorized.Group("/nodes")
		{
			nodes.GET("", handlers.ListNodes)
			nodes.GET("/stats", handlers.GetNodeStats)
			nodes.GET("/:id", handlers.GetNode)
			nodes.POST("/:id/test", handlers.TestNode)
			nodes.POST("/batch-test", handlers.BatchTestNodes)
		}

		// 优惠券（添加频率限制防暴力枚举）
		authorized.POST("/coupons/verify", middleware.RateLimit(10, time.Minute), handlers.VerifyCoupon)
		authorized.GET("/coupons/my", handlers.GetMyCoupons)

		// 通知
		notifs := authorized.Group("/notifications")
		{
			notifs.GET("", handlers.ListNotifications)
			notifs.GET("/unread-count", handlers.GetUnreadCount)
			notifs.PUT("/:id/read", handlers.MarkNotificationRead)
			notifs.PUT("/read-all", handlers.MarkAllNotificationsRead)
			notifs.DELETE("/:id", handlers.DeleteNotification)
		}

		// 工单
		tickets := authorized.Group("/tickets")
		{
			tickets.GET("", handlers.ListTickets)
			tickets.POST("", handlers.CreateTicket)
			tickets.GET("/:id", handlers.GetTicket)
			tickets.POST("/:id/reply", handlers.ReplyTicket)
			tickets.PUT("/:id", handlers.CloseTicket)
			// 附件上传/下载（鉴权：工单所有者或管理员）
			tickets.POST("/attachments", handlers.UploadTicketAttachment)
			tickets.DELETE("/attachments/:attId", handlers.DeleteTicketAttachment)
			tickets.GET("/:id/attachments/:attId", handlers.DownloadTicketAttachment)
		}

		// 设备
		authorized.GET("/devices", handlers.ListDevices)
		authorized.DELETE("/devices/:id", handlers.DeleteDevice)

		// 邀请
		invites := authorized.Group("/invites")
		{
			invites.GET("", handlers.ListInviteCodes)
			invites.POST("", handlers.CreateInviteCode)
			invites.GET("/stats", handlers.GetInviteStats)
			invites.GET("/my-codes", handlers.GetMyCodes)
			invites.DELETE("/:id", handlers.DeleteInviteCode)
		}

		// 充值
		recharge := authorized.Group("/recharge")
		{
			recharge.GET("", handlers.ListRechargeRecords)
			recharge.POST("", middleware.RateLimit(10, time.Minute), handlers.CreateRecharge)
			recharge.GET("/:id/status", handlers.GetRechargeStatus)
			recharge.POST("/:id/pay", middleware.RateLimit(10, time.Minute), handlers.CreateRechargePayment)
			recharge.POST("/:id/cancel", handlers.CancelRecharge)
		}

		// 签到
		authorized.POST("/checkin", handlers.UserCheckIn)
		authorized.GET("/checkin/status", handlers.GetCheckInStatus)
		authorized.GET("/checkin/history", handlers.GetCheckInHistory)

		// 盲盒
		mysteryBox := authorized.Group("/mystery-box")
		{
			mysteryBox.GET("/pools", handlers.ListMysteryBoxPools)
			mysteryBox.POST("/open", handlers.OpenMysteryBox)
			mysteryBox.GET("/history", handlers.GetMysteryBoxHistory)
		}
	}

	// ===== 管理员路由 =====
	admin := api.Group("/admin")
	admin.Use(middleware.AuthRequired(), middleware.AdminRequired(), middleware.IPWhitelist())
	{
		// 仪表盘
		admin.GET("/dashboard", handlers.AdminDashboard)
		admin.GET("/stats", handlers.AdminStats)
		admin.GET("/stats/devices", handlers.AdminDeviceStats)

		// 用户管理
		// GeoIP 管理
		admin.GET("/settings/geoip/status", handlers.GetGeoIPStatus)
		admin.POST("/settings/geoip/reload", handlers.ReloadGeoIP)

		// 促销活动（管理端）
		adminPromos := admin.Group("/promotions")
		adminPromos.Use(middleware.CSRFProtection())
		{
			adminPromos.GET("", handlers.AdminListPromotions)
			adminPromos.POST("", handlers.AdminCreatePromotion)
			adminPromos.PUT("/:id", handlers.AdminUpdatePromotion)
			adminPromos.DELETE("/:id", handlers.AdminDeletePromotion)
		}
		// 知识库（管理端）
		adminKnowledge := admin.Group("/knowledge")
		adminKnowledge.Use(middleware.CSRFProtection())
		{
			adminKnowledge.GET("/categories", handlers.AdminListKnowledgeCategories)
			adminKnowledge.POST("/categories", handlers.AdminCreateKnowledgeCategory)
			adminKnowledge.PUT("/categories/:id", handlers.AdminUpdateKnowledgeCategory)
			adminKnowledge.DELETE("/categories/:id", handlers.AdminDeleteKnowledgeCategory)
			adminKnowledge.GET("/articles", handlers.AdminListKnowledgeArticles)
			adminKnowledge.POST("/articles", handlers.AdminCreateKnowledgeArticle)
			adminKnowledge.PUT("/articles/:id", handlers.AdminUpdateKnowledgeArticle)
			adminKnowledge.DELETE("/articles/:id", handlers.AdminDeleteKnowledgeArticle)
		}

		adminUsers := admin.Group("/users")
		adminUsers.Use(middleware.CSRFProtection())
		{
			adminUsers.GET("", handlers.AdminListUsers)
			adminUsers.POST("", handlers.AdminCreateUser)
			adminUsers.GET("/:id", handlers.AdminGetUser)
			adminUsers.PUT("/:id", handlers.AdminUpdateUser)
			adminUsers.DELETE("/:id", handlers.AdminDeleteUser)
			adminUsers.GET("/:id/custom-nodes", handlers.AdminGetUserCustomNodes)
			adminUsers.GET("/:id/login-limit", handlers.AdminUnlockSuggestion)
			adminUsers.POST("/:id/custom-nodes", handlers.AdminAssignCustomNodeToUser)
			adminUsers.DELETE("/:id/custom-nodes/:nodeId", handlers.AdminUnassignCustomNodeFromUser)
			adminUsers.PUT("/:id/line-type", handlers.AdminUpdateUserLineType)
			adminUsers.POST("/:id/toggle-active", handlers.AdminToggleUserActive)
			adminUsers.POST("/:id/reset-password", handlers.AdminResetUserPassword)
			adminUsers.GET("/abnormal", handlers.AdminGetAbnormalUsers)
			adminUsers.POST("/:id/login-as", handlers.AdminLoginAsUser)
			adminUsers.POST("/batch-action", handlers.AdminBatchUserAction)
			adminUsers.GET("/export", handlers.AdminExportUsersCSV)
			adminUsers.POST("/import", handlers.AdminImportUsersCSV)
			adminUsers.DELETE("/:id/devices/:deviceId", handlers.AdminDeleteUserDevice)
			adminUsers.PUT("/:id/notes", handlers.AdminUpdateUserNotes)
		}

		// 订单管理
		adminOrders := admin.Group("/orders")
		adminOrders.Use(middleware.CSRFProtection())
		{
			adminOrders.GET("", handlers.AdminListOrders)
			adminOrders.GET("/:id", handlers.AdminGetOrder)
			adminOrders.POST("/:id/refund", handlers.AdminRefundOrder)
			adminOrders.POST("/:id/cancel", handlers.AdminCancelOrder)
			adminOrders.POST("/:id/mark-paid", handlers.AdminMarkOrderPaid)
			adminOrders.POST("/:id/complete", handlers.AdminCompleteOrder)
			adminOrders.POST("/batch-action", handlers.AdminBatchOrderAction)
			adminOrders.DELETE("/:id", handlers.AdminDeleteOrder)
		}

		// 套餐管理
		adminPkgs := admin.Group("/packages")
		adminPkgs.Use(middleware.CSRFProtection())
		{
			adminPkgs.GET("", handlers.AdminListPackages)
			adminPkgs.GET("/:id", handlers.AdminGetPackage)
			adminPkgs.POST("", handlers.AdminCreatePackage)
			adminPkgs.PUT("/:id", handlers.AdminUpdatePackage)
			adminPkgs.DELETE("/:id", handlers.AdminDeletePackage)
		}

		// 节点管理
		adminNodes := admin.Group("/nodes")
		adminNodes.Use(middleware.CSRFProtection())
		{
			adminNodes.GET("", handlers.AdminListNodes)
			adminNodes.GET("/:id", handlers.AdminGetNode)
			adminNodes.POST("", handlers.AdminCreateNode)
			adminNodes.PUT("/:id", handlers.AdminUpdateNode)
			adminNodes.DELETE("/:id", handlers.AdminDeleteNode)
			adminNodes.POST("/import", handlers.AdminImportNodes)
			adminNodes.POST("/:id/test", handlers.AdminTestNode)
			adminNodes.POST("/batch-action", handlers.AdminBatchNodeAction)
		}

		// 专线节点
		adminCustomNodes := admin.Group("/custom-nodes")
		adminCustomNodes.Use(middleware.CSRFProtection())
		{
			adminCustomNodes.GET("", handlers.AdminListCustomNodes)
			adminCustomNodes.POST("", handlers.AdminCreateCustomNode)
			adminCustomNodes.PUT("/:id", handlers.AdminUpdateCustomNode)
			adminCustomNodes.DELETE("/:id", handlers.AdminDeleteCustomNode)
			adminCustomNodes.POST("/:id/assign", handlers.AdminAssignCustomNode)
			adminCustomNodes.POST("/batch-assign", handlers.AdminBatchAssignCustomNodes)
			adminCustomNodes.POST("/import-links", handlers.AdminImportCustomNodeLinks)
			adminCustomNodes.POST("/import", handlers.AdminImportCustomNodes)
			// 专线节点「订阅来源」：查看/更换/更新/删除导入用的订阅链接，
			// 并由调度器按间隔自动重新拉取（订阅一变节点就跟着变）
			adminCustomNodes.GET("/sources", handlers.AdminListCustomNodeSources)
			adminCustomNodes.POST("/sources", handlers.AdminCreateCustomNodeSource)
			adminCustomNodes.PUT("/sources/:id", handlers.AdminUpdateCustomNodeSource)
			adminCustomNodes.DELETE("/sources/:id", handlers.AdminDeleteCustomNodeSource)
			adminCustomNodes.POST("/sources/:id/sync", handlers.AdminSyncCustomNodeSource)
			adminCustomNodes.POST("/sources/sync-all", handlers.AdminSyncAllCustomNodeSources)
			adminCustomNodes.POST("/batch-delete", handlers.AdminBatchDeleteCustomNodes)
			adminCustomNodes.GET("/:id/link", handlers.AdminGetCustomNodeLink)
			adminCustomNodes.GET("/:id/users", handlers.AdminGetCustomNodeUsers)
		}

		// 节点自动更新
		configUpdate := admin.Group("/config-update")
		configUpdate.Use(middleware.CSRFProtection())
		{
			configUpdate.GET("/status", handlers.AdminConfigUpdateStatus)
			configUpdate.GET("/config", handlers.AdminGetConfigUpdateConfig)
			configUpdate.PUT("/config", handlers.AdminSaveConfigUpdateConfig)
			configUpdate.POST("/start", handlers.AdminStartConfigUpdate)
			configUpdate.POST("/stop", handlers.AdminStopConfigUpdate)
			configUpdate.GET("/logs", handlers.AdminGetConfigUpdateLogs)
			configUpdate.POST("/logs/clear", handlers.AdminClearConfigUpdateLogs)
		}

		// GitHub 节点文件同步
		githubNodes := admin.Group("/github-nodes")
		githubNodes.Use(middleware.CSRFProtection())
		{
			githubNodes.GET("/status", handlers.AdminGithubNodesStatus)
			githubNodes.POST("/test", handlers.AdminGithubNodesTest)
			githubNodes.POST("/sync", handlers.AdminGithubNodesSync)
			githubNodes.GET("/logs", handlers.AdminGithubNodesLogs)
			githubNodes.POST("/logs/clear", handlers.AdminGithubNodesClearLogs)
		}

		// 订阅管理
		adminSubs := admin.Group("/subscriptions")
		adminSubs.Use(middleware.CSRFProtection())
		{
			adminSubs.GET("", handlers.AdminListSubscriptions)
			adminSubs.GET("/:id", handlers.AdminGetSubscription)
			adminSubs.POST("/:id/reset", handlers.AdminResetSubscription)
			adminSubs.POST("/:id/extend", handlers.AdminExtendSubscription)
			adminSubs.PUT("/:id", handlers.AdminUpdateSubscription)
			adminSubs.POST("/:id/send-email", handlers.AdminSendSubscriptionEmail)
			adminSubs.POST("/:id/set-expire", handlers.AdminSetSubscriptionExpireTime)
			adminSubs.POST("/:id/clear-devices", handlers.AdminClearSubscriptionDevices)
		}

		// 用户完全删除
		admin.DELETE("/users/:id/full", middleware.CSRFProtection(), handlers.AdminDeleteUserFull)

		// 优惠券管理
		adminCoupons := admin.Group("/coupons")
		adminCoupons.Use(middleware.CSRFProtection())
		{
			adminCoupons.GET("", handlers.AdminListCoupons)
			adminCoupons.POST("", handlers.AdminCreateCoupon)
			adminCoupons.PUT("/:id", handlers.AdminUpdateCoupon)
			adminCoupons.DELETE("/:id", handlers.AdminDeleteCoupon)
		}

		// 工单管理
		adminTickets := admin.Group("/tickets")
		adminTickets.Use(middleware.CSRFProtection())
		{
			adminTickets.GET("", handlers.AdminListTickets)
			adminTickets.GET("/:id", handlers.AdminGetTicket)
			adminTickets.PUT("/:id", handlers.AdminUpdateTicket)
			adminTickets.POST("/:id/reply", handlers.AdminReplyTicket)
			// 附件（管理员可上传/删除 pending 附件；下载复用用户端点，管理员同样有权）
			adminTickets.POST("/attachments", handlers.UploadTicketAttachment)
			adminTickets.DELETE("/attachments/:attId", handlers.DeleteTicketAttachment)
		}

		// 用户等级
		adminLevels := admin.Group("/user-levels")
		adminLevels.Use(middleware.CSRFProtection())
		{
			adminLevels.GET("", handlers.AdminListUserLevels)
			adminLevels.POST("", handlers.AdminCreateUserLevel)
			adminLevels.PUT("/:id", handlers.AdminUpdateUserLevel)
			adminLevels.DELETE("/:id", handlers.AdminDeleteUserLevel)
		}

		// 卡密管理
		adminRedeem := admin.Group("/redeem-codes")
		adminRedeem.Use(middleware.CSRFProtection())
		{
			adminRedeem.GET("", handlers.AdminListRedeemCodes)
			adminRedeem.POST("", handlers.AdminCreateRedeemCodes)
			adminRedeem.DELETE("/:id", handlers.AdminDeleteRedeemCode)
		}

		// 邮件队列
		admin.GET("/email-queue", handlers.AdminListEmailQueue)
		admin.POST("/email-queue/:id/retry", middleware.CSRFProtection(), handlers.AdminRetryEmail)
		admin.DELETE("/email-queue/:id", middleware.CSRFProtection(), handlers.AdminDeleteEmail)

		// 软件同步（版本自动检测）
		admin.GET("/software-sync/status", middleware.CSRFProtection(), handlers.SoftwareSyncStatus)
		admin.POST("/software-sync/run", middleware.CSRFProtection(), handlers.SoftwareSyncRun)
		admin.GET("/software-sync/config", middleware.CSRFProtection(), handlers.SoftwareSyncConfigGet)
		admin.POST("/software-sync/config", middleware.CSRFProtection(), handlers.SoftwareSyncConfigSave)
		admin.GET("/software-sync/check", middleware.CSRFProtection(), handlers.SoftwareVersionCheck)

		// 系统设置
		settings := admin.Group("/settings")
		settings.Use(middleware.CSRFProtection())
		{
			settings.GET("", handlers.AdminGetSettings)
			settings.PUT("", handlers.AdminUpdateSettings)
			settings.POST("/test-email", handlers.AdminSendTestEmail)
			settings.POST("/test-telegram", handlers.AdminTestTelegram)
			settings.POST("/test-bark", handlers.AdminTestBark)
			settings.POST("/update-geoip", handlers.AdminUpdateGeoIP)
			settings.GET("/update-geoip/status", handlers.AdminGeoIPUpdateStatus)
			settings.POST("/clean-logs", handlers.AdminCleanOldLogs)
			settings.POST("/backfill-locations", handlers.AdminBackfillLocations)
			settings.GET("/protocol-filter", handlers.AdminGetProtocolFilter)
			settings.PUT("/protocol-filter", handlers.AdminUpdateProtocolFilter)
			// 域名设置 + 一键应用并体检（站点域名 / 订阅专用域名 / 备用域名）
			settings.GET("/domain", handlers.AdminGetDomainSettings)
			settings.POST("/domain/apply", handlers.AdminApplyDomainSettings)
		}

		// 公告
		announcements := admin.Group("/announcements")
		announcements.Use(middleware.CSRFProtection())
		{
			announcements.GET("", handlers.AdminListAnnouncements)
			announcements.POST("", handlers.AdminCreateAnnouncement)
			announcements.PUT("/:id", handlers.AdminUpdateAnnouncement)
			announcements.DELETE("/:id", handlers.AdminDeleteAnnouncement)
		}

		// 统计
		admin.GET("/stats/revenue", handlers.AdminRevenueStats)
		admin.GET("/stats/users", handlers.AdminUserStats)
		admin.GET("/stats/regions", handlers.AdminRegionStats)
		// 设备与客户端使用分析（对齐 myweb：分组分布 + 按用户聚合全部客户端）
		admin.GET("/analytics/device-usage", handlers.AdminDeviceUsageGroups)
		admin.GET("/analytics/device-usage/users", handlers.AdminDeviceUsageUsers)
		admin.POST("/analytics/device-usage/notify-upgrade", handlers.AdminNotifyClientUpgrade)
		admin.GET("/stats/financial", handlers.AdminFinancialReport)
		admin.GET("/stats/financial/export", handlers.AdminExportFinancialReport)
		admin.GET("/stats/payment", handlers.AdminPaymentStats)
		admin.GET("/stats/payment/comparison", handlers.AdminPaymentMethodComparison)
		admin.GET("/stats/payment/analysis", handlers.AdminPaymentAnalysis)

		// 登录限制 / 解封：客户被限流或锁定后，客服可在这里看到并立即解除
		adminSecurity := admin.Group("/security")
		{
			adminSecurity.GET("/login-limits", handlers.AdminListLoginLimits)
			adminSecurity.GET("/lookup", handlers.AdminLookupLoginLimit)
			adminSecurity.POST("/unlock", middleware.CSRFProtection(), handlers.AdminUnlockLogin)
			adminSecurity.POST("/rate-limits/clear", middleware.CSRFProtection(), handlers.AdminClearAllRateLimits)
		}

		// 日志
		admin.DELETE("/logs/:type", middleware.CSRFProtection(), handlers.AdminClearLogs)
		admin.GET("/logs/global-search", handlers.AdminGlobalLogSearch)
		admin.GET("/logs/audit", handlers.AdminAuditLogs)
		admin.GET("/logs/login", handlers.AdminLoginLogs)
		admin.GET("/logs/registration", handlers.AdminRegistrationLogs)
		admin.GET("/logs/subscription", handlers.AdminSubscriptionLogs)
		admin.GET("/logs/balance", handlers.AdminBalanceLogs)
		admin.GET("/logs/commission", handlers.AdminCommissionLogs)
		admin.GET("/logs/system", handlers.AdminSystemLogs)

		// 监控
		admin.GET("/monitoring", handlers.AdminMonitoring)

		// 备份
		admin.POST("/backup", middleware.CSRFProtection(), handlers.AdminCreateBackup)
		admin.GET("/backup", handlers.AdminListBackups)
		admin.POST("/backup/restore", middleware.CSRFProtection(), handlers.AdminRestoreBackup)
		admin.GET("/backup/github", handlers.AdminListGitHubBackups)
		admin.POST("/backup/restore-github", middleware.CSRFProtection(), handlers.AdminRestoreGitHubBackup)
		admin.GET("/backup/upload-status/:taskId", handlers.AdminGetUploadStatus)
		admin.POST("/backup/test-github", middleware.CSRFProtection(), handlers.AdminTestGitHubConnection)

		// 签到管理
		admin.GET("/checkin/stats", handlers.AdminGetCheckInStats)

		// 支付网关管理
		admin.GET("/payment-gateways", handlers.AdminListPaymentGateways)
		admin.GET("/payment-gateways/available", handlers.AdminGetAvailableGateways)
		admin.GET("/payment-gateways/:type", handlers.AdminGetPaymentGateway)
		admin.POST("/payment-gateways/:type/test", middleware.CSRFProtection(), handlers.AdminTestPaymentGateway)

		// 邀请码管理
		adminInvites := admin.Group("/invites")
		adminInvites.Use(middleware.CSRFProtection())
		{
			adminInvites.GET("", handlers.AdminListInviteCodes)
			adminInvites.GET("/stats", handlers.AdminGetInviteStats)
			adminInvites.GET("/relations", handlers.AdminListInviteRelations)
			adminInvites.DELETE("/:id", handlers.AdminDeleteInviteCode)
			adminInvites.POST("/:id/toggle", handlers.AdminToggleInviteCode)
		}

		// 盲盒管理
		adminMysteryBox := admin.Group("/mystery-box")
		adminMysteryBox.Use(middleware.CSRFProtection())
		{
			adminMysteryBox.GET("/pools", handlers.AdminListMysteryBoxPools)
			adminMysteryBox.POST("/pools", handlers.AdminCreateMysteryBoxPool)
			adminMysteryBox.PUT("/pools/:id", handlers.AdminUpdateMysteryBoxPool)
			adminMysteryBox.DELETE("/pools/:id", handlers.AdminDeleteMysteryBoxPool)
			adminMysteryBox.POST("/pools/:id/prizes", handlers.AdminAddPrize)
			adminMysteryBox.PUT("/prizes/:id", handlers.AdminUpdatePrize)
			adminMysteryBox.DELETE("/prizes/:id", handlers.AdminDeletePrize)
			adminMysteryBox.GET("/stats", handlers.AdminGetMysteryBoxStats)
		}
	}

	// 公开节点文件目录（GitHub 节点同步产物），外链: {site_url}/nodes/{filename}
	nodesHandler := serveGithubNodesFile()
	r.GET("/nodes", nodesHandler)
	r.GET("/nodes/*filepath", nodesHandler)

	// Serve frontend static files and SPA fallback
	distPath := filepath.Join("frontend", "dist")
	if _, err := os.Stat(distPath); err == nil {
		assetsPath := filepath.Join(distPath, "assets")
		r.GET("/assets/*filepath", servePrecompressedAsset(assetsPath))
		r.GET("/favicon.ico", func(c *gin.Context) {
			c.Header("Cache-Control", "public, max-age=86400")
			c.File(filepath.Join(distPath, "favicon.ico"))
		})

		// SPA fallback: any route not matched by API or static files serves index.html
		indexHTML := filepath.Join(distPath, "index.html")
		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			// Don't serve index.html for API routes
			if strings.HasPrefix(path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"code": 1, "message": "not found"})
				return
			}
			// 拒绝含路径穿越的请求
			if strings.Contains(path, "..") {
				c.Status(http.StatusNotFound)
				return
			}
			// Ensure SPA shell always updates (avoid stale cached index.html)
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Header("Pragma", "no-cache")
			c.Header("Expires", "0")
			c.File(indexHTML)
		})
	}

	return r
}

// serveGithubNodesFile 公开提供 uploads/nodes 目录下的节点文件（带路径穿越防护）
func serveGithubNodesFile() gin.HandlerFunc {
	root := filepath.Join(config.AppConfig.UploadDir, services.GithubNodesDirName)
	return func(c *gin.Context) {
		requestPath := strings.TrimPrefix(c.Param("filepath"), "/")
		if requestPath == "" || strings.Contains(requestPath, "..") {
			c.Status(http.StatusNotFound)
			return
		}

		fullPath := filepath.Join(root, filepath.Clean(requestPath))
		if !strings.HasPrefix(fullPath, filepath.Clean(root)+string(os.PathSeparator)) {
			c.Status(http.StatusNotFound)
			return
		}
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}

		// 同步每 10 分钟更新一次，不做长缓存
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Content-Type-Options", "nosniff")
		setNodeFileContentType(c, fullPath)
		c.File(fullPath)
	}
}

func setNodeFileContentType(c *gin.Context, path string) {
	ext := strings.ToLower(filepath.Ext(path))
	types := map[string]string{
		".txt":    "text/plain; charset=utf-8",
		".yaml":   "application/yaml; charset=utf-8",
		".yml":    "application/yaml; charset=utf-8",
		".json":   "application/json; charset=utf-8",
		".base64": "text/plain; charset=utf-8",
		".conf":   "text/plain; charset=utf-8",
		".list":   "text/plain; charset=utf-8",
	}
	if ct, ok := types[ext]; ok {
		c.Header("Content-Type", ct)
		return
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		c.Header("Content-Type", ct)
		return
	}
	c.Header("Content-Type", "application/octet-stream")
}

func servePrecompressedAsset(root string) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestPath := strings.TrimPrefix(c.Param("filepath"), "/")
		if requestPath == "" || strings.Contains(requestPath, "..") {
			c.Status(http.StatusNotFound)
			return
		}

		fullPath := filepath.Join(root, filepath.Clean(requestPath))
		if !strings.HasPrefix(fullPath, filepath.Clean(root)+string(os.PathSeparator)) {
			c.Status(http.StatusNotFound)
			return
		}
		if _, err := os.Stat(fullPath); err != nil {
			c.Status(http.StatusNotFound)
			return
		}

		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("Vary", "Accept-Encoding")
		c.Header("X-Content-Type-Options", "nosniff")

		acceptEncoding := c.GetHeader("Accept-Encoding")
		if strings.Contains(acceptEncoding, "br") {
			if serveEncodedAsset(c, fullPath, "br") {
				return
			}
		}
		if strings.Contains(acceptEncoding, "gzip") {
			if serveEncodedAsset(c, fullPath, "gz") {
				return
			}
		}

		setAssetContentType(c, fullPath)
		c.File(fullPath)
	}
}

func serveEncodedAsset(c *gin.Context, originalPath string, encoding string) bool {
	encodedPath := originalPath + "." + encoding
	if _, err := os.Stat(encodedPath); err != nil {
		return false
	}
	if encoding == "br" {
		c.Header("Content-Encoding", "br")
	} else {
		c.Header("Content-Encoding", "gzip")
	}
	setAssetContentType(c, originalPath)
	c.File(encodedPath)
	return true
}

func setAssetContentType(c *gin.Context, path string) {
	if contentType := mime.TypeByExtension(filepath.Ext(path)); contentType != "" {
		c.Header("Content-Type", contentType)
	}
}
