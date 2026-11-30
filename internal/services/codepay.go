package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cboard/v2/internal/utils"
)

var codepayHTTPClient = newPaymentHTTPClient(30 * time.Second)

// CodepayConfig holds the CodePay gateway configuration
type CodepayConfig struct {
	Gateway    string // e.g. https://mzf.akwl.net
	MerchantID string
	SecretKey  string
	NotifyURL  string
	ReturnURL  string
	BaseURL    string
}

// CodepayResponse represents the mapi.php JSON response
type CodepayResponse struct {
	Code      int    `json:"code"`
	Msg       string `json:"msg"`
	TradeNo   string `json:"trade_no"`
	PayURL    string `json:"payurl"`
	QRCode    string `json:"qrcode"`
	URLScheme string `json:"urlscheme"`
	Money     string `json:"money"`
	Type      string `json:"type"`
}

// GetCodepayConfig reads CodePay gateway settings from system_configs.
func GetCodepayConfig() (*CodepayConfig, error) {
	m := utils.GetSettings(
		"pay_codepay_gateway",
		"pay_codepay_merchant_id",
		"pay_codepay_secret_key",
		"pay_codepay_notify_url",
		"pay_codepay_return_url",
		"pay_codepay_base_url",
	)

	if m["pay_codepay_gateway"] == "" || m["pay_codepay_merchant_id"] == "" || m["pay_codepay_secret_key"] == "" {
		return nil, fmt.Errorf("码支付网关未配置")
	}

	gateway := strings.TrimRight(m["pay_codepay_gateway"], "/")

	return &CodepayConfig{
		Gateway:    gateway,
		MerchantID: m["pay_codepay_merchant_id"],
		SecretKey:  m["pay_codepay_secret_key"],
		NotifyURL:  normalizePublicBaseURL(strings.TrimSpace(m["pay_codepay_notify_url"])),
		ReturnURL:  normalizePublicBaseURL(strings.TrimSpace(m["pay_codepay_return_url"])),
		BaseURL:    normalizePublicBaseURL(strings.TrimSpace(m["pay_codepay_base_url"])),
	}, nil
}

func codepayAPIURL(gateway string) string {
	if strings.HasSuffix(gateway, "/xpay/epay") {
		return gateway + "/mapi.php"
	}
	return gateway + "/xpay/epay/mapi.php"
}

// codepaySubmitURL builds the submit.php URL from gateway address
func codepaySubmitURL(gateway string) string {
	if strings.HasSuffix(gateway, "/xpay/epay") {
		return gateway + "/submit.php"
	}
	return gateway + "/xpay/epay/submit.php"
}

func codepayRefundURL(gateway string) string {
	if strings.HasSuffix(gateway, "/xpay/epay") {
		return gateway + "/api.php"
	}
	return gateway + "/xpay/epay/api.php"
}

func CodepayBuildURLs(cfg *CodepayConfig, orderNo string) (notifyURL, returnURL string) {
	if cfg == nil {
		return "", ""
	}

	if cfg.NotifyURL != "" {
		notifyURL = cfg.NotifyURL
	} else {
		baseURL := cfg.BaseURL
		if baseURL == "" {
			baseURL = GetPaymentPublicBaseURL()
		}
		if baseURL != "" {
			notifyURL = baseURL + "/api/v1/payment/notify/codepay"
		}
	}

	if cfg.ReturnURL != "" {
		returnURL = cfg.ReturnURL
	} else {
		baseURL := cfg.BaseURL
		if baseURL == "" {
			baseURL = GetPaymentPublicBaseURL()
		}
		if baseURL != "" {
			returnURL = baseURL + "/api/v1/payment/success"
		}
	}

	if returnURL != "" && orderNo != "" {
		separator := "?"
		if strings.Contains(returnURL, "?") {
			separator = "&"
		}
		returnURL += separator + "order_no=" + url.QueryEscape(orderNo)
	}

	return notifyURL, returnURL
}

type CodepayResult struct {
	PaymentURL string
	Mode       string
}

// CodepayCreateOrder creates a payment order via CodePay
// First tries mapi.php for QR/page data, falls back to submit.php page redirect
func CodepayCreateOrder(cfg *CodepayConfig, payType, outTradeNo, name, money, notifyURL, returnURL string) (*CodepayResult, error) {
	params := gatewayCommonOrderParams(cfg.MerchantID, payType, outTradeNo, name, money, notifyURL)
	if returnURL != "" {
		params["return_url"] = returnURL
	}

	params["sign"] = gatewaySignMD5(params, cfg.SecretKey)
	params["sign_type"] = "MD5"

	apiURL := codepayAPIURL(cfg.Gateway)
	utils.LogInfo("码支付发起mapi请求: URL=%s, Order=%s, Amount=%s, Type=%s", apiURL, outTradeNo, money, payType)

	formData := url.Values{}
	for k, v := range params {
		formData.Set(k, v)
	}

	resp, err := codepayHTTPClient.PostForm(apiURL, formData)
	if err == nil {
		defer resp.Body.Close()
		body, readErr := readPaymentResponseLimited(resp, DefaultPaymentResponseLimit)
		if readErr == nil && resp.StatusCode == http.StatusOK {
			respStr := strings.TrimSpace(string(body))
			utils.LogInfo("码支付mapi响应: %s", respStr)

			if strings.HasPrefix(respStr, "http://") || strings.HasPrefix(respStr, "https://") {
				return &CodepayResult{PaymentURL: respStr, Mode: "redirect"}, nil
			}

			var codepayResp CodepayResponse
			if json.Unmarshal(body, &codepayResp) == nil && codepayResp.Code == 1 {
				utils.LogInfo("码支付mapi返回: code=%d, trade_no=%s, payurl=%s, qrcode=%s, urlscheme=%s, type=%s",
					codepayResp.Code, codepayResp.TradeNo, codepayResp.PayURL, codepayResp.QRCode, codepayResp.URLScheme, codepayResp.Type)

				if codepayResp.QRCode != "" {
					return &CodepayResult{PaymentURL: codepayResp.QRCode, Mode: "qrcode"}, nil
				}
				if codepayResp.PayURL != "" {
					return &CodepayResult{PaymentURL: codepayResp.PayURL, Mode: "qrcode"}, nil
				}
				if codepayResp.URLScheme != "" {
					return &CodepayResult{PaymentURL: codepayResp.URLScheme, Mode: "redirect"}, nil
				}
			}
		}
	}

	utils.LogInfo("码支付mapi未返回可直接使用的支付链接，改用submit.php签名页面: Order=%s", outTradeNo)
	submitURL := codepaySubmitURL(cfg.Gateway)
	submitParams := url.Values{}
	for k, v := range params {
		submitParams.Set(k, v)
	}
	return &CodepayResult{PaymentURL: fmt.Sprintf("%s?%s", submitURL, submitParams.Encode()), Mode: "page"}, nil
}

