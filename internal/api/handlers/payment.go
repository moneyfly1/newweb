package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cboard/v2/internal/database"
	"cboard/v2/internal/models"
	"cboard/v2/internal/services"
	"cboard/v2/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// errOrderNotPayable 订单在创建支付事务内已不是 pending（已支付/已取消），
// 用于把「并发支付/重复提交」映射成 400 而不是 500。
var errOrderNotPayable = errors.New("order not payable")

// 支付金额换算的统一口径。
//
// 默认汇率与最低金额此前散落在三个地方各写一遍（创建 Stripe 支付、创建加密货币支付、
// Stripe 回调金额校验），必须永远一致，否则会出现「按 7.2 下单、按别的汇率校验」
// 这种金额不匹配告警。集中为常量，改一处即全局生效。
const (
	// defaultUSDExchangeRate 后台未配置 pay_stripe_exchange_rate / pay_crypto_exchange_rate 时使用的默认汇率
	defaultUSDExchangeRate = 7.2
	// stripeMinAmountCents Stripe 允许的最低金额（美分）
	stripeMinAmountCents = 50
)

type paymentTarget struct {
	Order             *models.Order
	Recharge          *models.RechargeRecord
	PayAmount         float64
	TransactionPrefix string
	OrderNo           string
	Subject           string
	ReturnPath        string
}

type gatewayResponseExtras map[string]interface{}

func createPaymentTransaction(db *gorm.DB, userID uint, paymentMethodID uint, target paymentTarget) (*models.PaymentTransaction, error) {
	txID := fmt.Sprintf("%s%d%s", target.TransactionPrefix, time.Now().Unix(), utils.GenerateRandomString(8))
	transaction := models.PaymentTransaction{
		UserID:          userID,
		PaymentMethodID: paymentMethodID,
		Amount:          target.PayAmount,
		Currency:        "CNY",
		TransactionID:   &txID,
		Status:          models.PayStatusPending,
	}
	if target.Order != nil {
		transaction.OrderID = target.Order.ID
	}
	if target.Recharge != nil {
		paymentData := fmt.Sprintf(`{"recharge_id":%d}`, target.Recharge.ID)
		transaction.PaymentData = &paymentData
	}
	if err := db.Create(&transaction).Error; err != nil {
		return nil, err
	}
	return &transaction, nil
}

func updateRechargePaymentInfo(db *gorm.DB, record *models.RechargeRecord, payType string, txID string) error {
	if record == nil {
		return nil
	}
	pmName := payType
	return db.Model(record).Updates(map[string]interface{}{
		"payment_method":         &pmName,
		"payment_transaction_id": &txID,
	}).Error
}

func updateOrderPaymentInfo(db *gorm.DB, order *models.Order, payType string, txID string) error {
	if order == nil {
		return nil
	}
	pmName := payType
	return db.Model(order).Updates(map[string]interface{}{
		"payment_method_name":    &pmName,
		"payment_transaction_id": &txID,
	}).Error
}

func storeRechargePaymentURL(db *gorm.DB, record *models.RechargeRecord, paymentURL string) error {
	if record == nil {
		return nil
	}
	return db.Model(record).Update("payment_url", paymentURL).Error
}

func buildPaymentSuccessURL(orderNo string) string {
	siteURL := services.GetSiteURL()
	if siteURL == "" {
		return ""
	}
	return siteURL + "/payment/return?order_no=" + orderNo
}

func buildPaymentURLResult(payType, orderNo, transactionID string, amount float64, paymentURL string, extras gatewayResponseExtras) gin.H {
	result := gin.H{
		"message":        "支付创建成功",
		"order_no":       orderNo,
		"transaction_id": transactionID,
		"amount":         amount,
		"pay_type":       payType,
	}
	if paymentURL != "" {
		result["payment_url"] = paymentURL
	}
	for k, v := range extras {
		result[k] = v
	}
	return result
}

// createAlipayDirectPayment 处理支付宝直连（AppID+私钥）支付创建。
// 支持订单（target.Order）与充值（target.Recharge）两类业务。
//
// 返回值语义（CreatePayment 需要据此决定是否补偿已扣余额）：
//   - handled=false：本渠道未配置，调用方应回退到易支付；
//   - handled=true, ok=true：已创建成功（或成功响应已写回）；
//   - handled=true, ok=false：已处理错误响应，但支付**未创建**，调用方需回退已扣余额。
func createAlipayDirectPayment(c *gin.Context, db *gorm.DB, target paymentTarget, transaction *models.PaymentTransaction, isMobile bool) (handled bool, ok bool) {
	if !services.IsDirectAlipayConfigured() {
		return false, false
	}
	alipayCfg, err := services.GetAlipayConfig()
	if err != nil {
		return false, false
	}
	notifyURL, returnURL := services.BuildPaymentURLs("alipay", target.OrderNo)
	if alipayCfg.IsProduction && (notifyURL == "" || returnURL == "") {
		utils.BadRequest(c, "支付宝生产环境支付地址配置无效，请检查支付公网域名配置")
		return true, false
	}
	outTradeNo := safeTransactionID(transaction.TransactionID)
	utils.LogPayment("[CreatePayment] 使用 txID 作为 out_trade_no: %s (order_no: %s)", outTradeNo, target.OrderNo)
	var (
		payRes *services.AlipayPayResult
		perr   error
	)
	amountStr := fmt.Sprintf("%.2f", target.PayAmount)
	if isMobile && !services.AlipayPreferQrOnMobile() {
		// 手机端走手机网站支付：得到的是可跳转支付宝 App 的网页
		// （只有该产品已签约时才该走这里，见 AlipayPreferQrOnMobile 的说明）
		payURL, werr := services.AlipayCreateWapOrder(alipayCfg, outTradeNo, target.Subject, amountStr, notifyURL, returnURL)
		perr = werr
		if werr == nil {
			payRes = &services.AlipayPayResult{URL: payURL, Mode: "page"}
		}
	} else {
		// 桌面端，或手机端选择二维码：走当面付（唯一已签约、能真正付掉的产品）
		payRes, perr = services.AlipayCreateOrderEx(alipayCfg, outTradeNo, target.Subject, amountStr, notifyURL, returnURL)
	}
	if perr != nil {
		utils.LogError("[payment] 直接支付宝失败: %v", perr)
		utils.BadRequest(c, perr.Error())
		return true, false
	}
	paymentURL, paymentMode := payRes.URL, payRes.Mode
	if target.Order != nil {
		ptxID := outTradeNo
		if err := db.Model(target.Order).Update("payment_transaction_id", &ptxID).Error; err != nil {
			utils.InternalError(c, "更新订单支付信息失败")
			return true, false
		}
	}
	if target.Recharge != nil {
		if err := db.Model(target.Recharge).Updates(map[string]interface{}{
			"payment_url":            &paymentURL,
			"payment_transaction_id": &outTradeNo,
		}).Error; err != nil {
			utils.InternalError(c, "更新充值支付信息失败")
			return true, false
		}
	}
	utils.LogPayment("[CreatePayment] ✅ 支付宝订单创建成功 - txID=%s, order_no=%s, mode=%s", outTradeNo, target.OrderNo, paymentMode)
	utils.Success(c, buildPaymentURLResult("alipay", target.OrderNo, outTradeNo, target.PayAmount, paymentURL, gatewayResponseExtras{"payment_mode": paymentMode}))
	return true, true
}

