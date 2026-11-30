package services

import (
	"testing"
	"time"

	"cboard/v2/internal/models"
	"cboard/v2/internal/utils"
)

// P1-2/P1-3 回归：订单过期时若用过余额抵扣，必须先退款再置 expired。
func TestCancelExpiredOrdersRefundsBalanceDeduction(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "expire-u", Email: "expire@test.com", Balance: 100, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	past := time.Now().Add(-time.Hour)
	order := mustCreateOrder(t, db, user.ID)
	order.ExpireTime = &past
	if err := db.Model(order).Update("expire_time", past).Error; err != nil {
		t.Fatalf("set expire: %v", err)
	}
	if _, err := ApplyOrderBalanceDeduction(db, order, 40); err != nil {
		t.Fatalf("deduct: %v", err)
	}
	if got := userBalance(t, db, user.ID); got != 60 {
		t.Fatalf("balance after deduct=%v want 60", got)
	}

	// 另一笔无余额抵扣的过期订单（应照常置过期，不受影响）
	other := &models.Order{OrderNo: "ORD-TEST-2", UserID: user.ID, Amount: 10, Status: models.OrderStatusPending, ExpireTime: &past}
	if err := db.Create(other).Error; err != nil {
		t.Fatalf("create other: %v", err)
	}
	// 一笔未到期的 pending 订单（不应被改状态）
	future := time.Now().Add(time.Hour)
	alive := &models.Order{OrderNo: "ORD-TEST-3", UserID: user.ID, Amount: 10, Status: models.OrderStatusPending, ExpireTime: &future}
	if err := db.Create(alive).Error; err != nil {
		t.Fatalf("create alive: %v", err)
	}

	cancelExpiredOrdersTask()

	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance after expire=%v want 100 (balance deduction must be refunded)", got)
	}
	var expired models.Order
	if err := db.First(&expired, order.ID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if expired.Status != models.OrderStatusExpired {
		t.Fatalf("order status=%s want expired", expired.Status)
	}
	var otherFresh, aliveFresh models.Order
	db.First(&otherFresh, other.ID)
	if otherFresh.Status != models.OrderStatusExpired {
		t.Fatalf("other order status=%s want expired", otherFresh.Status)
	}
	db.First(&aliveFresh, alive.ID)
	if aliveFresh.Status != models.OrderStatusPending {
		t.Fatalf("alive order status=%s want pending", aliveFresh.Status)
	}

	// 幂等：再跑一次调度任务不能重复退款
	cancelExpiredOrdersTask()
	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance after second task=%v want 100 (no double refund)", got)
	}
}

// P1-3：已创建网关支付但订单过期的，只告警、不自动退款（钱可能已收，交给对账）。
func TestCancelExpiredOrdersKeepsGatewayOrderAndAlerts(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "gw-u", Email: "gw@test.com", Balance: 0, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	past := time.Now().Add(-time.Hour)
	txID := "PAY123456"
	order := &models.Order{
		OrderNo: "ORD-GW-1", UserID: user.ID, Amount: 99, Status: models.OrderStatusPending,
		ExpireTime: &past, PaymentTransactionID: &txID,
	}
	if err := db.Create(order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}

	cancelExpiredOrdersTask()

	var fresh models.Order
	if err := db.First(&fresh, order.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if fresh.Status != models.OrderStatusExpired {
		t.Fatalf("status=%s want expired", fresh.Status)
	}
}

// 节点健康检查间隔可配置，默认 15 分钟；非法值回退默认。
func TestNodeHealthCheckIntervalConfigurable(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	utils.InvalidateSettingsCache()
	t.Cleanup(utils.InvalidateSettingsCache)

	if got := nodeHealthCheckInterval(); got != 15*time.Minute {
		t.Fatalf("default interval=%v want 15m", got)
	}

	set := func(v string) {
		db.Where("`key` = ?", "node_health_check_interval_minutes").Delete(&models.SystemConfig{})
		if err := db.Create(&models.SystemConfig{Key: "node_health_check_interval_minutes", Value: v, Category: ""}).Error; err != nil {
			t.Fatalf("create setting: %v", err)
		}
		utils.InvalidateSettingsCache()
	}

	set("30")
	if got := nodeHealthCheckInterval(); got != 30*time.Minute {
		t.Fatalf("configured interval=%v want 30m", got)
	}
	set("0")
	if got := nodeHealthCheckInterval(); got != 15*time.Minute {
		t.Fatalf("zero interval=%v want 15m fallback", got)
	}
}
