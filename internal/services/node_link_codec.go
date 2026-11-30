package services

import (
	"encoding/base64"
	"strings"
)

// 本文件集中放置节点解析里被多处复制的 Base64 解码小工具，避免
// node_clash_map.go / node_parse_link.go / node_parse.go 各写一份。
// 解码顺序与历史实现保持一致（不改变既有兼容行为）。

// trimBase64QueryFragment 去掉 Base64 段后面的 ?query 与 #fragment。
func trimBase64QueryFragment(s string) string {
	if idx := strings.Index(s, "?"); idx != -1 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "#"); idx != -1 {
		s = s[:idx]
	}
	return s
}

// decodeVmessBase64Payload 解析 vmess:// 链接的 Base64 载荷：
// 先按 ? / # 截断，再依次尝试 Std / RawStd / RawURL 三种编码。
func decodeVmessBase64Payload(link string) ([]byte, error) {
	encoded := trimBase64QueryFragment(strings.TrimPrefix(link, "vmess://"))

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			decoded, err = base64.RawURLEncoding.DecodeString(encoded)
			if err != nil {
				return nil, err
			}
		}
	}
	return decoded, nil
}

// decodeSSRBase64Payload 解析 ssr:// 链接的 Base64 载荷（Std → RawURL 两段式，
// 与历史实现一致：SSR 不做 RawStd 回退）。
func decodeSSRBase64Payload(link string) ([]byte, error) {
	encoded := strings.TrimPrefix(link, "ssr://")

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		decoded, err = base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			return nil, err
		}
	}
	return decoded, nil
}

// decodeNonStandardBase64Link 处理「协议 + Base64(user:pass@host:port)?params」
// 这类非标准链接：去掉协议前缀与 ?/# 后做宽松 Base64 解码（Std/RawStd/URL/RawURL）。
// 返回 (解码结果, 是否成功)，失败时调用方保持原有回退逻辑。
func decodeNonStandardBase64Link(link string, prefixes ...string) (string, bool) {
	rest := link
	for _, p := range prefixes {
		rest = strings.TrimPrefix(rest, p)
	}
	decoded, err := decodeBase64Flexible(trimBase64QueryFragment(rest))
	if err != nil {
		return "", false
	}
	return decoded, true
}