func createNonAlipayPayment(db *gorm.DB, payConfig models.PaymentConfig, target paymentTarget, transaction *models.PaymentTransaction) (gin.H, error) {
	txID := safeTransactionID(transaction.TransactionID)

	if payConfig.PayType == "epay" || payConfig.PayType == "wxpay" || payConfig.PayType == "qqpay" {
		epayCfg, err := services.GetEpayConfig()
		if err != nil {
			return nil, fmt.Errorf("易支付网关未配置，请在系统设置中配置")
		}
		epayType := payConfig.PayType
		if epayType == "epay" {
			epayType = "alipay"
		}
		notifyURL, returnURL := services.BuildPaymentURLs("epay", target.OrderNo)
		paymentURL, err := services.EpayCreateOrder(epayCfg, epayType, txID, target.Subject, fmt.Sprintf("%.2f", target.PayAmount), notifyURL, returnURL)
		if err != nil {
			return nil, fmt.Errorf("创建支付订单失败: %w", err)
		}
		if err := updateOrderPaymentInfo(db, target.Order, payConfig.PayType, txID); err != nil {
			return nil, fmt.Errorf("保存订单支付信息失败: %w", err)
		}
		if err := storeRechargePaymentURL(db, target.Recharge, paymentURL); err != nil {
			return nil, fmt.Errorf("保存支付链接失败: %w", err)
		}
		return buildPaymentURLResult(payConfig.PayType, target.OrderNo, txID, target.PayAmount, paymentURL, nil), nil
	}

	if payConfig.PayType == "codepay" || payConfig.PayType == "codepay_alipay" || payConfig.PayType == "codepay_wxpay" {
		codepayCfg, err := services.GetCodepayConfig()
		if err != nil {
			return nil, fmt.Errorf("码支付网关未配置，请在系统设置中配置")
		}
		codepayType := "alipay"
		if payConfig.PayType == "codepay_wxpay" {
			codepayType = "wxpay"
		}
		notifyURL, returnURL := services.BuildPaymentURLs("codepay", target.OrderNo)
		if codepayCfg.NotifyURL != "" || codepayCfg.ReturnURL != "" || codepayCfg.BaseURL != "" {
			notifyURL, returnURL = services.CodepayBuildURLs(codepayCfg, target.OrderNo)
		}
		codepayResult, err := services.CodepayCreateOrder(codepayCfg, codepayType, txID, target.Subject, fmt.Sprintf("%.2f", target.PayAmount), notifyURL, returnURL)
		if err != nil {
			return nil, fmt.Errorf("创建码支付订单失败: %w", err)
		}
		if err := updateOrderPaymentInfo(db, target.Order, payConfig.PayType, txID); err != nil {
			return nil, fmt.Errorf("保存订单支付信息失败: %w", err)
		}
		if err := storeRechargePaymentURL(db, target.Recharge, codepayResult.PaymentURL); err != nil {
			return nil, fmt.Errorf("保存支付链接失败: %w", err)
		}
		return buildPaymentURLResult(payConfig.PayType, target.OrderNo, txID, target.PayAmount, codepayResult.PaymentURL, gatewayResponseExtras{"payment_mode": codepayResult.Mode}), nil
	}

	if payConfig.PayType == "stripe" {
		stripeCfg, err := services.GetStripeConfig()
		if err != nil {
			return nil, fmt.Errorf("Stripe 未配置")
		}
		// 汇率读取与「元→分」换算统一走 utils：
		// 此前创建与回调校验各写一套（一个截断、一个四舍五入），同一个订单两边可能差 1 分。
		rate := utils.ExchangeRate("pay_stripe_exchange_rate", defaultUSDExchangeRate)
		amountUSD := target.PayAmount / rate
		amountCents := utils.YuanToCentsAtLeast(amountUSD, stripeMinAmountCents)
		successURL := buildPaymentSuccessURL(target.OrderNo)
		if successURL == "" {
			return nil, fmt.Errorf("站点域名未配置，请检查 site_url")
		}
		cancelURL := services.GetSiteURL() + target.ReturnPath
		_, checkoutURL, err := services.StripeCreateCheckoutSession(stripeCfg, txID, target.Subject, amountCents, "usd", successURL, cancelURL)
		if err != nil {
			return nil, fmt.Errorf("创建 Stripe 支付失败: %w", err)
		}
		if err := storeRechargePaymentURL(db, target.Recharge, checkoutURL); err != nil {
			return nil, fmt.Errorf("保存支付链接失败: %w", err)
		}
		return buildPaymentURLResult("stripe", target.OrderNo, txID, target.PayAmount, checkoutURL, nil), nil
	}

	if payConfig.PayType == "crypto" {
		cryptoCfg, err := services.GetCryptoConfig()
		if err != nil {
			return nil, fmt.Errorf("加密货币支付未配置")
		}
		rate := utils.ExchangeRate("pay_crypto_exchange_rate", defaultUSDExchangeRate)
		amountUSDT := target.PayAmount / rate
		return buildPaymentURLResult("crypto", target.OrderNo, txID, target.PayAmount, "", gatewayResponseExtras{
			"message": "请转账到以下地址",
			"crypto_info": gin.H{
				"wallet_address": cryptoCfg.WalletAddress,
				"network":        cryptoCfg.Network,
				"currency":       cryptoCfg.Currency,
				"amount_usdt":    fmt.Sprintf("%.2f", amountUSDT),
			},
		}), nil
	}

	return buildPaymentURLResult(payConfig.PayType, target.OrderNo, txID, target.PayAmount, "", nil), nil
}

func loadOrderPaymentTarget(db *gorm.DB, userID uint, orderID uint) (*paymentTarget, error) {
	var order models.Order
	if err := db.Where("id = ? AND user_id = ? AND status = ?", orderID, userID, models.OrderStatusPending).First(&order).Error; err != nil {
		return nil, err
	}
	payAmount := order.Amount
	if order.FinalAmount != nil {
		payAmount = *order.FinalAmount
	}
	var pkg models.Package
	subject := "订单-" + order.OrderNo
	if err := db.First(&pkg, order.PackageID).Error; err == nil {
		subject = pkg.Name
	}
	return &paymentTarget{
		Order:             &order,
		PayAmount:         payAmount,
		TransactionPrefix: "PAY",
		OrderNo:           order.OrderNo,
		Subject:           subject,
		ReturnPath:        "/order",
	}, nil
}

func loadRechargePaymentTarget(db *gorm.DB, userID uint, rechargeID uint) (*paymentTarget, error) {
	var record models.RechargeRecord
	if err := db.Where("id = ? AND user_id = ? AND status = ?", rechargeID, userID, models.RechargeStatusPending).First(&record).Error; err != nil {
		return nil, err
	}
	return &paymentTarget{
		Recharge:          &record,
		PayAmount:         record.Amount,
		TransactionPrefix: "RCH",
		OrderNo:           record.OrderNo,
		Subject:           "充值-" + record.OrderNo,
		ReturnPath:        "/recharge",
	}, nil
}

