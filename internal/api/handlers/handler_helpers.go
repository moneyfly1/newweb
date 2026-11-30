package handlers

import (
	"strconv"
	"time"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"
	"cboard/v2/internal/services"
	"cboard/v2/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 本文件收敛 handlers 层重复的「低风险样板」：参数解析、更新字段白名单、设备查询、
// 节点测速上下文、注册查重/密码哈希。全部为纯机械抽取，错误码/文案/参数语义与
// 原实现逐字一致；涉及状态机/权限/金额/支付回调的 handler 不在本文件范围内。
// 见 review/17-dup-audit-round2.md #21/#22/#23/#24/#26/#30。

// bindJSONOrBadRequest 统一 ShouldBindJSON 失败时的 400 响应。
//
// 仓库里原本只有两种文案（grep 统计：51 处「参数错误」、31 处「参数错误: <err>」），
// 通过 withDetail 区分，保证错误文案与 HTTP 行为逐字不变。
// ok=false 表示已写回响应，调用方直接 return。
func bindJSONOrBadRequest(c *gin.Context, dst interface{}, withDetail bool) bool {
	err := c.ShouldBindJSON(dst)
	if err == nil {
		return true
	}
	if withDetail {
		utils.BadRequest(c, "参数错误: "+err.Error())
	} else {
		utils.BadRequest(c, "参数错误")
	}
	return false
}

// parseIDParamValue 解析路径参数为 uint。
// 失败时用调用方给的错误文案写回 400，并返回 ok=false（调用方直接 return）。
func parseIDParamValue(c *gin.Context, param, badMsg string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil {
		utils.BadRequest(c, badMsg)
		return 0, false
	}
	return uint(id), true
}

// filterAllowedUpdates 过滤 admin 更新请求：只保留白名单字段，并剔除 JSON null
// （null 会被 GORM Updates(map) 写成 SQL NULL 清空列）。
// 返回的 map 一定非 nil；调用方用 len(updates)==0 判断「无有效更新字段」并保留各自的错误文案。
func filterAllowedUpdates(req map[string]interface{}, allowed map[string]bool) map[string]interface{} {
	updates := make(map[string]interface{}, len(req))
	for k, v := range req {
		if !allowed[k] || v == nil {
			continue
		}
		updates[k] = v
	}
	return updates
}

// currentUserDevices 查询当前用户订阅下最多 100 台在用设备。
// hasSubscription=false 表示该用户没有订阅记录（调用方按历史行为返回空数组）；
// 有订阅但零设备时 devices 为 nil（历史行为：JSON null）。只查一次订阅，避免重复查询。
func currentUserDevices(userID uint) (devices []models.Device, hasSubscription bool) {
	db := database.GetDB()
	var sub models.Subscription
	if err := db.Where("user_id = ?", userID).First(&sub).Error; err != nil {
		return nil, false
	}
	db.Where("subscription_id = ? AND is_active = ?", sub.ID, true).Limit(100).Find(&devices)
	return devices, true
}

// loadNodeForConnectivityTest 解析节点 id 并加载可测速节点（config 非空）。
// 失败时已写回错误响应，返回 ok=false 供调用方直接 return。
func loadNodeForConnectivityTest(c *gin.Context) (*models.Node, bool) {
	id, ok := parseIDParamValue(c, "id", "无效的节点ID")
	if !ok {
		return nil, false
	}
	db := database.GetDB()
	var node models.Node
	if err := db.First(&node, id).Error; err != nil {
		utils.NotFound(c, "节点不存在")
		return nil, false
	}
	if node.Config == nil || *node.Config == "" {
		utils.BadRequest(c, "节点无配置信息")
		return nil, false
	}
	return &node, true
}

// nodeConnectivityStatus 执行节点连通性测试并映射状态字符串（不写库，调用方决定是否回写）。
func nodeConnectivityStatus(node *models.Node) (latency int, reachable bool, status string) {
	latency, reachable = services.TestNodeConnectivity(*node.Config)
	status = models.NodeStatusOffline
	if reachable {
		status = models.NodeStatusOnline
	}
	return latency, reachable, status
}

// saveNodeTestResult 回写节点测速结果（管理员测速）。
func saveNodeTestResult(db *gorm.DB, node *models.Node, latency int, reachable bool, now time.Time) error {
	status := models.NodeStatusOffline
	if reachable {
		status = models.NodeStatusOnline
	}
	return db.Model(node).Updates(map[string]interface{}{
		"status": status, "latency": latency, "last_test": &now,
	}).Error
}

// userExistsBy 判断 users 表中指定列（仅 username/email 两个受控调用点）是否已存在。
func userExistsBy(db *gorm.DB, field, value string) bool {
	var count int64
	db.Model(&models.User{}).Where(field+" = ?", value).Count(&count)
	return count > 0
}

// hashPasswordOrAbort 统一密码哈希与失败响应（bcrypt 错误时写回 500）。
// ok=false 表示已写回响应，调用方直接 return。错误文案与原各处保持一致。
func hashPasswordOrAbort(c *gin.Context, password string) (string, bool) {
	hashed, err := utils.HashPassword(password)
	if err != nil {
		utils.InternalError(c, "密码加密失败")
		return "", false
	}
	return hashed, true
}
