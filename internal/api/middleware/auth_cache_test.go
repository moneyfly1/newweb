package middleware

import (
	"testing"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// P2-1 回归：认证缓存必须可被 InvalidateUserCache 立即清除，
// 否则后台禁用用户后最长 5 分钟仍能拿旧缓存访问。
func TestInvalidateUserCacheClearsCachedUser(t *testing.T) {
	oldDB := database.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	database.DB = db
	t.Cleanup(func() { database.DB = oldDB })

	user := models.User{Username: "cache-test", Email: "cache@test.com", IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	// 预热缓存
	cached, err := getUserByID(user.ID)
	if err != nil {
		t.Fatalf("getUserByID: %v", err)
	}
	if !cached.IsActive {
		t.Fatal("expected active user")
	}

	// 后台禁用（只改库）
	if err := db.Model(&models.User{}).Where("id = ?", user.ID).Update("is_active", false).Error; err != nil {
		t.Fatalf("disable: %v", err)
	}
	// 缓存命中 → 仍看到旧状态（这正是 5 分钟窗口的成因，故必须在写路径清缓存）
	stale, err := getUserByID(user.ID)
	if err != nil {
		t.Fatalf("getUserByID(cached): %v", err)
	}
	if !stale.IsActive {
		t.Fatal("cache should still hold old value before invalidation (test premise broken)")
	}

	InvalidateUserCache(user.ID)
	// 缓存清除后应读到最新库内状态
	fresh, err := getUserByID(user.ID)
	if err != nil {
		t.Fatalf("getUserByID(after invalidate): %v", err)
	}
	if fresh.IsActive {
		t.Fatal("cache not invalidated: still got active user after disable")
	}
	InvalidateUserCache(user.ID)
}