func handleFormGatewayNotify(c *gin.Context, db *gorm.DB, callbackType string, configLoader func() (string, error), verify func(map[string]string, string) bool, paymentMethod string, statusResolver func(map[string]string) string) {
	utils.LogCallback("========== 开始处理%s回调 ==========", paymentMethod)
	utils.LogCallback("Method: %s, URL: %s, IP: %s", c.Request.Method, utils.MaskSensitiveParams(c.Request.URL.String()), utils.GetRealClientIP(c))

	params := make(map[string]string)
	if c.Request.Method == "GET" {
		for k, v := range c.Request.URL.Query() {
			if len(v) > 0 {
				params[k] = v[0]
			}
		}
	} else {
		if err := c.Request.ParseForm(); err != nil {
			utils.SysError("payment", fmt.Sprintf("%s回调解析表单失败: %v", paymentMethod, err))
			c.String(400, "fail")
			return
		}
		for k, v := range c.Request.PostForm {
			if len(v) > 0 {
				params[k] = v[0]
			}
		}
	}

	secretKey, err := configLoader()
	if err != nil {
		c.String(400, "fail")
		return
	}
	if !verify(params, secretKey) {
		utils.SysError("payment", fmt.Sprintf("%s回调签名验证失败", paymentMethod))
		c.String(400, "sign error")
		return
	}

	tradeStatus := statusResolver(params)
	utils.LogCallback("[%s] trade_status=%s out_trade_no=%s trade_no=%s money=%s", paymentMethod, tradeStatus, params["out_trade_no"], params["trade_no"], params["money"])
	if tradeStatus != "TRADE_SUCCESS" {
		utils.LogCallback("[%s] 交易状态非成功，忽略回调", paymentMethod)
		c.String(200, "success")
		return
	}

	outTradeNo := params["out_trade_no"]
	tradeNo := params["trade_no"]
	callbackMoney := params["money"]
	if models.IsNonceProcessed(db, outTradeNo, callbackType) {
		utils.SysError("payment", fmt.Sprintf("%s回调重放攻击检测: %s", paymentMethod, outTradeNo))
		c.String(200, "success")
		return
	}

	rawJSON, _ := json.Marshal(params)
	rawStr := string(rawJSON)
	var transaction models.PaymentTransaction
	if err := db.Where("transaction_id = ?", outTradeNo).First(&transaction).Error; err != nil {
		callback := models.PaymentCallback{CallbackType: callbackType, CallbackData: rawStr, RawRequest: &rawStr, Processed: false}
		if err := db.Create(&callback).Error; err != nil {
			utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
		}
		c.String(200, "success")
		return
	}

	callback := models.PaymentCallback{
		PaymentTransactionID: transaction.ID,
		CallbackType:         callbackType,
		CallbackData:         rawStr,
		RawRequest:           &rawStr,
		Processed:            true,
	}

	if transaction.Status == models.PayStatusPending {
		err := db.Transaction(func(tx *gorm.DB) error {
			var txn models.PaymentTransaction
			if err := tx.Where("id = ? AND status = ?", transaction.ID, models.PayStatusPending).First(&txn).Error; err != nil {
				return err
			}
			if callbackMoney == "" {
				utils.SysError("payment", fmt.Sprintf("%s回调缺少金额字段: %s", paymentMethod, outTradeNo))
				return fmt.Errorf("回调数据缺少金额字段")
			}
			utils.LogCallback("[%s] 金额校验: expected=%.2f actual=%s out_trade_no=%s", paymentMethod, txn.Amount, callbackMoney, outTradeNo)
			if !amountsMatch(txn.Amount, callbackMoney) {
				expectedAmount := fmt.Sprintf("%.2f", txn.Amount)
				utils.SysError("payment", fmt.Sprintf("%s金额不匹配: 订单 %s, 期望 %s, 实际 %s", paymentMethod, outTradeNo, expectedAmount, callbackMoney))
				return fmt.Errorf("金额不匹配: 期望 %s, 实际 %s", expectedAmount, callbackMoney)
			}
			if err := models.RecordNonce(tx, outTradeNo, callbackType, tradeNo); err != nil {
				return fmt.Errorf("记录 nonce 失败: %w", err)
			}
			callbackJSON := rawStr
			updates := map[string]interface{}{"status": models.PayStatusPaid, "callback_data": &callbackJSON}
			if tradeNo != "" {
				updates["external_transaction_id"] = &tradeNo
			}
			if err := tx.Model(&txn).Updates(updates).Error; err != nil {
				return err
			}
			utils.LogCallback("[%s] 支付事务已标记为 paid: out_trade_no=%s trade_no=%s", paymentMethod, outTradeNo, tradeNo)
			switch getPaymentBusinessKind(&txn) {
			case "recharge":
				if err := handleEpayRechargeCallback(tx, outTradeNo); err != nil {
					return err
				}
			case "order":
				if err := handleGatewayOrderCallback(tx, &txn, paymentMethod); err != nil {
					return err
				}
			default:
				return fmt.Errorf("无法识别支付业务类型")
			}
			return nil
		})
		if err != nil {
			if strings.Contains(err.Error(), "金额不匹配") {
				s := err.Error()
				callback.ProcessingResult = &s
				callback.Processed = false
				if err := db.Create(&callback).Error; err != nil {
					utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
				}
				c.String(200, "success")
				return
			}
			utils.LogCallback("[%s] ⚠️ 回调已处理（重复），忽略: out_trade_no=%s", paymentMethod, outTradeNo)
		} else {
			result := "success"
			callback.ProcessingResult = &result
			utils.LogCallback("[%s] ✅ 回调处理成功: out_trade_no=%s trade_no=%s", paymentMethod, outTradeNo, tradeNo)
		}
	} else {
		utils.LogCallback("[%s] 幂等命中，支付事务已是 %s: out_trade_no=%s", paymentMethod, transaction.Status, outTradeNo)
	}

	if err := db.Create(&callback).Error; err != nil {
		utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
	}
	c.String(200, "success")
}

func amountsMatch(expected float64, callbackAmount string) bool {
	if callbackAmount == "" {
		return false
	}
	actual, err := strconv.ParseFloat(strings.TrimSpace(callbackAmount), 64)
	if err != nil {
		return false
	}
	return math.Abs(actual-expected) < 0.005
}

func GetPaymentMethods(c *gin.Context) {
	// 60s CDN 边缘缓存：支付方式低频变更
	c.Header("Cache-Control", "public, max-age=60")
	db := database.GetDB()
	var configs []models.PaymentConfig
	db.Where("status = ?", 1).Order("sort_order ASC").Find(&configs)
	methods := make([]gin.H, 0, len(configs))
	for _, cfg := range configs {
		methods = append(methods, gin.H{"id": cfg.ID, "pay_type": cfg.PayType, "sort_order": cfg.SortOrder})
	}

	// Read all payment-related system_configs
	var sysConfigs []models.SystemConfig
	db.Where("`key` LIKE ?", "pay_%").Find(&sysConfigs)
	cfgMap := make(map[string]string)
	for _, sc := range sysConfigs {
		cfgMap[sc.Key] = sc.Value
	}

	// Check balance enabled (default true)
	balanceEnabled := cfgMap["pay_balance_enabled"] != "false" && cfgMap["pay_balance_enabled"] != "0"

	// Helper: check if a pay_type already exists in methods
	hasPayType := func(payType string) bool {
		for _, m := range methods {
			if m["pay_type"] == payType {
				return true
			}
		}
		return false
	}

	// Check if epay gateway is configured (required for all online payment types)
	epayConfigured := cfgMap["pay_epay_gateway"] != "" && cfgMap["pay_epay_merchant_id"] != "" && cfgMap["pay_epay_secret_key"] != ""

	// Auto-create PaymentConfig for EasyPay if enabled
	if isEnabled(cfgMap["pay_epay_enabled"]) && epayConfigured {
		if !hasPayType("epay") {
			pc := models.PaymentConfig{PayType: "epay", Status: 1, SortOrder: 100}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("创建支付配置失败(epay): %v", err))
			}
			methods = append(methods, gin.H{"id": pc.ID, "pay_type": "epay", "sort_order": 100})
		}
	}

	// Auto-create PaymentConfig for Alipay if enabled (epay gateway OR direct Alipay configuration)
	alipayDirectConfigured := services.IsDirectAlipayConfigured()
	if isEnabled(cfgMap["pay_alipay_enabled"]) && (epayConfigured || alipayDirectConfigured) {
		if !hasPayType("alipay") {
			pc := models.PaymentConfig{PayType: "alipay", Status: 1, SortOrder: 101}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("创建支付配置失败(alipay): %v", err))
			}
			methods = append(methods, gin.H{"id": pc.ID, "pay_type": "alipay", "sort_order": 101})
		}
	}

	// Auto-create PaymentConfig for WeChat Pay if enabled (routes through epay gateway)
	if isEnabled(cfgMap["pay_wechat_enabled"]) && epayConfigured {
		if !hasPayType("wxpay") {
			pc := models.PaymentConfig{PayType: "wxpay", Status: 1, SortOrder: 102}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("创建支付配置失败(wxpay): %v", err))
			}
			methods = append(methods, gin.H{"id": pc.ID, "pay_type": "wxpay", "sort_order": 102})
		}
	}

	// Auto-create PaymentConfig for Stripe if enabled
	stripeConfigured := cfgMap["pay_stripe_secret_key"] != "" && cfgMap["pay_stripe_publishable_key"] != ""
	if isEnabled(cfgMap["pay_stripe_enabled"]) && stripeConfigured {
		if !hasPayType("stripe") {
			pc := models.PaymentConfig{PayType: "stripe", Status: 1, SortOrder: 103}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("创建支付配置失败(stripe): %v", err))
			}
			methods = append(methods, gin.H{"id": pc.ID, "pay_type": "stripe", "sort_order": 103})
		}
	}

	// Auto-create PaymentConfig for Crypto USDT if enabled
	cryptoConfigured := cfgMap["pay_crypto_wallet_address"] != ""
	if isEnabled(cfgMap["pay_crypto_enabled"]) && cryptoConfigured {
		if !hasPayType("crypto") {
			pc := models.PaymentConfig{PayType: "crypto", Status: 1, SortOrder: 104}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("创建支付配置失败(crypto): %v", err))
			}
			methods = append(methods, gin.H{"id": pc.ID, "pay_type": "crypto", "sort_order": 104})
		}
	}

	// Auto-create PaymentConfig for CodePay if enabled
	codepayConfigured := cfgMap["pay_codepay_gateway"] != "" && cfgMap["pay_codepay_merchant_id"] != "" && cfgMap["pay_codepay_secret_key"] != ""
	if isEnabled(cfgMap["pay_codepay_enabled"]) && codepayConfigured {
		if isEnabled(cfgMap["pay_codepay_alipay_enabled"]) {
			if !hasPayType("codepay_alipay") {
				pc := models.PaymentConfig{PayType: "codepay_alipay", Status: 1, SortOrder: 105}
				if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
					utils.SysError("payment", fmt.Sprintf("创建支付配置失败(codepay_alipay): %v", err))
				}
				methods = append(methods, gin.H{"id": pc.ID, "pay_type": "codepay_alipay", "sort_order": 105})
			}
		}
		if isEnabled(cfgMap["pay_codepay_wxpay_enabled"]) {
			if !hasPayType("codepay_wxpay") {
				pc := models.PaymentConfig{PayType: "codepay_wxpay", Status: 1, SortOrder: 106}
				if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pc).Error; err != nil {
					utils.SysError("payment", fmt.Sprintf("创建支付配置失败(codepay_wxpay): %v", err))
				}
				methods = append(methods, gin.H{"id": pc.ID, "pay_type": "codepay_wxpay", "sort_order": 106})
			}
		}
	}

	utils.Success(c, gin.H{
		"methods":         methods,
		"balance_enabled": balanceEnabled,
	})
}