// CodepayRefund refunds a CodePay order through the EasyPay-compatible API.
func CodepayRefund(cfg *CodepayConfig, outTradeNo, tradeNo, refundAmount string) error {
	if cfg == nil {
		return fmt.Errorf("码支付网关未配置")
	}
	if strings.TrimSpace(outTradeNo) == "" && strings.TrimSpace(tradeNo) == "" {
		return fmt.Errorf("缺少码支付商户订单号或平台订单号")
	}

	endpoint := codepayRefundURL(cfg.Gateway) + "?" + gatewayRefundParams(cfg.MerchantID, cfg.SecretKey, outTradeNo, tradeNo, refundAmount).Encode()
	resp, err := codepayHTTPClient.Get(endpoint)
	if err != nil {
		return fmt.Errorf("码支付退款请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := readPaymentResponseLimited(resp, DefaultPaymentResponseLimit)
	if readErr != nil {
		return fmt.Errorf("码支付退款响应读取失败: %w", readErr)
	}
	return parseGatewayRefundResponse("码支付", resp.StatusCode, body)
}

// CodepayVerifySign verifies the callback signature from CodePay.
// 历史口径：码支付回调签名为大小写不敏感（EqualFold），与易支付不同，保持行为不变。
func CodepayVerifySign(params map[string]string, secretKey string) bool {
	return gatewayVerifySignFold(params, secretKey, params["sign"])
}

// CodepayGateway 码支付网关实现
type CodepayGateway struct {
	config *CodepayConfig
}

// NewCodepayGateway 创建码支付网关实例
func NewCodepayGateway() (*CodepayGateway, error) {
	config, err := GetCodepayConfig()
	if err != nil {
		return nil, err
	}
	return &CodepayGateway{config: config}, nil
}

// GetConfig 获取支付配置
func (g *CodepayGateway) GetConfig() (interface{}, error) {
	config, err := loadGatewayConfig(g.config, GetCodepayConfig)
	if err != nil {
		return nil, err
	}
	g.config = config
	return config, nil
}

// IsConfigured 检查是否已配置
func (g *CodepayGateway) IsConfigured() bool {
	_, err := GetCodepayConfig()
	return err == nil
}

// CreatePayment 创建支付（默认支付宝）
func (g *CodepayGateway) CreatePayment(orderNo string, amount float64, subject, returnURL, notifyURL string) (interface{}, error) {
	return g.CreatePaymentWithType("alipay", orderNo, amount, subject, returnURL, notifyURL)
}

// CreatePaymentWithType 创建指定类型的支付
func (g *CodepayGateway) CreatePaymentWithType(payType, orderNo string, amount float64, subject, returnURL, notifyURL string) (interface{}, error) {
	config, err := loadGatewayConfig(g.config, GetCodepayConfig)
	if err != nil {
		return nil, err
	}
	g.config = config

	amountStr := formatPaymentAmount(amount)
	payURL, err := CodepayCreateOrder(g.config, payType, orderNo, subject, amountStr, notifyURL, returnURL)
	if err != nil {
		return nil, err
	}

	return gatewayPayResult(payURL.PaymentURL, payURL.Mode, orderNo, amount, payType), nil
}

// VerifyCallback 验证回调签名
func (g *CodepayGateway) VerifyCallback(data map[string]interface{}) bool {
	config, err := loadGatewayConfig(g.config, GetCodepayConfig)
	if err != nil {
		return false
	}
	g.config = config
	if config.SecretKey == "" {
		return false
	}

	return CodepayVerifySign(stringifyCallbackParams(data), config.SecretKey)
}

// GetName 获取网关名称
func (g *CodepayGateway) GetName() string {
	return "codepay"
}

// GetDisplayName 获取显示名称
func (g *CodepayGateway) GetDisplayName() string {
	return "码支付"
}

// ValidateConfig 验证配置
func (g *CodepayGateway) ValidateConfig() error {
	if g.config == nil {
		return validateGatewayConfig(false, "码支付", "", "", "")
	}
	return validateGatewayConfig(true, "码支付", g.config.Gateway, g.config.MerchantID, g.config.SecretKey)
}
