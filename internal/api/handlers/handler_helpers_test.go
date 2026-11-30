package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"
	"cboard/v2/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupHandlerHelpersTestDB 建立内存 SQLite（单连接，避免 :memory: 每连接一个库）并指向全局。
func setupHandlerHelpersTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	oldDB := database.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Subscription{}, &models.Device{}, &models.Node{},
		&models.Package{}, &models.AuditLog{}, &models.SubscriptionLog{}, &models.SystemLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	database.DB = db
	t.Cleanup(func() { database.DB = oldDB })
	return db
}

func TestParseIDParamValue(t *testing.T) {
	gin.SetMode(gin.TestMode)

	c, w := newTestContext(http.MethodGet, "/x", "", gin.Params{{Key: "id", Value: "42"}})
	id, ok := parseIDParamValue(c, "id", "无效的ID")
	if !ok || id != 42 {
		t.Fatalf("id=%d ok=%v want 42/true", id, ok)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("成功解析时不应写回响应, status=%d", w.Code)
	}

	c, w = newTestContext(http.MethodGet, "/x", "", gin.Params{{Key: "id", Value: "abc"}})
	if _, ok := parseIDParamValue(c, "id", "无效的ID"); ok {
		t.Fatal("非法 id 应返回 ok=false")
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "无效的ID") {
		t.Fatalf("非法 id 应写回 400/文案, status=%d body=%s", w.Code, w.Body.String())
	}

	// 参数缺失同样按非法处理（保持原 strconv 行为：空串 ParseUint 失败）
	c, _ = newTestContext(http.MethodGet, "/x", "", nil)
	if _, ok := parseIDParamValue(c, "id", "无效的ID"); ok {
		t.Fatal("缺少 id 参数应返回 ok=false")
	}
}

func TestFilterAllowedUpdates(t *testing.T) {
	req := map[string]interface{}{
		"name":        "n",
		"description": nil, // null 必须剔除
		"unknown":     "x", // 非白名单必须剔除
		"is_active":   true,
	}
	got := filterAllowedUpdates(req, map[string]bool{"name": true, "description": true, "is_active": true})
	if len(got) != 2 || got["name"] != "n" || got["is_active"] != true {
		t.Fatalf("过滤结果错误: %v", got)
	}
	if _, exists := got["description"]; exists {
		t.Fatal("null 字段必须剔除")
	}
	if empty := filterAllowedUpdates(map[string]interface{}{"x": 1, "y": nil}, map[string]bool{"y": true}); len(empty) != 0 {
		t.Fatalf("全部被过滤时应为空 map: %v", empty)
	}
}

func TestCurrentUserDevices(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	sub := models.Subscription{UserID: 7, SubscriptionURL: "tok-7", DeviceLimit: 3, IsActive: true, Status: models.SubStatusActive,
		ExpireTime: time.Now().Add(time.Hour)}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatalf("create sub: %v", err)
	}
	var inactive models.Device
	for i, d := range []models.Device{
		{SubscriptionID: sub.ID, IsActive: true, DeviceName: strPtrForTest("a")},
		{SubscriptionID: sub.ID, IsActive: true, DeviceName: strPtrForTest("b")},
		{SubscriptionID: sub.ID, IsActive: false, DeviceName: strPtrForTest("inactive")},
	} {
		d := d
		if err := db.Create(&d).Error; err != nil {
			t.Fatalf("create device: %v", err)
		}
		if i == 2 {
			inactive = d
		}
	}
	// GORM 对 bool 零值 + default:true 会写默认值，删除态设备需显式更新
	if err := db.Model(&models.Device{}).Where("id = ?", inactive.ID).Update("is_active", false).Error; err != nil {
		t.Fatalf("update inactive: %v", err)
	}
	devices, hasSub := currentUserDevices(7)
	if !hasSub || len(devices) != 2 {
		t.Fatalf("应返回 2 台在用设备且 hasSub=true，实际 hasSub=%v len=%d", hasSub, len(devices))
	}
	// 无订阅用户：hasSub=false（接口按历史行为返回空数组）
	if _, hasSub := currentUserDevices(8); hasSub {
		t.Fatal("无订阅用户应返回 hasSub=false")
	}
}

func strPtrForTest(s string) *string { return &s }

