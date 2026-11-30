package services

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// 支付网关适配器的「纯共享段」。
//
// 背景（review/17 #27/#28/#29）：4 个网关适配器（alipay/stripe/epay/codepay）存在
// 与协议无关的重复样板：惰性配置加载、HTTP 客户端连接池参数、金额格式化。
// 本文件只收这几类「行为完全一致」的纯 helper；
// **验签/签名算法/协议参数/回调语义一律不合并**（差异在各自文件中保留）：
//   - 易支付/码支付：签名算法虽同源但验签比较口径不同，已在 gateway_compat.go 保留差异；
//   - 支付宝：验签在 SDK；金额为元字符串；
//   - Stripe：验签为 HMAC-SHA256+时间戳；金额为美分整数。
// 见 review/26-fixes-payment-adapters.md。

// loadGatewayConfig 网关适配器惰性配置加载：
// cached 非空直接复用；否则调用 loader，由调用方决定是否写回缓存字段。
// 仅收敛「if g.config == nil { ... }」样板，不做任何协议/字段处理。
func loadGatewayConfig[T any](cached *T, loader func() (*T, error)) (*T, error) {
	if cached != nil {
		return cached, nil
	}
	return loader()
}

// newPaymentHTTPClient 构造支付网关 HTTP 客户端：只统一两个网关中**完全相同**的
// 连接池参数；超时仍由调用方按各自协议要求传入（易支付 10s / 码支付 30s）。
// 每次调用返回独立 client，行为与原先各自声明的包级 client 一致。
func newPaymentHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        50,
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// formatPaymentAmount 支付网关报文的金额格式化：统一两位小数。
// 与原先各适配器内的 fmt.Sprintf("%.2f", amount) 完全等价（含负数/零/浮点舍入）。
func formatPaymentAmount(amount float64) string {
	return fmt.Sprintf("%.2f", amount)
}

// DefaultPaymentResponseLimit 支付网关响应体的建议上限（2 MiB）。
//
// 现网 4 处网关调用（stripe 建单、epay 退款、codepay 建单/退款）当前都是
// `io.ReadAll(resp.Body)`：没有上限、且读取错误被忽略。若上游返回超大响应
// （被劫持/错误配置/网关异常）会造成内存放大；若简单地用 io.LimitReader 截断，
// 又会把不完整 JSON 当完整响应解析。
//
// readPaymentResponseLimited 提供「限长 + 超限报错」的方案：调用方必须把返回的
// 错误当作网关失败处理（而不是继续解析残缺响应）。本轮只提供 helper 与测试，
// 未改 4 个调用点（支付链路高风险，接入补丁见 review/29-fixes-backend3.md）。
const DefaultPaymentResponseLimit int64 = 2 << 20

// readPaymentResponseLimited 读取支付网关响应体，最多 maxBytes 字节；
// 超过上限返回错误而不是静默截断。maxBytes<=0 时使用 DefaultPaymentResponseLimit。
func readPaymentResponseLimited(resp *http.Response, maxBytes int64) ([]byte, error) {
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("支付网关响应为空")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultPaymentResponseLimit
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取支付网关响应失败: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("支付网关响应超过上限 %d 字节", maxBytes)
	}
	return body, nil
}
