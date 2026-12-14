package services

import (
	"cboard/v2/internal/models"
	"cboard/v2/internal/utils"
	"fmt"
	"strings"
)

// ============================================================================
// 节点规范校验（订阅生成 / 上游入库 共用同一套判定）
//
// 背景（0.0.6 真机事故）：
//   上游节点把整串节点信息塞进了 vless 的 encryption 参数
//   （`172.104.20.157;6443;jcytsbn.southbyte.xyz;5;5;/xg7+...;false`），
//   面板原样抄进 Clash 订阅 → mihomo：
//     `parse config: proxy 285: invalid vless encryption value`
//   → **整个内核起不来**，361 个节点全部不可用（坏一个 = 全挂）。
//
// 设计原则：
//   · 只拦「协议/格式层面一定不成立」的东西（缺必填字段、值域非法），
//     不做主观判断，避免误杀 —— 误杀的代价是用户少一个可用节点；
//   · 被拦下的节点**剔除并记日志**（带名字 + 原因），便于运维回头修上游；
//   · 所有出口共用这一套：Clash / Stash / Surge / QuantumultX / Loon / Sing-box
//     等 map 型格式走 ValidateProxySpec；Shadowrocket / v2ray 的 base64 与
//     入库解析走 ValidateNodeSpec。
// ============================================================================

// EndpointProtocls 需要 server + port 的协议类型（与内核口径一致）。
var endpointProtocols = map[string]bool{
	"ss":          true,
	"ssr":         true,
	"vmess":       true,
	"vless":       true,
	"trojan":      true,
	"hysteria":    true,
	"hysteria2":   true,
	"hy2":         true,
	"tuic":        true,
	"snell":       true,
	"http":        true,
	"socks5":      true,
	"anytls":      true,
	"mieru":       true,
	"shadowtls":   true,
	"ssh":         true,
	"wireguard":   true,
	"naive+https": true,
	"naive":       true,
}

// IsValidVlessEncryption 判断 vless 的 encryption 取值是否合法。
//
// 口径与内核一致（mihomo v1.19.x transport/vless/encryption 的 NewClient）：
//   - 省略 / 空串 / "none" → 合法（空值是为了兼容，内核刻意不拒绝）
//   - "mlkem768x25519plus.<native|xorpub|random>.<1rtt|0rtt>.…" ≥4 段 → 合法
//   - 其它任何值 → `invalid vless encryption value`，且是 fatal（内核整体起不来）
func IsValidVlessEncryption(enc string) bool {
	enc = strings.TrimSpace(enc)
	if enc == "" || enc == "none" {
		return true
	}
	parts := strings.Split(enc, ".")
	if len(parts) >= 4 && parts[0] == "mlkem768x25519plus" {
		switch parts[1] {
		case "native", "xorpub", "random":
		default:
			return false
		}
		switch parts[2] {
		case "1rtt", "0rtt":
		default:
			return false
		}
		return true
	}
	return false
}

func specString(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s := strings.TrimSpace(fmt.Sprintf("%v", v))
	if s == "<nil>" {
		return ""
	}
	return s
}