func isEnabled(val string) bool {
	return val == "true" || val == "1"
}

func CreatePayment(c *gin.Context) {
	var req struct {
		OrderID         uint    `json:"order_id" binding:"required"`
		PaymentMethodID uint    `json:"payment_method_id" binding:"required"`
		IsMobile        bool    `json:"is_mobile"`
		UseBalance      bool    `json:"use_balance"`
		BalanceAmount   float64 `json:"balance_amount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.LogError("[CreatePayment] 参数错误: %v", err)
		utils.BadRequest(c, "参数错误")
		return
	}

	userID := c.GetUint("user_id")
	utils.LogPayment("[CreatePayment] 开始创建支付 - user_id=%d, order_id=%d, payment_method_id=%d, is_mobile=%v, use_balance=%v, balance_amount=%.2f",
		userID, req.OrderID, req.PaymentMethodID, req.IsMobile, req.UseBalance, req.BalanceAmount)

	db := database.GetDB()
	target, err := loadOrderPaymentTarget(db, userID, req.OrderID)
	if err != nil {
		utils.LogError("[CreatePayment] 订单不存在或状态不正确 - order_id=%d, user_id=%d, error=%v", req.OrderID, userID, err)
		utils.NotFound(c, "订单不存在或状态不正确")
		return
	}
	order := target.Order
	utils.LogPayment("[CreatePayment] 找到订单 - order_no=%s, package_id=%d, amount=%.2f",
		order.OrderNo, order.PackageID, target.PayAmount)

	// 支付方式先校验：余额一旦扣除就不应在「支付方式不存在」这种前置错误上白扣
	var payConfig models.PaymentConfig
	if err := db.Where("id = ? AND status = ?", req.PaymentMethodID, 1).First(&payConfig).Error; err != nil {
		utils.NotFound(c, "支付方式不存在或未启用")
		return
	}

	// 余额抵扣参数校验（真正扣款在下方事务内，且幂等）
	requestedBalance := 0.0
	if req.UseBalance && req.BalanceAmount > 0 {
		if req.BalanceAmount > target.PayAmount+0.005 {
			utils.BadRequest(c, "余额抵扣金额超过订单金额")
			return
		}
		balEnabled := utils.GetSetting("pay_balance_enabled")
		if balEnabled == "false" || balEnabled == "0" {
			utils.BadRequest(c, "余额抵扣已关闭")
			return
		}
		requestedBalance = utils.Round2(req.BalanceAmount)
	}

	// 事务：确认订单仍可支付 → 幂等余额抵扣 → 创建支付交易。
	// 三者同事务，避免「扣了余额却没交易」或「重复调用重复扣款」。
	var transaction *models.PaymentTransaction
	paymentAmount := target.PayAmount
	txErr := db.Transaction(func(tx *gorm.DB) error {
		var fresh models.Order
		if err := tx.Where("id = ? AND user_id = ? AND status = ?", order.ID, userID, models.OrderStatusPending).
			First(&fresh).Error; err != nil {
			return errOrderNotPayable
		}
		deducted, err := services.ApplyOrderBalanceDeduction(tx, &fresh, requestedBalance)
		if err != nil {
			return err
		}
		paymentAmount = utils.Round2(target.PayAmount - deducted)
		if paymentAmount < 0 {
			paymentAmount = 0
		}
		payTarget := *target
		payTarget.Order = &fresh
		payTarget.PayAmount = paymentAmount
		txn, err := createPaymentTransaction(tx, userID, req.PaymentMethodID, payTarget)
		if err != nil {
			return err
		}
		transaction = txn
		*target = payTarget
		return nil
	})
	if txErr != nil {
		switch {
		case errors.Is(txErr, errOrderNotPayable):
			utils.BadRequest(c, "订单已支付或已取消")
		case errors.Is(txErr, services.ErrInsufficientBalance):
			utils.BadRequest(c, "余额不足，无法抵扣")
		default:
			utils.SysError("payment", fmt.Sprintf("创建支付事务失败: order=%s user=%d err=%v", order.OrderNo, userID, txErr))
			utils.InternalError(c, "创建支付交易失败")
		}
		return
	}
	utils.LogPayment("[CreatePayment] 余额抵扣后应付 %.2f（订单已抵扣 %.2f）",
		target.PayAmount, services.OrderBalanceDeducted(target.Order.ExtraData))

	// 网关创建失败时补偿已扣余额（避免「余额被扣但拿不到支付链接」）。
	// 只退余额、不删 PaymentTransaction：网关侧可能已建单，删交易会让回调找不到订单。
	refundBalanceOnFailure := func() {
		if _, err := services.RefundOrderBalanceDeduction(db, order.ID); err != nil {
			utils.SysError("payment", fmt.Sprintf("支付创建失败后回退余额抵扣失败: order=%s err=%v", order.OrderNo, err))
		}
	}

	if payConfig.PayType == "alipay" {
		// 直连支付宝（未配置时回退易支付）
		if handled, ok := createAlipayDirectPayment(c, db, *target, transaction, req.IsMobile); handled {
			if !ok {
				refundBalanceOnFailure()
			}
			return
		}

		epayCfg, err := services.GetEpayConfig()
		if err != nil {
			refundBalanceOnFailure()
			utils.BadRequest(c, "支付宝配置不完整，请检查 AppID、私钥等配置")
			return
		}
		notifyURL, returnURL := services.BuildPaymentURLs("epay", order.OrderNo)
		paymentURL, err := services.EpayCreateOrder(epayCfg, "alipay", safeTransactionID(transaction.TransactionID), target.Subject, fmt.Sprintf("%.2f", target.PayAmount), notifyURL, returnURL)
		if err != nil {
			refundBalanceOnFailure()
			utils.InternalError(c, "创建支付订单失败: "+err.Error())
			return
		}
		if err := updateOrderPaymentInfo(db, target.Order, "epay", safeTransactionID(transaction.TransactionID)); err != nil {
			refundBalanceOnFailure()
			utils.InternalError(c, "保存订单支付信息失败: "+err.Error())
			return
		}
		utils.Success(c, buildPaymentURLResult("alipay", order.OrderNo, safeTransactionID(transaction.TransactionID), target.PayAmount, paymentURL, nil))
		return
	}

	result, err := createNonAlipayPayment(db, payConfig, *target, transaction)
	if err != nil {
		refundBalanceOnFailure()
		message := err.Error()
		if strings.Contains(message, "未配置") {
			utils.BadRequest(c, message)
			return
		}
		utils.InternalError(c, message)
		return
	}
	utils.Success(c, result)
}

func CreateRechargePayment(c *gin.Context) {
	var req struct {
		RechargeID      uint `json:"recharge_id" binding:"required"`
		PaymentMethodID uint `json:"payment_method_id" binding:"required"`
		IsMobile        bool `json:"is_mobile"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}
	userID := c.GetUint("user_id")
	db := database.GetDB()
	target, err := loadRechargePaymentTarget(db, userID, req.RechargeID)
	if err != nil {
		utils.NotFound(c, "充值记录不存在或状态不正确")
		return
	}
	record := target.Recharge

	var payConfig models.PaymentConfig
	if err := db.Where("id = ? AND status = ?", req.PaymentMethodID, 1).First(&payConfig).Error; err != nil {
		utils.NotFound(c, "支付方式不存在或未启用")
		return
	}

	transaction, err := createPaymentTransaction(db, userID, req.PaymentMethodID, *target)
	if err != nil {
		utils.InternalError(c, "创建支付交易失败")
		return
	}
	txID := safeTransactionID(transaction.TransactionID)
	if err := updateRechargePaymentInfo(db, record, payConfig.PayType, txID); err != nil {
		utils.InternalError(c, "更新充值记录失败")
		return
	}

	if payConfig.PayType == "alipay" {
		// 直连支付宝（未配置时回退易支付）
		if handled, _ := createAlipayDirectPayment(c, db, *target, transaction, req.IsMobile); handled {
			return
		}

		epayCfg, err := services.GetEpayConfig()
		if err != nil {
			utils.BadRequest(c, "支付宝配置不完整，请检查 AppID、私钥等配置")
			return
		}
		notifyURL, returnURL := services.BuildPaymentURLs("epay", record.OrderNo)
		paymentURL, err := services.EpayCreateOrder(epayCfg, "alipay", txID, target.Subject, fmt.Sprintf("%.2f", target.PayAmount), notifyURL, returnURL)
		if err != nil {
			utils.InternalError(c, "创建支付订单失败: "+err.Error())
			return
		}
		if err := storeRechargePaymentURL(db, record, paymentURL); err != nil {
			utils.InternalError(c, "保存支付链接失败")
			return
		}
		utils.Success(c, buildPaymentURLResult("alipay", record.OrderNo, txID, target.PayAmount, paymentURL, nil))
		return
	}

	result, err := createNonAlipayPayment(db, payConfig, *target, transaction)
	if err != nil {
		message := err.Error()
		if strings.Contains(message, "未配置") {
			utils.BadRequest(c, message)
			return
		}
		utils.InternalError(c, message)
		return
	}
	utils.Success(c, result)
}

