package services

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"cboard/v2/internal/utils"
)

var epayHTTPClient = newPaymentHTTPClient(10 * time.Second)

// EpayConfig holds the EasyPay gateway configuration
type EpayConfig struct {
	Gateway    string // e.g. https://某站点
	MerchantID string
	SecretKey  string
}

// GetEpayConfig reads EasyPay gateway settings from system_configs.
func GetEpayConfig() (*EpayConfig, error) {
	m := utils.GetSettings("pay_epay_gateway", "pay_epay_merchant_id", "pay_epay_secret_key")

	if m["pay_epay_gateway"] == "" || m["pay_epay_merchant_id"] == "" || m["pay_epay_secret_key"] == "" {
		return nil, fmt.Errorf("易支付网关未配置")
	}

	return &EpayConfig{
		Gateway:    strings.TrimRight(m["pay_epay_gateway"], "/"),
		MerchantID: m["pay_epay_merchant_id"],
		SecretKey:  m["pay_epay_secret_key"],
	}, nil
}

// EpayCreateOrder calls the EasyPay API to create a payment order
// payType: "alipay" or "wxpay" or "qqpay"
// Returns the payment page URL that the user should be redirected to
func EpayCreateOrder(cfg *EpayConfig, payType, outTradeNo, name string, money string, notifyURL, returnURL string) (string, error) {
	params := gatewayCommonOrderParams(cfg.MerchantID, payType, outTradeNo, name, money, notifyURL)
	params["return_url"] = returnURL
	params["sign"] = gatewaySignMD5(params, cfg.SecretKey)
	params["sign_type"] = "MD5"

	// Build the payment page URL (GET redirect mode)
	u, err := url.Parse(cfg.Gateway + "/submit.php")
	if err != nil {
		return "", fmt.Errorf("构建易支付支付地址失败: %w", err)
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	return u.String(), nil
}

// EpayVerifySign verifies the callback signature from EasyPay.
// 协议口径：签名大小写敏感 + 常量时间比较（与码支付的 EqualFold 不同，勿混用）。
func EpayVerifySign(params map[string]string, secretKey string) bool {
	return gatewayVerifySignConstantTime(params, secretKey, params["sign"])
}

// EpayRefund refunds an EasyPay order through the gateway API.
// Most EasyPay-compatible gateways expose api.php?act=refund with merchant key,
// out_trade_no and/or trade_no. We send both order numbers when available.
func EpayRefund(cfg *EpayConfig, outTradeNo, tradeNo, refundAmount string) error {
	if cfg == nil {
		return fmt.Errorf("易支付网关未配置")
	}
	if strings.TrimSpace(outTradeNo) == "" && strings.TrimSpace(tradeNo) == "" {
		return fmt.Errorf("缺少易支付商户订单号或平台订单号")
	}

	endpoint := cfg.Gateway + "/api.php?" + gatewayRefundParams(cfg.MerchantID, cfg.SecretKey, outTradeNo, tradeNo, refundAmount).Encode()
	resp, err := epayHTTPClient.Get(endpoint)
	if err != nil {
		return fmt.Errorf("易支付退款请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := readPaymentResponseLimited(resp, DefaultPaymentResponseLimit)
	if readErr != nil {
		return fmt.Errorf("易支付退款响应读取失败: %w", readErr)
	}
	return parseGatewayRefundResponse("易支付", resp.StatusCode, body)
}

// EpayGateway 易支付网关实现
type EpayGateway struct {
	config *EpayConfig
}

// NewEpayGateway 创建易支付网关实例
func NewEpayGateway() (*EpayGateway, error) {
	config, err := GetEpayConfig()
	if err != nil {
		return nil, err
	}
	return &EpayGateway{config: config}, nil
}

// GetConfig 获取支付配置
func (g *EpayGateway) GetConfig() (interface{}, error) {
	config, err := loadGatewayConfig(g.config, GetEpayConfig)
	if err != nil {
		return nil, err
	}
	g.config = config
	return config, nil
}

// IsConfigured 检查是否已配置
func (g *EpayGateway) IsConfigured() bool {
	_, err := GetEpayConfig()
	return err == nil
}

// CreatePayment 创建支付
// 注意：Epay 需要指定支付类型（alipay/wxpay/qqpay）
func (g *EpayGateway) CreatePayment(orderNo string, amount float64, subject, returnURL, notifyURL string) (interface{}, error) {
	config, err := loadGatewayConfig(g.config, GetEpayConfig)
	if err != nil {
		return nil, err
	}
	g.config = config

	// 默认使用支付宝
	payType := "alipay"
	amountStr := formatPaymentAmount(amount)

	payURL, err := EpayCreateOrder(g.config, payType, orderNo, subject, amountStr, notifyURL, returnURL)
	if err != nil {
		return nil, err
	}

	return gatewayPayResult(payURL, "", orderNo, amount, payType), nil
}

// CreatePaymentWithType 创建指定类型的支付
func (g *EpayGateway) CreatePaymentWithType(payType, orderNo string, amount float64, subject, returnURL, notifyURL string) (interface{}, error) {
	config, err := loadGatewayConfig(g.config, GetEpayConfig)
	if err != nil {
		return nil, err
	}
	g.config = config

	amountStr := formatPaymentAmount(amount)
	payURL, err := EpayCreateOrder(g.config, payType, orderNo, subject, amountStr, notifyURL, returnURL)
	if err != nil {
		return nil, err
	}

	return gatewayPayResult(payURL, "", orderNo, amount, payType), nil
}

// VerifyCallback 验证回调签名
func (g *EpayGateway) VerifyCallback(data map[string]interface{}) bool {
	config, err := loadGatewayConfig(g.config, GetEpayConfig)
	if err != nil {
		return false
	}
	g.config = config
	if config.SecretKey == "" {
		return false
	}

	return EpayVerifySign(stringifyCallbackParams(data), config.SecretKey)
}

// GetName 获取网关名称
func (g *EpayGateway) GetName() string {
	return "epay"
}

// GetDisplayName 获取显示名称
func (g *EpayGateway) GetDisplayName() string {
	return "易支付"
}

// ValidateConfig 验证配置
func (g *EpayGateway) ValidateConfig() error {
	if g.config == nil {
		return validateGatewayConfig(false, "易支付", "", "", "")
	}
	return validateGatewayConfig(true, "易支付", g.config.Gateway, g.config.MerchantID, g.config.SecretKey)
}
