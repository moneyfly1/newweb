package services

import (
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
)

// 独立实现一遍易支付签名算法（不调用被测 helper），避免自证。
func independentGatewaySign(params map[string]string, secretKey string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return fmt.Sprintf("%x", md5.Sum([]byte(strings.Join(parts, "&")+secretKey)))
}

func TestGatewaySignMD5(t *testing.T) {
	params := map[string]string{
		"pid":          "1001",
		"type":         "alipay",
		"out_trade_no": "PAY123",
		"name":         "VIP",
		"money":        "9.90",
		"notify_url":   "https://example.com/notify",
		"return_url":   "",  // 空值必须被过滤
		"sign":         "abc", // sign 必须被过滤
		"sign_type":    "MD5", // sign_type 必须被过滤
	}
	want := independentGatewaySign(params, "secret-key")
	if got := gatewaySignMD5(params, "secret-key"); got != want {
		t.Fatalf("gatewaySignMD5=%s want %s", got, want)
	}
}

// 协议差异必须保留：易支付大小写敏感，码支付大小写不敏感。
func TestEpayAndCodepayVerifySignCaseBehaviour(t *testing.T) {
	params := map[string]string{
		"pid": "1001", "out_trade_no": "PAY123", "money": "9.90", "trade_status": "TRADE_SUCCESS",
	}
	lower := independentGatewaySign(params, "k")
	if !EpayVerifySign(paramsWithSign(params, lower), "k") {
		t.Fatal("epay should accept correct lowercase sign")
	}
	if !CodepayVerifySign(paramsWithSign(params, lower), "k") {
		t.Fatal("codepay should accept correct lowercase sign")
	}

	upper := strings.ToUpper(lower)
	if EpayVerifySign(paramsWithSign(params, upper), "k") {
		t.Fatal("epay must be case-sensitive (uppercase sign should be rejected)")
	}
	if !CodepayVerifySign(paramsWithSign(params, upper), "k") {
		t.Fatal("codepay keeps historical case-insensitive compare")
	}
	if EpayVerifySign(paramsWithSign(params, ""), "k") || CodepayVerifySign(paramsWithSign(params, ""), "k") {
		t.Fatal("empty sign must be rejected")
	}
}

func paramsWithSign(params map[string]string, sign string) map[string]string {
	out := make(map[string]string, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out["sign"] = sign
	return out
}

func TestGatewayRefundParams(t *testing.T) {
	values := gatewayRefundParams("1001", "secret", "PAY1", "TRADE1", "9.90")
	if values.Get("act") != "refund" || values.Get("pid") != "1001" || values.Get("key") != "secret" {
		t.Fatalf("基础参数缺失: %v", values)
	}
	if values.Get("out_trade_no") != "PAY1" || values.Get("trade_no") != "TRADE1" {
		t.Fatalf("订单号缺失: %v", values)
	}
	if values.Get("money") != "9.90" || values.Get("refund_money") != "9.90" {
		t.Fatalf("退款金额缺失: %v", values)
	}
	// 空订单号/金额不应写入参数
	empty := gatewayRefundParams("1001", "secret", "", "", "")
	for _, k := range []string{"out_trade_no", "trade_no", "money", "refund_money"} {
		if _, ok := empty[k]; ok {
			t.Fatalf("空值参数 %s 不应出现: %v", k, empty)
		}
	}
}

func TestParseGatewayRefundResponse(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
		errPart string
	}{
		{"json 成功 code=1", 200, `{"code":1,"msg":"ok"}`, false, ""},
		{"json 成功 success=true", 200, `{"success":true}`, false, ""},
		{"json 失败", 200, `{"code":0,"msg":"余额不足"}`, true, "余额不足"},
		{"form-urlencoded 成功", 200, "code=1&msg=ok", false, ""},
		{"form-urlencoded 失败", 200, "code=0&msg=签名错误", true, "签名错误"},
		{"纯文本 success", 200, "success", false, ""},
		{"纯文本 成功", 200, "退款成功", false, ""},
		{"空响应", 200, "  ", true, "退款返回为空"},
		{"HTTP 500", 500, "internal error", true, "HTTP 500"},
	}
	for _, c := range cases {
		err := parseGatewayRefundResponse("易支付", c.status, []byte(c.body))
		if c.wantErr {
			if err == nil {
				t.Fatalf("%s: 期望失败，实际成功", c.name)
			}
			if c.errPart != "" && !strings.Contains(err.Error(), c.errPart) {
				t.Fatalf("%s: err=%v 应包含 %q", c.name, err, c.errPart)
			}
			if !strings.Contains(err.Error(), "易支付") {
				t.Fatalf("%s: 错误文案应带网关名: %v", c.name, err)
			}
		} else if err != nil {
			t.Fatalf("%s: 期望成功，实际 %v", c.name, err)
		}
	}
	// label 必须体现在错误文案里（易支付/码支付共用解析但文案不同）
	err := parseGatewayRefundResponse("码支付", 200, []byte(`{"code":0,"msg":"x"}`))
	if err == nil || !strings.Contains(err.Error(), "码支付") {
		t.Fatalf("码支付 label 缺失: %v", err)
	}
}

type testStringer struct{ s string }