// ValidateProxySpec 校验「已经转成 Clash proxy map」的节点是否合规。
// 返回 nil 表示可用；否则返回剔除原因。
//
// 逐项依据（都是内核/协议层面**一定**不成立的）：
//   - 缺 type / 缺 server / 端口不在 1..65535
//   - vless：缺 uuid；encryption 非 none/省略/mlkem768x25519plus.*；REALITY
//     public-key 缺失、short-id 非十六进制
//   - vmess：缺 uuid
//   - trojan：缺 password
//   - ss：缺 cipher / password
//   - ssr：缺 cipher / password / protocol / obfs
func ValidateProxySpec(m map[string]interface{}) error {
	if m == nil {
		return fmt.Errorf("节点为空")
	}
	typ := strings.ToLower(specString(m, "type"))
	if typ == "" {
		return fmt.Errorf("缺少 type")
	}
	if endpointProtocols[typ] {
		if specString(m, "server") == "" {
			return fmt.Errorf("缺少 server")
		}
		port := intFromMap(m, "port", 0)
		if port < 1 || port > 65535 {
			return fmt.Errorf("port 非法（%v）", m["port"])
		}
	}
	switch typ {
	case "vless":
		if specString(m, "uuid") == "" {
			return fmt.Errorf("vless 缺少 uuid")
		}
		enc := specString(m, "encryption")
		if !IsValidVlessEncryption(enc) {
			return fmt.Errorf("vless 的 encryption 非法（%s）：只能是 none / 省略 / "+
				"mlkem768x25519plus.*；否则内核报 invalid vless encryption value 并整体拒绝启动",
				truncateForLog(enc, 60))
		}
		if ro, ok := m["reality-opts"].(map[string]interface{}); ok && ro != nil {
			if specString(ro, "public-key") == "" {
				return fmt.Errorf("REALITY 缺少 public-key")
			}
			if sid := specString(ro, "short-id"); sid != "" && sanitizeRealityShortID(sid) == "" {
				return fmt.Errorf("REALITY short-id 非法（%s）：必须是不超过 16 位的偶数长度十六进制串",
					truncateForLog(sid, 32))
			}
		}
	case "vmess":
		if specString(m, "uuid") == "" {
			return fmt.Errorf("vmess 缺少 uuid")
		}
	case "trojan":
		if specString(m, "password") == "" {
			return fmt.Errorf("trojan 缺少 password")
		}
	case "ss":
		if specString(m, "cipher") == "" {
			return fmt.Errorf("ss 缺少 cipher")
		}
		if specString(m, "password") == "" {
			return fmt.Errorf("ss 缺少 password")
		}
	case "ssr":
		for _, key := range []string{"cipher", "password", "protocol", "obfs"} {
			if specString(m, key) == "" {
				return fmt.Errorf("ssr 缺少 %s", key)
			}
		}
	}
	return nil
}

// ValidateNodeSpec 校验一条「原始节点链接」（数据库里存的就是这种）。
func ValidateNodeSpec(nodeType, configLink string) error {
	link := strings.TrimSpace(configLink)
	if link == "" {
		return fmt.Errorf("节点配置为空")
	}
	m, err := NodeConfigToClashMap(nodeType, link, "spec-check")
	if err != nil {
		return err
	}
	return ValidateProxySpec(m)
}

// LogSpecRejection 统一记录被剔除节点（给运维看上游质量）。
func LogSpecRejection(stage string, n models.Node, err error) {
	utils.LogError("%s 剔除不合规节点: name=%q type=%s err=%v", stage, n.Name, n.Type, err)
}

// SpecViolations 返回不合规节点及原因（不修改入参）。给管理端导入/保存前提示用。
func SpecViolations(nodes []models.Node) []string {
	var out []string
	for _, n := range nodes {
		if n.Config == nil || strings.TrimSpace(*n.Config) == "" {
			continue
		}
		if err := ValidateNodeSpec(n.Type, *n.Config); err != nil {
			out = append(out, fmt.Sprintf("%s（%s）：%v", n.Name, n.Type, err))
		}
	}
	return out
}

// FilterSpecValidNodes 生成订阅前统一过滤：不合规的直接剔除并记日志。
//
// format 只用于日志（clash / stash / surge / …），方便运维区分是哪条出口发现的问题。
func FilterSpecValidNodes(nodes []models.Node, format string) []models.Node {
	if len(nodes) == 0 {
		return nodes
	}
	out := make([]models.Node, 0, len(nodes))
	for _, n := range nodes {
		if n.Config == nil || strings.TrimSpace(*n.Config) == "" {
			continue
		}
		if err := ValidateNodeSpec(n.Type, *n.Config); err != nil {
			utils.LogError("订阅生成(%s)剔除不合规节点: name=%q type=%s err=%v",
				format, n.Name, n.Type, err)
			continue
		}
		out = append(out, n)
	}
	return out
}

func truncateForLog(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