func GetPaymentStatus(c *gin.Context) {
	userID := c.GetUint("user_id")
	id := c.Param("id")
	db := database.GetDB()
	var tx models.PaymentTransaction
	if err := db.Where("id = ? AND user_id = ?", id, userID).First(&tx).Error; err != nil {
		utils.NotFound(c, "支付记录不存在")
		return
	}
	if tx.Status == models.PayStatusPending {
		if status, err := tryCompensateAlipayPayment(db, &tx, "status_poll"); err != nil {
			utils.LogError("[Alipay] 状态轮询补偿失败: tx_id=%s error=%v", safeTransactionID(tx.TransactionID), err)
		} else {
			tx.Status = status
		}
	}
	utils.Success(c, gin.H{"status": tx.Status})
}

func safeTransactionID(txID *string) string {
	if txID == nil {
		return ""
	}
	return *txID
}

func buildAlipayCallbackPayload(result *services.AlipayTradeQueryResult) string {
	return fmt.Sprintf(`{"out_trade_no":"%s","trade_no":"%s","trade_status":"%s","total_amount":"%s"}`,
		result.OutTradeNo, result.TradeNo, result.TradeStatus, result.TotalAmount)
}

func finalizeAlipayPayment(db *gorm.DB, transaction *models.PaymentTransaction, tradeNo, totalAmount, source string) (string, bool, error) {
	if transaction == nil || transaction.TransactionID == nil || *transaction.TransactionID == "" {
		return models.PayStatusPending, false, fmt.Errorf("支付事务缺少 transaction_id")
	}
	outTradeNo := *transaction.TransactionID

	if models.IsNonceProcessed(db, outTradeNo, "alipay") {
		utils.LogCallback("[Alipay] 幂等命中，已处理: source=%s out_trade_no=%s", source, outTradeNo)
		var latest models.PaymentTransaction
		if err := db.Where("id = ?", transaction.ID).First(&latest).Error; err == nil {
			return latest.Status, false, nil
		}
		return transaction.Status, false, nil
	}

	var finalStatus string
	err := db.Transaction(func(tx *gorm.DB) error {
		var txn models.PaymentTransaction
		if err := tx.Where("id = ?", transaction.ID).First(&txn).Error; err != nil {
			return err
		}
		finalStatus = txn.Status
		if txn.Status != models.PayStatusPending {
			return nil
		}
		if !amountsMatch(txn.Amount, totalAmount) {
			expectedAmount := fmt.Sprintf("%.2f", txn.Amount)
			return fmt.Errorf("金额不匹配: 期望 %s, 实际 %s", expectedAmount, totalAmount)
		}
		if err := models.RecordNonce(tx, outTradeNo, "alipay", tradeNo); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "unique") {
				return fmt.Errorf("记录 nonce 失败: %w", err)
			}
		}

		callbackJSON := fmt.Sprintf(`{"out_trade_no":"%s","trade_no":"%s","trade_status":"TRADE_SUCCESS","total_amount":"%s","source":"%s"}`,
			outTradeNo, tradeNo, totalAmount, source)
		updates := map[string]interface{}{
			"status":        models.PayStatusPaid,
			"callback_data": &callbackJSON,
		}
		if tradeNo != "" {
			updates["external_transaction_id"] = &tradeNo
		}
		if err := tx.Model(&txn).Updates(updates).Error; err != nil {
			return err
		}

		switch getPaymentBusinessKind(&txn) {
		case "recharge":
			if err := handleEpayRechargeCallback(tx, outTradeNo); err != nil {
				return err
			}
		case "order":
			if err := handleAlipayOrderCallback(tx, &txn); err != nil {
				return err
			}
		default:
			return fmt.Errorf("无法识别支付业务类型")
		}
		finalStatus = models.PayStatusPaid
		return nil
	})
	if err != nil {
		return models.PayStatusPending, false, err
	}
	return finalStatus, finalStatus == models.PayStatusPaid, nil
}

// tryCompensateAlipayPayment 主动查单补偿；原先还返回一个恒被忽略的 bool，已删除（unparam）
func tryCompensateAlipayPayment(db *gorm.DB, transaction *models.PaymentTransaction, source string) (string, error) {
	if transaction == nil || transaction.Status != models.PayStatusPending || transaction.TransactionID == nil || *transaction.TransactionID == "" {
		if transaction == nil {
			return models.PayStatusPending, nil
		}
		return transaction.Status, nil
	}
	if !strings.HasPrefix(*transaction.TransactionID, "RCH") && transaction.OrderID == 0 {
		return transaction.Status, nil
	}

	cfg, err := services.GetAlipayConfig()
	if err != nil {
		return transaction.Status, err
	}

	outTradeNo := *transaction.TransactionID
	utils.LogCallback("[Alipay] 主动查单补偿: source=%s out_trade_no=%s", source, outTradeNo)
	result, err := services.AlipayQueryTrade(cfg, outTradeNo)
	if err != nil {
		return transaction.Status, err
	}
	if result.OutTradeNo != "" && result.OutTradeNo != outTradeNo {
		return transaction.Status, fmt.Errorf("查单返回的 out_trade_no 不匹配: expected=%s actual=%s", outTradeNo, result.OutTradeNo)
	}
	if result.TradeStatus != "TRADE_SUCCESS" && result.TradeStatus != "TRADE_FINISHED" {
		utils.LogCallback("[Alipay] 主动查单未确认支付成功: source=%s out_trade_no=%s status=%s", source, outTradeNo, result.TradeStatus)
		return transaction.Status, nil
	}

	status, compensated, err := finalizeAlipayPayment(db, transaction, result.TradeNo, result.TotalAmount, source)
	if err != nil {
		return transaction.Status, err
	}

	callbackJSON := buildAlipayCallbackPayload(result)
	callback := models.PaymentCallback{
		PaymentTransactionID: transaction.ID,
		CallbackType:         "alipay_query_" + source,
		CallbackData:         callbackJSON,
		RawRequest:           &callbackJSON,
		Processed:            compensated || status == models.PayStatusPaid,
	}
	resultText := status
	callback.ProcessingResult = &resultText
	if err := db.Create(&callback).Error; err != nil {
		utils.SysError("payment", fmt.Sprintf("保存支付宝补偿查询日志失败: %v", err))
	}

	transaction.Status = status
	return status, nil
}