func (t testStringer) String() string { return t.s }

func TestStringifyCallbackParams(t *testing.T) {
	got := stringifyCallbackParams(map[string]interface{}{
		"a": "str", "b": nil, "c": 12, "d": 9.9, "e": testStringer{"stringer"}, "f": true,
	})
	want := map[string]string{"a": "str", "b": "", "c": "12", "d": "9.9", "e": "stringer", "f": "true"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("key %s: got %q want %q", k, got[k], v)
		}
	}
}

func TestValidateGatewayConfig(t *testing.T) {
	if err := validateGatewayConfig(false, "易支付", "", "", ""); err == nil || !strings.Contains(err.Error(), "配置未初始化") {
		t.Fatalf("未初始化错误: %v", err)
	}
	if err := validateGatewayConfig(true, "码支付", "", "mid", "key"); err == nil || !strings.Contains(err.Error(), "码支付网关地址未配置") {
		t.Fatalf("网关地址错误: %v", err)
	}
	if err := validateGatewayConfig(true, "码支付", "https://x", "", "key"); err == nil || !strings.Contains(err.Error(), "商户ID未配置") {
		t.Fatalf("商户ID错误: %v", err)
	}
	if err := validateGatewayConfig(true, "码支付", "https://x", "mid", ""); err == nil || !strings.Contains(err.Error(), "密钥未配置") {
		t.Fatalf("密钥错误: %v", err)
	}
	if err := validateGatewayConfig(true, "码支付", "https://x", "mid", "key"); err != nil {
		t.Fatalf("完整配置应通过: %v", err)
	}
}

func TestGatewayPayResultShape(t *testing.T) {
	out := gatewayPayResult("https://pay/1", "", "ORD1", 9.9, "alipay")
	if _, ok := out["payment_mode"]; ok {
		t.Fatal("空 mode 不应输出 payment_mode（易支付返回结构保持原样）")
	}
	out = gatewayPayResult("https://pay/1", "qrcode", "ORD1", 9.9, "alipay")
	if out["payment_mode"] != "qrcode" {
		t.Fatalf("payment_mode 缺失: %v", out)
	}
	if out["pay_url"] != "https://pay/1" || out["order_no"] != "ORD1" || out["pay_type"] != "alipay" {
		t.Fatalf("返回字段不完整: %v", out)
	}
}

// EpayCreateOrder 是纯函数：校验生成的 URL 参数与签名（不依赖网络）。
func TestEpayCreateOrderBuildsSignedURL(t *testing.T) {
	cfg := &EpayConfig{Gateway: "https://pay.example.com", MerchantID: "1001", SecretKey: "secret"}
	raw, err := EpayCreateOrder(cfg, "alipay", "PAY123", "VIP", "9.90",
		"https://example.com/api/v1/payment/notify/epay", "https://example.com/payment/return")
	if err != nil {
		t.Fatalf("EpayCreateOrder: %v", err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url parse: %v", err)
	}
	if u.Host != "pay.example.com" || u.Path != "/submit.php" {
		t.Fatalf("url=%s", raw)
	}
	q := u.Query()
	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	if params["sign_type"] != "MD5" || params["sign"] == "" {
		t.Fatalf("签名参数缺失: %v", params)
	}
	want := independentGatewaySign(params, "secret")
	if params["sign"] != want {
		t.Fatalf("sign=%s want %s", params["sign"], want)
	}
	if params["pid"] != "1001" || params["money"] != "9.90" || params["out_trade_no"] != "PAY123" {
		t.Fatalf("业务参数缺失: %v", params)
	}
}

// CodepayCreateOrder：mapi 返回直链时走 redirect，否则回退 submit.php 签名页。
func TestCodepayCreateOrderParsesGatewayResponse(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/xpay/epay/mapi.php" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_ = r.ParseForm()
		if r.Form.Get("sign") == "" {
			t.Error("mapi 请求缺少签名")
		}
		if mode == "direct" {
			_, _ = w.Write([]byte("https://qr.example.com/abc"))
			return
		}
		_, _ = w.Write([]byte("not-a-url-or-json"))
	}))
	defer srv.Close()

	cfg := &CodepayConfig{Gateway: srv.URL, MerchantID: "2001", SecretKey: "secret"}

	mode = "direct"
	res, err := CodepayCreateOrder(cfg, "alipay", "PAY9", "VIP", "1.00", "https://e.com/notify", "https://e.com/ret")
	if err != nil {
		t.Fatalf("direct: %v", err)
	}
	if res.Mode != "redirect" || res.PaymentURL != "https://qr.example.com/abc" {
		t.Fatalf("direct result=%+v", res)
	}

	mode = "fallback"
	res, err = CodepayCreateOrder(cfg, "alipay", "PAY9", "VIP", "1.00", "https://e.com/notify", "https://e.com/ret")
	if err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if res.Mode != "page" || !strings.HasPrefix(res.PaymentURL, srv.URL+"/xpay/epay/submit.php?") {
		t.Fatalf("fallback result=%+v", res)
	}
	if !strings.Contains(res.PaymentURL, "sign=") {
		t.Fatalf("fallback 页面缺少签名: %s", res.PaymentURL)
	}
}
