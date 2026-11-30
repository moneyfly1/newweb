package services

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"cboard/v2/internal/utils"
)

// ---- loadGatewayConfig：纯惰性加载，行为与原「if g.config == nil {...}」逐字等价 ----

func TestLoadGatewayConfigCachedSkipsLoader(t *testing.T) {
	cached := &EpayConfig{MerchantID: "mid"}
	called := 0
	got, err := loadGatewayConfig(cached, func() (*EpayConfig, error) {
		called++
		return &EpayConfig{MerchantID: "loader"}, nil
	})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got != cached {
		t.Fatal("已有缓存时应直接复用同一指针")
	}
	if called != 0 {
		t.Fatalf("已有缓存时 loader 不应被调用, called=%d", called)
	}
}

func TestLoadGatewayConfigLoadsWhenNil(t *testing.T) {
	called := 0
	want := &StripeConfig{SecretKey: "sk"}
	got, err := loadGatewayConfig(nil, func() (*StripeConfig, error) {
		called++
		return want, nil
	})
	if err != nil || got != want || called != 1 {
		t.Fatalf("got=%p err=%v called=%d", got, err, called)
	}
}

func TestLoadGatewayConfigPropagatesError(t *testing.T) {
	wantErr := errors.New("未配置")
	got, err := loadGatewayConfig[AlipayConfig](nil, func() (*AlipayConfig, error) {
		return nil, wantErr
	})
	if !errors.Is(err, wantErr) || got != nil {
		t.Fatalf("err=%v got=%v", err, got)
	}
}

// ---- newPaymentHTTPClient：连接池参数与超时保持各网关原值 ----

func TestNewPaymentHTTPClientPreservesPoolParams(t *testing.T) {
	for _, timeout := range []time.Duration{10 * time.Second, 30 * time.Second} {
		client := newPaymentHTTPClient(timeout)
		if client.Timeout != timeout {
			t.Fatalf("timeout=%v want %v", client.Timeout, timeout)
		}
		tr, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("transport type %T", client.Transport)
		}
		if tr.MaxIdleConns != 50 || tr.MaxIdleConnsPerHost != 10 || tr.IdleConnTimeout != 90*time.Second {
			t.Fatalf("连接池参数被改变: %+v", tr)
		}
	}
	// 每次返回独立 client（与原先各自声明包级 client 一致）
	c1 := newPaymentHTTPClient(time.Second)
	c2 := newPaymentHTTPClient(time.Second)
	if c1 == c2 {
		t.Fatal("应返回独立 client 实例")
	}
}

func TestGatewayHTTPClientTimeoutsUnchanged(t *testing.T) {
	if epayHTTPClient.Timeout != 10*time.Second {
		t.Fatalf("epay timeout=%v want 10s", epayHTTPClient.Timeout)
	}
	if codepayHTTPClient.Timeout != 30*time.Second {
		t.Fatalf("codepay timeout=%v want 30s", codepayHTTPClient.Timeout)
	}
}

// ---- formatPaymentAmount：与 fmt.Sprintf("%.2f") 完全等价 ----

func TestFormatPaymentAmount(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0.00"},
		{9.9, "9.90"},
		{12, "12.00"},
		{0.1 + 0.2, "0.30"},
		{-1.5, "-1.50"},
		{1.005, "1.00"}, // IEEE754：1.005 实际略小于 1.005，%.2f 向下
		{99.999, "100.00"},
	}
	for _, c := range cases {
		got := formatPaymentAmount(c.in)
		if got != c.want {
			t.Fatalf("formatPaymentAmount(%v)=%q want %q", c.in, got, c.want)
		}
		if got != fmt.Sprintf("%.2f", c.in) {
			t.Fatalf("与 fmt.Sprintf 不一致: %q", got)
		}
	}
}

// ---- 适配器缓存路径行为：VerifyCallback / GetConfig 使用已缓存配置 ----

func TestEpayGatewayVerifyCallbackUsesCachedConfig(t *testing.T) {
	cfg := &EpayConfig{MerchantID: "mid", SecretKey: "secret"}
	g := &EpayGateway{config: cfg}
	params := map[string]interface{}{"pid": "mid", "out_trade_no": "PAY1", "money": "1.00", "trade_status": "TRADE_SUCCESS"}
	// 用独立实现算出签名（不改被测验签算法）
	sign := independentGatewaySign(map[string]string{
		"pid": "mid", "out_trade_no": "PAY1", "money": "1.00", "trade_status": "TRADE_SUCCESS",
	}, "secret")
	params["sign"] = sign
	if !g.VerifyCallback(params) {
		t.Fatal("已缓存配置 + 正确签名应通过")
	}
	// 篡改金额 → 失败
	params["money"] = "0.01"
	if g.VerifyCallback(params) {
		t.Fatal("篡改金额后验签必须失败")
	}
	// 缓存被写回（GetConfig 复用同一指针）
	if got, err := g.GetConfig(); err != nil || got != cfg {
		t.Fatalf("GetConfig got=%v err=%v want cached", got, err)
	}
}