func PaymentNotify(c *gin.Context) {
	payType := c.Param("type")
	db := database.GetDB()

	// EasyPay uses form-encoded GET/POST params, not JSON body
	if payType == "epay" {
		handleEpayNotify(c, db)
		return
	}

	// Direct Alipay callback
	if payType == "alipay" {
		handleAlipayNotify(c, db)
		return
	}

	// Stripe webhook callback
	if payType == "stripe" {
		handleStripeWebhook(c, db)
		return
	}

	// CodePay callback (same protocol as EasyPay)
	if payType == "codepay" {
		handleCodepayNotify(c, db)
		return
	}

	// 安全修复（P0）：此前的"通用 JSON 回调分支"不验证任何签名，
	// 攻击者只要知道某个 pending 支付事务的 transaction_id（用户下单时接口会返回），
	// 伪造 POST /api/v1/payment/notify/wxpay（或任意存在的 pay_type）即可把订单标记为已支付并激活订阅，免费开通服务。
	// 所有合法渠道（epay/alipay/stripe/codepay，含经易支付网关的微信/QQ 支付）的回调
	// 均指向上述已验签的专用入口，通用分支不存在任何合法流量，一律拒绝。
	utils.SysError("payment", fmt.Sprintf("拒绝未知支付回调类型: type=%s ip=%s", payType, utils.GetRealClientIP(c)))
	c.String(http.StatusBadRequest, "unknown payment type")
}

func handleEpayNotify(c *gin.Context, db *gorm.DB) {
	handleFormGatewayNotify(c, db, "epay", func() (string, error) {
		cfg, err := services.GetEpayConfig()
		if err != nil {
			return "", err
		}
		return cfg.SecretKey, nil
	}, services.EpayVerifySign, "epay", func(params map[string]string) string {
		return params["trade_status"]
	})
}

func getPaymentBusinessKind(transaction *models.PaymentTransaction) string {
	if transaction == nil {
		return ""
	}
	if transaction.OrderID > 0 {
		return "order"
	}
	if transaction.PaymentData != nil && *transaction.PaymentData != "" {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(*transaction.PaymentData), &payload); err == nil {
			if _, ok := payload["recharge_id"]; ok {
				return "recharge"
			}
		}
	}
	if transaction.TransactionID != nil && strings.HasPrefix(*transaction.TransactionID, "RCH") {
		return "recharge"
	}
	return ""
}

func handleCodepayNotify(c *gin.Context, db *gorm.DB) {
	handleFormGatewayNotify(c, db, "codepay", func() (string, error) {
		cfg, err := services.GetCodepayConfig()
		if err != nil {
			return "", err
		}
		return cfg.SecretKey, nil
	}, services.CodepayVerifySign, "codepay", func(params map[string]string) string {
		tradeStatus := params["trade_status"]
		if tradeStatus == "" {
			tradeStatus = params["status"]
		}
		return tradeStatus
	})
}

// handleEpayRechargeCallback 处理易支付充值回调；原先还接收一个完全没用到的
// transaction 参数，已删除（unparam）
func handleEpayRechargeCallback(db *gorm.DB, txID string) error {
	// Use a transaction to atomically check status + update balance (prevents double-spend)
	var notifyUser *models.User
	var notifyRecord *models.RechargeRecord

	err := db.Transaction(func(tx *gorm.DB) error {
		var record models.RechargeRecord
		if err := tx.Where("payment_transaction_id = ? AND status = ?", txID, models.RechargeStatusPending).First(&record).Error; err != nil {
			return err // Already processed or not found
		}

		now := time.Now()
		if err := tx.Model(&record).Updates(map[string]interface{}{
			"status":  models.RechargeStatusPaid,
			"paid_at": &now,
		}).Error; err != nil {
			return err
		}

		// Add balance to user atomically
		if err := tx.Model(&models.User{}).Where("id = ?", record.UserID).
			Update("balance", gorm.Expr("balance + ?", record.Amount)).Error; err != nil {
			return fmt.Errorf("充值余额失败: %w", err)
		}

		// Fetch user for notification (after balance update)
		var user models.User
		if tx.First(&user, record.UserID).Error == nil {
			notifyUser = &user
			notifyRecord = &record
		}

		return nil
	})

	if err != nil {
		utils.SysError("payment", fmt.Sprintf("易支付充值回调处理失败: txID=%s, err=%v", txID, err))
		return err
	}

	// Send notifications outside the transaction
	if notifyUser != nil && notifyRecord != nil {
		amountStr := fmt.Sprintf("%.2f", notifyRecord.Amount)
		utils.CreateBalanceLogSimple(notifyRecord.UserID, "recharge", notifyRecord.Amount, notifyUser.Balance-notifyRecord.Amount, notifyUser.Balance, nil, fmt.Sprintf("充值到账: %s", notifyRecord.OrderNo))
		emailSubject, emailBody := services.RenderEmail("recharge_success", map[string]string{
			"username": notifyUser.Username, "order_no": notifyRecord.OrderNo, "amount": amountStr, "payment_method": "在线充值",
		})
		go services.QueueEmail(notifyUser.Email, emailSubject, emailBody, "recharge_success")
		go services.NotifyAdmin("recharge_success", map[string]string{
			"username": notifyUser.Username, "order_no": notifyRecord.OrderNo, "amount": amountStr, "payment_method": "在线充值",
		})
	}
	return nil
}

// handleGatewayOrderCallback 处理「网关订单回调」：把订单置 paid 并激活订阅。
//
// 与订单过期竞态的处理（review/01-backend.md P1-3）：调度器会把超时的 pending 订单
// 置为 expired，而网关回调可能晚到。这里选择「支付成功优先、允许 expired 订单补开通」：
// 用户已真实付款时不应丢服务；若订单上有余额抵扣且已按过期退回，则记录告警日志供人工对账
// （宁可多给用户一点，也不要出现「钱收了、服务没有」）。
func handleGatewayOrderCallback(db *gorm.DB, transaction *models.PaymentTransaction, paymentMethod string) error {
	payableStatuses := callbackPayableOrderStatuses()
	err := db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Where("id = ? AND status IN ?", transaction.OrderID, payableStatuses).First(&order).Error; err != nil {
			return err // Already processed or not found
		}
		if order.Status == models.OrderStatusExpired {
			utils.SysWarn("payment", fmt.Sprintf("%s回调命中的订单已过期(_expired)，按支付成功补开通: order=%s tx=%s",
				paymentMethod, order.OrderNo, safeTransactionID(transaction.TransactionID)))
			if services.OrderBalanceDeducted(order.ExtraData) <= 0 &&
				services.ParseOrderExtraData(order.ExtraData)["balance_refunded"] == true {
				utils.SysWarn("payment", fmt.Sprintf("订单余额抵扣已按过期退回，回调又补开通，需人工对账: order=%s tx=%s",
					order.OrderNo, safeTransactionID(transaction.TransactionID)))
			}
		}

		now := time.Now()
		txIDStr := ""
		if transaction.TransactionID != nil {
			txIDStr = *transaction.TransactionID
		}
		// 条件更新 + RowsAffected 校验：并发回调只有一方能把订单推进到 paid
		markRes := tx.Model(&models.Order{}).
			Where("id = ? AND status IN ?", order.ID, payableStatuses).
			Updates(map[string]interface{}{
				"status":                 models.OrderStatusPaid,
				"payment_method_name":    &paymentMethod,
				"payment_time":           &now,
				"payment_transaction_id": &txIDStr,
			})
		if markRes.Error != nil {
			return markRes.Error
		}
		if markRes.RowsAffected == 0 {
			return fmt.Errorf("订单状态已变化，无法标记已支付: order_id=%d", order.ID)
		}
		if err := services.ActivateSubscription(tx, &order, paymentMethod); err != nil {
			return fmt.Errorf("激活订阅失败: %w", err)
		}
		return nil
	})
	if err != nil {
		utils.SysError("payment", fmt.Sprintf("%s订单回调处理失败: %v", paymentMethod, err))
		return err
	}
	return nil
}

