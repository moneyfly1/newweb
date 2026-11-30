package services

import (
	"testing"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupOrderBalanceTestDB 建立内存 SQLite 并把全局 DB 指过去（测试结束还原）。
func setupOrderBalanceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	oldDB := database.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.Order{},
		&models.BalanceLog{},
		&models.SystemConfig{},
		&models.SystemLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// :memory: 库是「每连接一个独立数据库」：限制单连接，保证 AutoMigrate 与业务查询
	// 走同一连接（否则异步日志等会报 no such table）。
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	database.DB = db
	t.Cleanup(func() { database.DB = oldDB })
	return db
}

func mustCreateOrder(t *testing.T, db *gorm.DB, userID uint) *models.Order {
	t.Helper()
	amount := 100.0
	final := 100.0
	order := &models.Order{
		OrderNo:     "ORD-TEST-1",
		UserID:      userID,
		Amount:      amount,
		FinalAmount: &final,
		Status:      models.OrderStatusPending,
	}
	if err := db.Create(order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	return order
}

func userBalance(t *testing.T, db *gorm.DB, userID uint) float64 {
	t.Helper()
	var user models.User
	if err := db.Select("balance").First(&user, userID).Error; err != nil {
		t.Fatalf("load user: %v", err)
	}
	return user.Balance
}

// 核心回归：同一订单重复调用余额抵扣不能重复扣款（P1-2）。
func TestApplyOrderBalanceDeductionIsIdempotent(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "u1", Email: "u1@test.com", Balance: 100, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	order := mustCreateOrder(t, db, user.ID)

	deducted, err := ApplyOrderBalanceDeduction(db, order, 30)
	if err != nil {
		t.Fatalf("deduct: %v", err)
	}
	if deducted != 30 {
		t.Fatalf("deducted=%v want 30", deducted)
	}
	if got := userBalance(t, db, user.ID); got != 70 {
		t.Fatalf("balance=%v want 70", got)
	}

	// 第二次（模拟客户端重复点击/重试）不得再扣
	deducted, err = ApplyOrderBalanceDeduction(db, order, 30)
	if err != nil {
		t.Fatalf("second deduct: %v", err)
	}
	if deducted != 30 {
		t.Fatalf("second deducted=%v want 30(recorded)", deducted)
	}
	if got := userBalance(t, db, user.ID); got != 70 {
		t.Fatalf("balance after second call=%v want 70 (must not double deduct)", got)
	}

	// 即使换一个抵扣金额，也不得叠加
	deducted, err = ApplyOrderBalanceDeduction(db, order, 10)
	if err != nil {
		t.Fatalf("third deduct: %v", err)
	}
	if deducted != 30 {
		t.Fatalf("third deducted=%v want 30", deducted)
	}
	if got := userBalance(t, db, user.ID); got != 70 {
		t.Fatalf("balance after third call=%v want 70", got)
	}

	// 订单 extra_data 应记录抵扣额
	var fresh models.Order
	if err := db.First(&fresh, order.ID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if got := OrderBalanceDeducted(fresh.ExtraData); got != 30 {
		t.Fatalf("OrderBalanceDeducted=%v want 30", got)
	}

	// 每个订单只记一条抵扣流水
	var logs int64
	db.Model(&models.BalanceLog{}).Where("related_order_id = ? AND change_type = ?", order.ID, "order_balance_deduct").Count(&logs)
	if logs != 1 {
		t.Fatalf("balance logs=%d want 1", logs)
	}
}

func TestApplyOrderBalanceDeductionInsufficientBalance(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "u2", Email: "u2@test.com", Balance: 10, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	order := mustCreateOrder(t, db, user.ID)

	if _, err := ApplyOrderBalanceDeduction(db, order, 30); err != ErrInsufficientBalance {
		t.Fatalf("err=%v want ErrInsufficientBalance", err)
	}
	if got := userBalance(t, db, user.ID); got != 10 {
		t.Fatalf("balance=%v want 10", got)
	}
}

// 事务回滚：抵扣失败（如后续创建交易失败）时余额必须原样保留。
func TestApplyOrderBalanceDeductionRollbackKeepsBalance(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "u3", Email: "u3@test.com", Balance: 100, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	order := mustCreateOrder(t, db, user.ID)

	wantErr := errTestRollback
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := ApplyOrderBalanceDeduction(tx, order, 40); err != nil {
			return err
		}
		return wantErr // 模拟「扣款后创建支付交易失败」
	})
	if err != wantErr {
		t.Fatalf("tx err=%v want %v", err, wantErr)
	}
	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance=%v want 100 (rollback must restore)", got)
	}
}

func TestRefundOrderBalanceDeductionIsIdempotent(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "u4", Email: "u4@test.com", Balance: 100, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	order := mustCreateOrder(t, db, user.ID)
	if _, err := ApplyOrderBalanceDeduction(db, order, 50); err != nil {
		t.Fatalf("deduct: %v", err)
	}

	refunded, err := RefundOrderBalanceDeduction(db, order.ID)
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded != 50 {
		t.Fatalf("refunded=%v want 50", refunded)
	}
	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance=%v want 100", got)
	}

	// 重复退款（取消/过期/补偿三条路径可能并发命中）不得重复入账
	refunded, err = RefundOrderBalanceDeduction(db, order.ID)
	if err != nil {
		t.Fatalf("second refund: %v", err)
	}
	if refunded != 0 {
		t.Fatalf("second refunded=%v want 0", refunded)
	}
	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance after second refund=%v want 100", got)
	}

	// 退款后订单仍保留其他 extra_data（如升级信息）
	var fresh models.Order
	if err := db.First(&fresh, order.ID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if OrderBalanceDeducted(fresh.ExtraData) != 0 {
		t.Fatalf("recorded deducted should be 0 after refund")
	}
	if ParseOrderExtraData(fresh.ExtraData)[orderExtraBalanceRefunded] != true {
		t.Fatalf("balance_refunded marker missing")
	}
}

func TestRefundOrderBalanceDeductionWithoutDeduction(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	user := models.User{Username: "u5", Email: "u5@test.com", Balance: 100, IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	order := mustCreateOrder(t, db, user.ID)
	refunded, err := RefundOrderBalanceDeduction(db, order.ID)
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded != 0 {
		t.Fatalf("refunded=%v want 0", refunded)
	}
	if got := userBalance(t, db, user.ID); got != 100 {
		t.Fatalf("balance=%v want 100", got)
	}
}

// errTestRollback 用于在事务回调里主动返回错误
var errTestRollback = &testRollbackError{}

type testRollbackError struct{}

func (e *testRollbackError) Error() string { return "simulated rollback" }
