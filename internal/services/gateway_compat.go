package services

import (
	"crypto/hmac"
	"crypto/md5" // #nosec G501 -- EasyPay/CodePay protocols mandate MD5 signing.
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// 易支付（epay）与码支付（codepay）共用逻辑。
//
// 背景：两个网关协议高度同源（签名算法、退款请求/响应解析、回调参数转换几乎逐字相同），
// 但**协议差异必须保留**：
//   - 易支付签名验签使用大小写敏感的常量时间比较（hmac.Equal）；
//   - 码支付历史上允许签名大小写不敏感（strings.EqualFold），保持现状以免回调失效；
//   - 支付接口路径 / 返回结构不同（submit.php vs mapi.php+submit.php 回退）。
//
// 本文件只收敛「完全相同」的部分，两侧保留各自的协议入口与错误文案。

// gatewaySignMD5 易支付/码支付共用的 MD5 签名：
// 过滤 sign / sign_type / 空值 → 按 key ASCII 升序 → k=v 用 & 连接 → 末尾追加密钥 → MD5 hex。
func gatewaySignMD5(params map[string]string, secretKey string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(params[k])
	}
	sb.WriteString(secretKey)

	// #nosec G401 -- 协议要求 MD5（仅用于第三方网关验签，不用于本地口令/凭据存储）。
	hash := md5.Sum([]byte(sb.String()))
	return fmt.Sprintf("%x", hash)
}

// gatewayVerifySignConstantTime 易支付口径：大小写敏感 + 常量时间比较。
func gatewayVerifySignConstantTime(params map[string]string, secretKey, sign string) bool {
	if sign == "" {
		return false
	}
	return hmac.Equal([]byte(sign), []byte(gatewaySignMD5(params, secretKey)))
}

// gatewayVerifySignFold 码支付历史口径：大小写不敏感（保持行为不变）。
func gatewayVerifySignFold(params map[string]string, secretKey, sign string) bool {
	if sign == "" {
		return false
	}
	return strings.EqualFold(sign, gatewaySignMD5(params, secretKey))
}

// gatewayCommonOrderParams 创建支付订单的公共参数。
// 注意不含 return_url：易支付总是传（空值会被签名过滤），码支付仅在非空时传，两侧各自处理。
func gatewayCommonOrderParams(merchantID, payType, outTradeNo, name, money, notifyURL string) map[string]string {
	return map[string]string{
		"pid":          merchantID,
		"type":         payType,
		"out_trade_no": outTradeNo,
		"name":         name,
		"money":        money,
		"notify_url":   notifyURL,
	}
}

// gatewayRefundParams 退款请求参数（易支付与码支付完全相同）。
func gatewayRefundParams(merchantID, secretKey, outTradeNo, tradeNo, refundAmount string) url.Values {
	params := url.Values{}
	params.Set("act", "refund")
	params.Set("pid", merchantID)
	params.Set("key", secretKey)
	if outTradeNo != "" {
		params.Set("out_trade_no", outTradeNo)
	}
	if tradeNo != "" {
		params.Set("trade_no", tradeNo)
	}
	if refundAmount != "" {
		params.Set("money", refundAmount)
		params.Set("refund_money", refundAmount)
	}
	return params
}

// gatewayResponseOK 解析网关响应中的成功标记（两网关响应结构兼容）。
func gatewayResponseOK(resp map[string]interface{}) bool {
	for _, key := range []string{"code", "status", "succ", "success"} {
		if v, ok := resp[key]; ok {
			s := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", v)))
			if s == "1" || s == "true" || s == "success" || s == "ok" || s == "succeeded" {
				return true
			}
		}
	}
	return false
}

// gatewayResponseMessage 提取网关错误信息。
func gatewayResponseMessage(resp map[string]interface{}, fallback string) string {
	for _, key := range []string{"msg", "message", "error", "retmsg"} {
		if v, ok := resp[key]; ok && strings.TrimSpace(fmt.Sprintf("%v", v)) != "" {
			return fmt.Sprintf("%v", v)
		}
	}
	return fallback
}

// parseGatewayRefundResponse 解析退款 HTTP 响应（易支付/码支付相同）。
// label 仅用于错误文案（"易支付"/"码支付"）。
func parseGatewayRefundResponse(label string, statusCode int, body []byte) error {
	raw := strings.TrimSpace(string(body))
	if statusCode < 200 || statusCode >= 300 {
		return fmt.Errorf("%s退款 HTTP %d: %s", label, statusCode, raw)
	}
	if raw == "" {
		return fmt.Errorf("%s退款返回为空", label)
	}

	var jsonResp map[string]interface{}
	if err := json.Unmarshal(body, &jsonResp); err == nil && len(jsonResp) > 0 {
		if gatewayResponseOK(jsonResp) {
			return nil
		}
		return fmt.Errorf("%s退款失败: %s", label, gatewayResponseMessage(jsonResp, raw))
	}

	// 非 k=v 形式（如纯文本 "success"/"退款成功"）先按文本判断。
	// 注意：原实现先做 url.ParseQuery 再判断文本，而 "success" 会被 ParseQuery 解析成
	// {"success": [""]} 的非空 map，导致后面的纯文本分支永远不可达 —— 这里修正顺序。
	if !strings.Contains(raw, "=") && !strings.Contains(raw, "&") {
		lower := strings.ToLower(raw)
		if strings.Contains(lower, "success") || strings.Contains(raw, "成功") {
			return nil
		}
		return fmt.Errorf("%s退款失败: %s", label, raw)
	}

	if values, err := url.ParseQuery(raw); err == nil && len(values) > 0 {
		flat := make(map[string]interface{}, len(values))
		for k, v := range values {
			if len(v) > 0 {
				flat[k] = v[0]
			}
		}
		if gatewayResponseOK(flat) {
			return nil
		}
		return fmt.Errorf("%s退款失败: %s", label, gatewayResponseMessage(flat, raw))
	}

	lower := strings.ToLower(raw)
	if strings.Contains(lower, "success") || strings.Contains(raw, "成功") {
		return nil
	}
	return fmt.Errorf("%s退款失败: %s", label, raw)
}

// stringifyCallbackParams 把回调 data 统一转成 string map（nil→""；Stringer/%v 兜底）。
func stringifyCallbackParams(data map[string]interface{}) map[string]string {
	params := make(map[string]string, len(data))
	for k, v := range data {
		switch value := v.(type) {
		case string:
			params[k] = value
		case fmt.Stringer:
			params[k] = value.String()
		case nil:
			params[k] = ""
		default:
			params[k] = fmt.Sprintf("%v", value)
		}
	}
	return params
}

// validateGatewayConfig 支付网关配置完整性校验（两网关字段一致，仅文案不同）。
func validateGatewayConfig(initialized bool, label, gateway, merchantID, secretKey string) error {
	if !initialized {
		return fmt.Errorf("%s配置未初始化", label)
	}
	if gateway == "" {
		return fmt.Errorf("%s网关地址未配置", label)
	}
	if merchantID == "" {
		return fmt.Errorf("%s商户ID未配置", label)
	}
	if secretKey == "" {
		return fmt.Errorf("%s密钥未配置", label)
	}
	return nil
}

// gatewayPayResult 网关「创建支付」统一返回结构，供各网关薄封装使用。
func gatewayPayResult(payURL, paymentMode, orderNo string, amount float64, payType string) map[string]interface{} {
	out := map[string]interface{}{
		"pay_url":  payURL,
		"order_no": orderNo,
		"amount":   amount,
		"pay_type": payType,
	}
	if paymentMode != "" {
		out["payment_mode"] = paymentMode
	}
	return out
}