// callbackPayableOrderStatuses 支付回调可处理的订单状态。
//
// pending：正常待支付；expired：调度器已把超时订单置过期，但网关回调晚到——
// 用户已真实付款，选择「支付成功优先」允许补开通（见 handleGatewayOrderCallback）。
func callbackPayableOrderStatuses() []string {
	return []string{models.OrderStatusPending, models.OrderStatusExpired}
}

func handleAlipayNotify(c *gin.Context, db *gorm.DB) {
	// Log incoming request
	utils.LogCallback("========== 开始处理支付宝回调 ==========")
	utils.LogCallback("Method: %s", c.Request.Method)
	utils.LogCallback("URL: %s", utils.MaskSensitiveParams(c.Request.URL.String()))
	utils.LogCallback("Remote: %s", utils.GetRealClientIP(c))

	alipayCfg, err := services.GetAlipayConfig()
	if err != nil {
		utils.LogError("[Alipay] ❌ 获取配置失败: %v", err)
		c.String(200, "success")
		return
	}

	notification, err := services.AlipayVerifyCallback(alipayCfg, c.Request)
	if err != nil {
		utils.LogError("[Alipay] ❌ 回调验证失败: %v", err)
		utils.LogError("[Alipay] 验签上下文: app_id=%s production=%v sandbox_raw=%q notify=%s return=%s public_key=%s",
			alipayCfg.AppID, alipayCfg.IsProduction, alipayCfg.SandboxRaw, alipayCfg.NotifyURL, alipayCfg.ReturnURL, alipayCfg.PublicKeyHint)
		utils.SysError("payment", fmt.Sprintf("支付宝回调验证失败: %v", err))
		c.String(200, "success")
		return
	}

	utils.LogCallback("[Alipay] ✅ 回调验证成功")
	utils.LogCallback("  - out_trade_no: %s", notification.OutTradeNo)
	utils.LogCallback("  - trade_no: %s", notification.TradeNo)
	utils.LogCallback("  - trade_status: %s", notification.TradeStatus)
	utils.LogCallback("  - total_amount: %s", notification.TotalAmount)
	utils.LogCallback("  - app_id: %s", notification.AppID)
	if notification.AppID != "" && notification.AppID != alipayCfg.AppID {
		utils.LogError("[Alipay] ❌ app_id 不匹配: expected=%s actual=%s", alipayCfg.AppID, notification.AppID)
		c.String(200, "success")
		return
	}

	// Only process successful trades
	if notification.TradeStatus != "TRADE_SUCCESS" && notification.TradeStatus != "TRADE_FINISHED" {
		utils.LogCallback("[alipay] 交易状态非成功: %s", notification.TradeStatus)
		c.String(200, "success")
		return
	}

	outTradeNo := notification.OutTradeNo
	tradeNo := notification.TradeNo

	// 防重放攻击：检查 nonce
	if models.IsNonceProcessed(db, outTradeNo, "alipay") {
		utils.SysError("payment", fmt.Sprintf("支付宝回调重放攻击检测: %s", outTradeNo))
		c.String(200, "success")
		return
	}

	// Log raw callback
	rawStr := fmt.Sprintf(`{"out_trade_no":"%s","trade_no":"%s","trade_status":"%s","total_amount":"%s"}`,
		outTradeNo, tradeNo, notification.TradeStatus, notification.TotalAmount)

	// Find transaction by out_trade_no (which should be txID)
	// First try to find by transaction_id
	var transaction models.PaymentTransaction
	utils.LogCallback("[Alipay] 🔍 查找支付事务 - out_trade_no=%s", outTradeNo)
	err = db.Where("transaction_id = ?", outTradeNo).First(&transaction).Error

	// If not found, try to find by order_no (fallback for old orders)
	if err != nil {
		utils.LogCallback("[Alipay] ⚠️  通过 transaction_id 未找到，尝试通过 order_no 查找")
		var order models.Order
		if err := db.Where("order_no = ?", outTradeNo).First(&order).Error; err != nil {
			utils.LogError("[alipay] ❌ 找不到订单: out_trade_no=%s, error=%v", outTradeNo, err)
			callback := models.PaymentCallback{
				CallbackType: "alipay",
				CallbackData: rawStr,
				RawRequest:   &rawStr,
				Processed:    false,
			}
			errMsg := fmt.Sprintf("找不到订单: %v", err)
			callback.ErrorMessage = &errMsg
			if err := db.Create(&callback).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
			}
			c.String(200, "success")
			return
		}

		utils.LogCallback("[Alipay] ✓ 通过 order_no 找到订单: order_id=%d, order_no=%s", order.ID, order.OrderNo)
		// Find transaction by order_id
		if err := db.Where("order_id = ?", order.ID).First(&transaction).Error; err != nil {
			utils.LogError("[alipay] ❌ 找不到支付事务: order_id=%d, error=%v", order.ID, err)
			callback := models.PaymentCallback{
				CallbackType: "alipay",
				CallbackData: rawStr,
				RawRequest:   &rawStr,
				Processed:    false,
			}
			errMsg := fmt.Sprintf("找不到支付事务: %v", err)
			callback.ErrorMessage = &errMsg
			if err := db.Create(&callback).Error; err != nil {
				utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
			}
			c.String(200, "success")
			return
		}
	}

	utils.LogCallback("[Alipay] ✅ 找到支付事务: transaction_id=%d, order_id=%d, status=%s, amount=%.2f",
		transaction.ID, transaction.OrderID, transaction.Status, transaction.Amount)

	callback := models.PaymentCallback{
		PaymentTransactionID: transaction.ID,
		CallbackType:         "alipay",
		CallbackData:         rawStr,
		RawRequest:           &rawStr,
		Processed:            true,
	}

	if transaction.Status == models.PayStatusPending {
		status, _, finalizeErr := finalizeAlipayPayment(db, &transaction, tradeNo, notification.TotalAmount, "notify")
		if finalizeErr != nil {
			if strings.Contains(finalizeErr.Error(), "金额不匹配") {
				s := finalizeErr.Error()
				callback.ProcessingResult = &s
				callback.Processed = false
				callback.ErrorMessage = &s
				if err := db.Create(&callback).Error; err != nil {
					utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
				}
				c.String(200, "success")
				return
			}
			errMsg := finalizeErr.Error()
			callback.Processed = false
			callback.ErrorMessage = &errMsg
			callback.ProcessingResult = &errMsg
			utils.LogError("[Alipay] ❌ 回调处理失败: out_trade_no=%s trade_no=%s error=%v", outTradeNo, tradeNo, finalizeErr)
		} else {
			transaction.Status = status
			result := "success"
			callback.ProcessingResult = &result
		}
	}

	if err := db.Create(&callback).Error; err != nil {
		utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
	}
	c.String(200, "success")
}

func handleAlipayOrderCallback(db *gorm.DB, transaction *models.PaymentTransaction) error {
	utils.LogCallback("[Alipay] 📦 开始处理订单回调 - transaction_id=%d, order_id=%d", transaction.ID, transaction.OrderID)

	// 检查是否为充值订单（order_id = 0）
	if transaction.OrderID == 0 {
		utils.LogCallback("[Alipay] 💰 这是充值订单，调用充值处理逻辑")
		if transaction.TransactionID != nil {
			return handleEpayRechargeCallback(db, *transaction.TransactionID)
		}
		utils.LogError("[Alipay] ❌ 充值订单缺少 transaction_id")
		return fmt.Errorf("充值订单缺少 transaction_id")
	}

	// 订单激活逻辑与网关回调完全一致，复用统一实现（避免第三份重复）
	return handleGatewayOrderCallback(db, transaction, "alipay")
}