func TestLoadNodeForConnectivityTest(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	gin.SetMode(gin.TestMode)
	cfg := "ss://YWVzLTEyOC1nY206c2VjcmV0@example.com:8388#n"
	node := models.Node{Name: "n1", Type: "ss", Config: &cfg, IsActive: true}
	if err := db.Create(&node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	noCfg := models.Node{Name: "n2", Type: "ss", IsActive: true}
	if err := db.Create(&noCfg).Error; err != nil {
		t.Fatalf("create node2: %v", err)
	}

	c, _ := newTestContext(http.MethodPost, "/x", "", gin.Params{{Key: "id", Value: uintToStr(node.ID)}})
	got, ok := loadNodeForConnectivityTest(c)
	if !ok || got == nil || got.ID != node.ID {
		t.Fatalf("加载节点失败: ok=%v got=%+v", ok, got)
	}

	c, w := newTestContext(http.MethodPost, "/x", "", gin.Params{{Key: "id", Value: "99999"}})
	if _, ok := loadNodeForConnectivityTest(c); ok {
		t.Fatal("不存在的节点应返回 ok=false")
	}
	if w.Code != http.StatusNotFound {
		t.Fatalf("不存在节点应 404，实际 %d", w.Code)
	}

	// 无配置节点
	c, w = newTestContext(http.MethodPost, "/x", "", gin.Params{{Key: "id", Value: uintToStr(noCfg.ID)}})
	if _, ok := loadNodeForConnectivityTest(c); ok {
		t.Fatal("无配置节点应返回 ok=false")
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "节点无配置信息") {
		t.Fatalf("无配置应 400/文案，实际 %d %s", w.Code, w.Body.String())
	}

	// 非法 id
	c, w = newTestContext(http.MethodPost, "/x", "", gin.Params{{Key: "id", Value: "abc"}})
	if _, ok := loadNodeForConnectivityTest(c); ok || w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "无效的节点ID") {
		t.Fatalf("非法 id 应 400/文案，实际 %d %s", w.Code, w.Body.String())
	}
}

func uintToStr(v uint) string { return strings.TrimSpace(jsonNumber(v)) }