func TestStripeGatewayVerifyCallbackUsesCachedConfig(t *testing.T) {
	const secret = "whsec_test"
	g := &StripeGateway{config: &StripeConfig{SecretKey: "sk", PublishableKey: "pk", WebhookSecret: secret}}

	payload := []byte(`{"type":"checkout.session.completed"}`)
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", ts) + string(payload)))
	sig := fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))

	data := map[string]interface{}{"raw_body": string(payload), "stripe_signature": sig}
	if !g.VerifyCallback(data) {
		t.Fatal("正确签名应通过")
	}
	// 缺 raw_body / 签名 → false
	if g.VerifyCallback(map[string]interface{}{"stripe_signature": sig}) {
		t.Fatal("缺 raw_body 必须拒绝")
	}
	// webhook secret 为空 → false
	if (&StripeGateway{config: &StripeConfig{}}).VerifyCallback(data) {
		t.Fatal("空 webhook secret 必须拒绝")
	}
}

// 未缓存且系统设置未配置（空配置表）时：VerifyCallback 返回 false（配置加载失败路径），不得 panic。
func TestGatewayVerifyCallbackWithoutConfigReturnsFalse(t *testing.T) {
	db := setupOrderBalanceTestDB(t)
	_ = db
	utils.InvalidateSettingsCache()
	t.Cleanup(utils.InvalidateSettingsCache)

	g := &EpayGateway{}
	if g.VerifyCallback(map[string]interface{}{"sign": "x"}) {
		t.Fatal("未配置网关的 VerifyCallback 必须返回 false")
	}
	if _, err := g.GetConfig(); err == nil {
		t.Fatal("未配置时 GetConfig 应返回错误")
	}
}

// ---- readPaymentResponseLimited：限长 + 超限报错（不静默截断） ----

type errReadCloser struct{ err error }

func (e errReadCloser) Read(p []byte) (int, error) { return 0, e.err }
func (e errReadCloser) Close() error               { return nil }

func respWithBody(body []byte) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}
}

func TestReadPaymentResponseLimited(t *testing.T) {
	// 正常响应：原样返回
	got, err := readPaymentResponseLimited(respWithBody([]byte(`{"code":1}`)), 64)
	if err != nil || string(got) != `{"code":1}` {
		t.Fatalf("got=%q err=%v", got, err)
	}
	// 正好等于上限：允许
	if _, err := readPaymentResponseLimited(respWithBody(bytes.Repeat([]byte("a"), 64)), 64); err != nil {
		t.Fatalf("等于上限应允许: %v", err)
	}
	// 超限：必须报错，而不是返回被截断的前 64 字节
	over := bytes.Repeat([]byte("a"), 65)
	got, err = readPaymentResponseLimited(respWithBody(over), 64)
	if err == nil {
		t.Fatal("超限必须返回错误（不得静默截断）")
	}
	if got != nil {
		t.Fatalf("超限时不应返回 body，实际长度 %d", len(got))
	}
	if !strings.Contains(err.Error(), "超过上限") {
		t.Fatalf("错误文案应说明超限: %v", err)
	}
	// 读取错误：原样包装
	_, err = readPaymentResponseLimited(&http.Response{Body: errReadCloser{err: errors.New("network broken")}}, 64)
	if err == nil || !strings.Contains(err.Error(), "读取支付网关响应失败") {
		t.Fatalf("读取错误应被包装: %v", err)
	}
	// nil 响应/空 body：报错而不是 panic
	if _, err := readPaymentResponseLimited(nil, 64); err == nil {
		t.Fatal("nil 响应应报错")
	}
	if _, err := readPaymentResponseLimited(&http.Response{}, 64); err == nil {
		t.Fatal("空 body 应报错")
	}
}

func TestReadPaymentResponseLimitedDefaultLimit(t *testing.T) {
	if DefaultPaymentResponseLimit != 2<<20 {
		t.Fatalf("默认上限被改动: %d", DefaultPaymentResponseLimit)
	}
	// maxBytes<=0 使用默认上限：小响应正常
	if _, err := readPaymentResponseLimited(respWithBody([]byte("ok")), 0); err != nil {
		t.Fatalf("使用默认上限读取小响应失败: %v", err)
	}
}