func handleStripeWebhook(c *gin.Context, db *gorm.DB) {
	// Read raw body
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.String(400, "fail")
		return
	}

	// Get Stripe config for webhook secret
	stripeCfg, err := services.GetStripeConfig()
	if err != nil {
		c.String(400, "stripe not configured")
		return
	}

	// Verify webhook signature (required)
	if stripeCfg.WebhookSecret == "" {
		utils.LogCallback("[stripe] webhook secret 未配置，拒绝处理")
		c.String(400, "webhook secret not configured")
		return
	}
	sigHeader := c.GetHeader("Stripe-Signature")
	if !services.StripeVerifyWebhook(rawBody, sigHeader, stripeCfg.WebhookSecret) {
		utils.LogCallback("[stripe] webhook 签名验证失败")
		c.String(400, "signature verification failed")
		return
	}

	// Parse event JSON
	var event map[string]interface{}
	if err := json.Unmarshal(rawBody, &event); err != nil {
		c.String(400, "invalid json")
		return
	}

	eventType, _ := event["type"].(string)
	rawStr := string(rawBody)

	// Only handle checkout.session.completed
	if eventType != "checkout.session.completed" {
		c.String(200, "ok")
		return
	}

	// Extract session data
	data, _ := event["data"].(map[string]interface{})
	if data == nil {
		c.String(200, "ok")
		return
	}
	obj, _ := data["object"].(map[string]interface{})
	if obj == nil {
		c.String(200, "ok")
		return
	}

	// Get transaction_id from metadata
	metadata, _ := obj["metadata"].(map[string]interface{})
	txIDVal, _ := metadata["transaction_id"].(string)
	if txIDVal == "" {
		// Log unmatched callback
		callback := models.PaymentCallback{
			CallbackType: "stripe",
			CallbackData: rawStr,
			RawRequest:   &rawStr,
			Processed:    false,
		}
		if err := db.Create(&callback).Error; err != nil {
			utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
		}
		c.String(200, "ok")
		return
	}

	// 防重放攻击：检查 nonce
	if models.IsNonceProcessed(db, txIDVal, "stripe") {
		utils.SysError("payment", fmt.Sprintf("Stripe 回调重放攻击检测: %s", txIDVal))
		c.String(200, "ok")
		return
	}

	// Find transaction
	var transaction models.PaymentTransaction
	if err := db.Where("transaction_id = ?", txIDVal).First(&transaction).Error; err != nil {
		callback := models.PaymentCallback{
			CallbackType: "stripe",
			CallbackData: rawStr,
			RawRequest:   &rawStr,
			Processed:    false,
		}
		if err := db.Create(&callback).Error; err != nil {
			utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
		}
		c.String(200, "ok")
		return
	}

	// Log callback
	callback := models.PaymentCallback{
		PaymentTransactionID: transaction.ID,
		CallbackType:         "stripe",
		CallbackData:         rawStr,
		RawRequest:           &rawStr,
		Processed:            true,
	}

	if transaction.Status == models.PayStatusPending {
		err := db.Transaction(func(tx *gorm.DB) error {
			var txn models.PaymentTransaction
			if err := tx.Where("id = ? AND status = ?", transaction.ID, models.PayStatusPending).First(&txn).Error; err != nil {
				return err
			}

			if amountTotal, ok := obj["amount_total"].(float64); ok {
				// 与创建支付时同一套汇率与换算规则，否则会出现「按 7.2 下单、按别的汇率校验」。
				rate := utils.ExchangeRate("pay_stripe_exchange_rate", defaultUSDExchangeRate)
				amountUSD := txn.Amount / rate
				expectedCents := utils.YuanToCentsAtLeast(amountUSD, stripeMinAmountCents)
				actualCents := int64(amountTotal)

				if math.Abs(float64(actualCents-expectedCents)) > 1 {
					utils.SysError("payment", fmt.Sprintf("Stripe 金额不匹配: 订单 %s, 期望 %d 分, 实际 %d 分", txIDVal, expectedCents, actualCents))
					return fmt.Errorf("金额不匹配: 期望 %d, 实际 %d (分)", expectedCents, actualCents)
				}
			} else {
				utils.SysError("payment", fmt.Sprintf("Stripe 回调缺少金额字段: %s", txIDVal))
				return fmt.Errorf("回调数据缺少金额字段")
			}

			paymentIntent, _ := obj["payment_intent"].(string)
			sessionID, _ := obj["id"].(string)
			extTxID := paymentIntent
			if extTxID == "" {
				extTxID = sessionID
			}
			if err := models.RecordNonce(tx, txIDVal, "stripe", extTxID); err != nil {
				return fmt.Errorf("记录 nonce 失败: %w", err)
			}

			callbackJSON := rawStr
			updates := map[string]interface{}{
				"status":        models.PayStatusPaid,
				"callback_data": &callbackJSON,
			}
			if extTxID != "" {
				updates["external_transaction_id"] = &extTxID
			}
			if err := tx.Model(&txn).Updates(updates).Error; err != nil {
				return err
			}

			switch getPaymentBusinessKind(&txn) {
			case "recharge":
				if err := handleStripeRechargeCallback(tx, txIDVal); err != nil {
					return err
				}
			case "order":
				if err := handleStripeOrderCallback(tx, &txn); err != nil {
					return err
				}
			default:
				return fmt.Errorf("无法识别支付业务类型")
			}

			return nil
		})
		if err != nil {
			errMsg := err.Error()
			callback.Processed = false
			callback.ErrorMessage = &errMsg
			callback.ProcessingResult = &errMsg
			utils.LogError("[Stripe] ❌ 回调处理失败: txID=%s error=%v", txIDVal, err)
		} else {
			result := "success"
			callback.ProcessingResult = &result
		}
	}

	if err := db.Create(&callback).Error; err != nil {
		utils.SysError("payment", fmt.Sprintf("保存支付回调日志失败: %v", err))
	}
	c.String(200, "ok")
}

func handleStripeOrderCallback(db *gorm.DB, transaction *models.PaymentTransaction) error {
	return handleGatewayOrderCallback(db, transaction, "stripe")
}

// handleStripeRechargeCallback 处理 Stripe 充值回调；原先的 transaction 参数完全没用到（unparam）
func handleStripeRechargeCallback(db *gorm.DB, txID string) error {
	return handleEpayRechargeCallback(db, txID)
}

// PaymentReturn handles synchronous return from payment gateway (e.g., Alipay return_url)
// Redirects to frontend payment result page
func PaymentReturn(c *gin.Context) {
	// Get order_no from query params (支付宝会传递 out_trade_no)
	// out_trade_no 现在是 txID (如 PAY1234567890ABC)，需要查找对应的订单号
	outTradeNo := c.Query("out_trade_no")
	if outTradeNo == "" {
		outTradeNo = c.Query("order_no")
	}

	utils.LogCallback("[PaymentReturn] 同步回调 - out_trade_no=%s, query=%v", outTradeNo, utils.MaskSensitiveParams(c.Request.URL.RawQuery))

	// 查找订单号
	orderNo := outTradeNo
	if outTradeNo != "" {
		db := database.GetDB()
		// 先尝试通过 transaction_id 查找
		var transaction models.PaymentTransaction
		if err := db.Where("transaction_id = ?", outTradeNo).First(&transaction).Error; err == nil {
			if transaction.Status == models.PayStatusPending {
				if _, err := tryCompensateAlipayPayment(db, &transaction, "sync_return"); err != nil {
					utils.LogError("[Alipay] 同步返回补偿失败: out_trade_no=%s error=%v", outTradeNo, err)
				}
			}
			// 找到支付事务，获取订单号
			if transaction.OrderID > 0 {
				var order models.Order
				if err := db.First(&order, transaction.OrderID).Error; err == nil {
					orderNo = order.OrderNo
					utils.LogCallback("[PaymentReturn] 通过 txID 找到订单: %s -> %s", outTradeNo, orderNo)
				}
			} else {
				// 充值订单，查找充值记录
				var record models.RechargeRecord
				if err := db.Where("payment_transaction_id = ?", outTradeNo).First(&record).Error; err == nil {
					orderNo = record.OrderNo
					utils.LogCallback("[PaymentReturn] 通过 txID 找到充值订单: %s -> %s", outTradeNo, orderNo)
				}
			}
		}
	}

	// Get site URL for redirect
	siteURL := services.GetSiteURL()
	if siteURL == "" {
		utils.LogError("[PaymentReturn] 站点域名未配置，无法跳转前端页面")
		c.String(500, "site_url not configured")
		return
	}

	// Redirect to frontend payment return page
	redirectURL := siteURL + "/payment/return"
	if orderNo != "" {
		redirectURL += "?order_no=" + url.QueryEscape(orderNo)
	}

	utils.LogCallback("[PaymentReturn] 重定向到: %s", redirectURL)
	c.Redirect(302, redirectURL)
}