func jsonNumber(v uint) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestSaveNodeTestResult(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	node := models.Node{Name: "n1", Type: "ss", IsActive: true}
	if err := db.Create(&node).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	now := time.Now()
	if err := saveNodeTestResult(db, &node, 88, true, now); err != nil {
		t.Fatalf("save: %v", err)
	}
	var fresh models.Node
	if err := db.First(&fresh, node.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if fresh.Status != models.NodeStatusOnline || fresh.Latency != 88 || fresh.LastTest == nil {
		t.Fatalf("回写结果异常: status=%s latency=%d last_test=%v", fresh.Status, fresh.Latency, fresh.LastTest)
	}
	// 不可达 → 离线
	if err := saveNodeTestResult(db, &node, 0, false, now); err != nil {
		t.Fatalf("save offline: %v", err)
	}
	db.First(&fresh, node.ID)
	if fresh.Status != models.NodeStatusOffline {
		t.Fatalf("不可达应写离线，实际 %s", fresh.Status)
	}
}

func TestUserExistsBy(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	user := models.User{Username: "u1", Email: "u1@test.com", IsActive: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if !userExistsBy(db, "username", "u1") || !userExistsBy(db, "email", "u1@test.com") {
		t.Fatal("已存在用户应返回 true")
	}
	if userExistsBy(db, "username", "nope") || userExistsBy(db, "email", "nope@test.com") {
		t.Fatal("不存在用户应返回 false")
	}
}

func TestHashPasswordOrAbort(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// 正常密码 → 哈希可校验
	c, _ := newTestContext(http.MethodPost, "/x", "", nil)
	hashed, ok := hashPasswordOrAbort(c, "abc123")
	if !ok || hashed == "" || !utils.CheckPassword("abc123", hashed) {
		t.Fatalf("密码哈希失败: ok=%v", ok)
	}
	// bcrypt 对 >72 字节密码返回错误 → 必须写回 500 且 ok=false
	c, w := newTestContext(http.MethodPost, "/x", "", nil)
	if _, ok := hashPasswordOrAbort(c, strings.Repeat("a", 73)); ok {
		t.Fatal("超长密码应返回 ok=false")
	}
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "密码加密失败") {
		t.Fatalf("超长密码应 500/文案，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---------- handler 级行为等价测试 ----------

func TestAdminUpdatePackageAllowedFieldsBehaviour(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	gin.SetMode(gin.TestMode)
	pkg := models.Package{Name: "旧名字", Price: 10, DurationDays: 30, DeviceLimit: 3, IsActive: true}
	if err := db.Create(&pkg).Error; err != nil {
		t.Fatalf("create package: %v", err)
	}
	r := gin.New()
	r.PUT("/pkg/:id", AdminUpdatePackage)

	// 合法字段 + 未知字段 + null：只更新合法字段
	body := `{"name":"新名字","unknown":"x","description":null}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/pkg/"+uintToStr(pkg.ID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var fresh models.Package
	db.First(&fresh, pkg.ID)
	if fresh.Name != "新名字" {
		t.Fatalf("name=%q want 新名字", fresh.Name)
	}

	// 全部无效字段 → 400 + 原文案
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/pkg/"+uintToStr(pkg.ID), bytes.NewBufferString(`{"unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "无有效更新字段") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}

	// 非法 id → 400 + 原文案
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/pkg/abc", bytes.NewBufferString(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "无效的套餐ID") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAdminUpdateSubscriptionExpireTimeBehaviour(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	gin.SetMode(gin.TestMode)
	sub := models.Subscription{UserID: 9, SubscriptionURL: "tok-9", DeviceLimit: 3, IsActive: true,
		Status: models.SubStatusActive, ExpireTime: time.Now().Add(24 * time.Hour)}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatalf("create sub: %v", err)
	}
	r := gin.New()
	r.PUT("/sub/:id", AdminUpdateSubscription)

	// 合法 expire_time → 解析后写库，并同步 status/is_active
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/sub/"+uintToStr(sub.ID),
		bytes.NewBufferString(`{"expire_time":"2029-01-01T00:00:00.000Z","unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var fresh models.Subscription
	db.First(&fresh, sub.ID)
	want, _ := parseExpireTimeParam("2029-01-01T00:00:00.000Z")
	if !fresh.ExpireTime.Equal(want) {
		t.Fatalf("expire_time=%v want %v", fresh.ExpireTime, want)
	}
	if fresh.Status != models.SubStatusActive || !fresh.IsActive {
		t.Fatalf("status=%s is_active=%v", fresh.Status, fresh.IsActive)
	}

	// 非法 expire_time → 400（不能静默跳过）
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/sub/"+uintToStr(sub.ID),
		bytes.NewBufferString(`{"expire_time":"tomorrow"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 expire_time 应 400，实际 %d %s", w.Code, w.Body.String())
	}

	// 全部无效 → 400 + 原文案
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/sub/"+uintToStr(sub.ID), bytes.NewBufferString(`{"unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "没有可更新的字段") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestUserDeviceEndpointsReturnSamePayload(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	gin.SetMode(gin.TestMode)
	sub := models.Subscription{UserID: 7, SubscriptionURL: "tok-7", DeviceLimit: 3, IsActive: true,
		Status: models.SubStatusActive, ExpireTime: time.Now().Add(time.Hour)}
	db.Create(&sub)
	dev := models.Device{SubscriptionID: sub.ID, IsActive: true}
	db.Create(&dev)

	r := gin.New()
	handlerA := func(c *gin.Context) { c.Set("user_id", uint(7)); GetSubscriptionDevices(c) }
	handlerB := func(c *gin.Context) { c.Set("user_id", uint(7)); GetUserDevices(c) }
	r.GET("/a", handlerA)
	r.GET("/b", handlerB)

	get := func(path string) string {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if a, b := get("/a"), get("/b"); a != b {
		t.Fatalf("两个设备接口输出不一致:\nA=%s\nB=%s", a, b)
	}
}

// ---- bindJSONOrBadRequest：两种历史文案的行为等价 ----

func TestBindJSONOrBadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	type payload struct {
		Name string `json:"name" binding:"required"`
	}

	// 合法 JSON → true，不写回响应
	c, w := newTestContext(http.MethodPost, "/x", `{"name":"n"}`, nil)
	if !bindJSONOrBadRequest(c, &payload{}, false) {
		t.Fatal("合法 JSON 应返回 true")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("合法 JSON 不应写回错误响应, status=%d", w.Code)
	}

	// 非法 JSON + 简版文案
	c, w = newTestContext(http.MethodPost, "/x", `{`, nil)
	if bindJSONOrBadRequest(c, &payload{}, false) {
		t.Fatal("非法 JSON 应返回 false")
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"参数错误"`) {
		t.Fatalf("简版文案不符: status=%d body=%s", w.Code, w.Body.String())
	}

	// 非法 JSON + 带 detail 的文案（保持 "参数错误: <err>" 原文案）
	c, w = newTestContext(http.MethodPost, "/x", `{`, nil)
	if bindJSONOrBadRequest(c, &payload{}, true) {
		t.Fatal("非法 JSON 应返回 false")
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "参数错误: ") {
		t.Fatalf("detail 文案不符: status=%d body=%s", w.Code, w.Body.String())
	}

	// binding 校验失败（缺 required 字段）同样走 400
	c, w = newTestContext(http.MethodPost, "/x", `{}`, nil)
	if bindJSONOrBadRequest(c, &payload{}, true) {
		t.Fatal("缺必填字段应返回 false")
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺必填字段应 400, status=%d", w.Code)
	}
}

// 机械替换后，admin handler 的 400 文案保持原样（以 AdminUpdatePackage 为例）。
func TestAdminUpdatePackageInvalidJSONKeepsErrorMessage(t *testing.T) {
	db := setupHandlerHelpersTestDB(t)
	gin.SetMode(gin.TestMode)
	pkg := models.Package{Name: "p", Price: 1, DurationDays: 30, DeviceLimit: 3, IsActive: true}
	if err := db.Create(&pkg).Error; err != nil {
		t.Fatalf("create package: %v", err)
	}
	r := gin.New()
	r.PUT("/pkg/:id", AdminUpdatePackage)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/pkg/"+uintToStr(pkg.ID), strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "参数错误: ") {
		t.Fatalf("400 文案被改变: %s", w.Body.String())
	}
}
