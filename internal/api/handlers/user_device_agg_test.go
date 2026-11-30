package handlers

import (
	"testing"
	"time"

	"cboard/v2/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 用户列表「设备 / 客户端」聚合的回归测试：
// 同一客户多台设备、多个客户端（含 Unknown/空值）时，聚合结果要正确 ——
// 设备数、在线数（订阅拉取 24h 窗口 + 自有客户端心跳 3min 窗口）、客户端去重且不把 Unknown 当成客户端名。
//
// 历史：测试原先按「15 分钟窗口」断言，但实现已经拆成两个窗口
// （models.SubscriptionOnlineWindow=24h、models.HeartbeatOnlineWindow=3min，
// 因为第三方客户端无法上报心跳），且 fixture 的 last_access 都在 2 小时内，
// 按新语义自然全部算在线 → 断言过期，这里修正测试而不是改实现。
func TestLoadUserDeviceAggregates(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := db.AutoMigrate(&models.Device{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	uid := int64(7)
	now := time.Now()
	// 超出「订阅拉取在线窗口」（24h）
	stale := now.Add(-models.SubscriptionOnlineWindow - time.Hour)
	strPtr := func(s string) *string { return &s }
	timePtr := func(t time.Time) *time.Time { return &t }

	devices := []models.Device{
		// 在线 1：订阅拉取在 24h 内
		{UserID: &uid, SubscriptionID: 1, SoftwareName: strPtr("Clash Verge"), DeviceName: strPtr("PC"), IsActive: true, LastAccess: now},
		// 在线 2：订阅拉取已超 24h，但自有客户端心跳在 3min 内
		{UserID: &uid, SubscriptionID: 1, SoftwareName: strPtr("Shadowrocket"), DeviceName: strPtr("iPhone"), IsActive: true, LastAccess: stale, LastHeartbeat: timePtr(now.Add(-time.Minute))},
		// 离线：订阅拉取超 24h，心跳过期
		{UserID: &uid, SubscriptionID: 1, SoftwareName: strPtr("Unknown"), DeviceName: strPtr("未知设备"), IsActive: true, LastAccess: stale.Add(-time.Minute), LastHeartbeat: timePtr(now.Add(-models.HeartbeatOnlineWindow - time.Minute))},
		// 离线：订阅拉取超 24h，无心跳
		{UserID: &uid, SubscriptionID: 1, SoftwareName: nil, DeviceName: strPtr("空客户端"), IsActive: true, LastAccess: stale.Add(-2 * time.Minute)},
		// 已删除：不参与任何统计
		{UserID: &uid, SubscriptionID: 1, SoftwareName: strPtr("已删除设备"), IsActive: false, LastAccess: now},
	}
	for i := range devices {
		if err := db.Create(&devices[i]).Error; err != nil {
			t.Fatalf("写入设备失败: %v", err)
		}
	}
	// GORM 对 bool 零值 + `default:true` 会写默认值，删除态设备需显式更新
	if err := db.Model(&models.Device{}).Where("id = ?", devices[4].ID).Update("is_active", false).Error; err != nil {
		t.Fatalf("更新设备状态失败: %v", err)
	}

	agg := loadUserDeviceAggregates(db, []uint{7, 8})
	got := agg[7]
	if got == nil {
		t.Fatal("用户 7 应返回设备聚合")
	}
	if got.count != 4 {
		t.Fatalf("活跃设备数应为 4（不含 is_active=false），实际 %d", got.count)
	}
	if got.online != 2 {
		t.Fatalf("在线数应为 2（订阅拉取窗口内 1 台 + 心跳窗口内 1 台），实际 %d", got.online)
	}
	if len(got.clients) != 2 || got.clients[0] != "Clash Verge" || got.clients[1] != "Shadowrocket" {
		t.Fatalf("客户端去重/排除 Unknown 失败: %v", got.clients)
	}
	if got.lastActive == nil || !got.lastActive.Equal(now) {
		t.Fatalf("最后活跃时间应取最大值，实际 %v", got.lastActive)
	}
	if agg[8] != nil {
		t.Fatal("没有设备的用户不应产生聚合条目")
	}
}
