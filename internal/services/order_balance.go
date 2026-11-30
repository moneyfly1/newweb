package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"cboard/v2/internal/models"
	"cboard/v2/internal/utils"

	"gorm.io/gorm"
)

// 订单余额抵扣的公共实现。
//
// 背景（review/01-backend.md P1-2）：此前 CreatePayment 在事务外直接扣余额，
// 每调用一次就按订单原价再扣一次（重复点击/客户端重试会重复扣款），
// 扣款后创建支付交易失败也不回退，订单过期（scheduler）更是直接置 expired 不退。
//
// 现在统一收敛到本文件：
//   - ApplyOrderBalanceDeduction：必须在事务内调用，幂等（订单 extra_data 已记录
//     balance_deducted 时不再重复扣款），并把余额流水一起写进同一事务；
//   - RefundOrderBalanceDeduction：取消 / 过期 / 创建支付失败补偿三条路径共用，
//     通过把 extra_data 中的 balance_deducted 置 0 并写 balance_refunded 标记实现幂等。
const (
	// orderExtraBalanceDeducted 订单 extra_data 中记录「已用余额抵扣金额（元）」的键
	orderExtraBalanceDeducted = "balance_deducted"
	// orderExtraBalanceRefunded 订单 extra_data 中记录「余额抵扣已退回」的标记
	orderExtraBalanceRefunded = "balance_refunded"
)

// ErrInsufficientBalance 余额不足（调用方据此返回 400/业务错误，而不是 500）
var ErrInsufficientBalance = errors.New("insufficient balance")

// ParseOrderExtraData 解析订单 extra_data；空值/非法 JSON 返回空 map。
func ParseOrderExtraData(extra *string) map[string]interface{} {
	out := make(map[string]interface{})
	if extra == nil || *extra == "" {
		return out
	}
	if err := json.Unmarshal([]byte(*extra), &out); err != nil {
		return make(map[string]interface{})
	}
	return out
}

// OrderBalanceDeducted 读取订单已记录的余额抵扣金额（元）；未记录返回 0。
func OrderBalanceDeducted(extra *string) float64 {
	extraMap := ParseOrderExtraData(extra)
	v, ok := extraMap[orderExtraBalanceDeducted].(float64)
	if !ok || v <= 0 {
		return 0
	}
	return utils.Round2(v)
}

// orderBalanceDeductedFromMap 从已解析的 map 中读取抵扣金额（避免重复解析）。
func orderBalanceDeductedFromMap(extraMap map[string]interface{}) float64 {
	v, ok := extraMap[orderExtraBalanceDeducted].(float64)
	if !ok || v <= 0 {
		return 0
	}
	return utils.Round2(v)
}

// writeOrderExtraData 把 extra_data 写回订单（同一事务内）。
func writeOrderExtraData(tx *gorm.DB, orderID uint, extraMap map[string]interface{}) error {
	raw, err := json.Marshal(extraMap)
	if err != nil {
		return fmt.Errorf("序列化订单 extra_data 失败: %w", err)
	}
	return tx.Model(&models.Order{}).Where("id = ?", orderID).Update("extra_data", string(raw)).Error
}

// ApplyOrderBalanceDeduction 在事务内为订单执行余额抵扣，幂等。
//
// 返回值：订单当前累计已抵扣的余额金额（若订单此前已抵扣，则直接返回旧值，
// 不会再扣第二笔）。requested <= 0 表示本次不使用余额，仅在订单已有抵扣时返回旧值。
//
// 调用方必须已经在事务内确认订单仍为 pending（本函数也会再读一次 order 行）。
func ApplyOrderBalanceDeduction(tx *gorm.DB, order *models.Order, requested float64) (float64, error) {
	if order == nil || order.ID == 0 {
		return 0, fmt.Errorf("订单不存在")
	}
	var fresh models.Order
	if err := tx.Where("id = ?", order.ID).First(&fresh).Error; err != nil {
		return 0, err
	}
	extraMap := ParseOrderExtraData(fresh.ExtraData)

	// 幂等：同一订单只扣一次（重复点击「余额抵扣」不会重复扣款）
	if existing := orderBalanceDeductedFromMap(extraMap); existing > 0 {
		*order = fresh
		return existing, nil
	}
	if requested <= 0 {
		*order = fresh
		return 0, nil
	}
	requested = utils.Round2(requested)

	// 条件扣款：仅当余额充足才扣（防并发超扣）
	deductRes := tx.Model(&models.User{}).
		Where("id = ? AND balance >= ?", fresh.UserID, requested).
		UpdateColumn("balance", gorm.Expr("balance - ?", requested))
	if deductRes.Error != nil {
		return 0, fmt.Errorf("余额抵扣失败: %w", deductRes.Error)
	}
	if deductRes.RowsAffected == 0 {
		return 0, ErrInsufficientBalance
	}

	// 记录抵扣（与扣款同事务，供回调激活/取消/过期退款读取）
	extraMap[orderExtraBalanceDeducted] = requested
	if err := writeOrderExtraData(tx, fresh.ID, extraMap); err != nil {
		return 0, err
	}

	// 余额流水也写进同一事务：避免「扣款成功但流水缺失」/「事务回滚但流水已落库」
	var balUser models.User
	if err := tx.Select("balance").First(&balUser, fresh.UserID).Error; err != nil {
		return 0, err
	}
	balAfter := utils.Round2(balUser.Balance)
	desc := fmt.Sprintf("订单 %s 余额抵扣", fresh.OrderNo)
	orderID := int64(fresh.ID)
	if err := tx.Create(&models.BalanceLog{
		UserID:         fresh.UserID,
		ChangeType:     "order_balance_deduct",
		Amount:         -requested,
		BalanceBefore:  utils.Round2(balAfter + requested),
		BalanceAfter:   balAfter,
		RelatedOrderID: &orderID,
		Description:    &desc,
	}).Error; err != nil {
		return 0, fmt.Errorf("记录余额流水失败: %w", err)
	}

	*order = fresh
	return requested, nil
}

// RefundOrderBalanceDeduction 退还订单上已抵扣的余额（幂等）。
//
// 用于：用户/管理员取消订单、订单过期、创建支付交易失败时的补偿。
// 通过把 extra_data.balance_deducted 置 0 并写 balance_refunded=true 保证重复调用不重复退款。
// 返回本次实际退还的金额（未退则 0）。
func RefundOrderBalanceDeduction(db *gorm.DB, orderID uint) (float64, error) {
	var refunded float64
	err := db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Where("id = ?", orderID).First(&order).Error; err != nil {
			return err
		}
		extraMap := ParseOrderExtraData(order.ExtraData)
		deducted := orderBalanceDeductedFromMap(extraMap)
		if deducted <= 0 {
			return nil
		}

		// 先标记已退（同事务），再入账：并发/重复调用时第二个事务读到 0，不会重复退款
		extraMap[orderExtraBalanceDeducted] = float64(0)
		extraMap[orderExtraBalanceRefunded] = true
		extraMap["balance_refunded_at"] = time.Now().Format(time.RFC3339)
		if err := writeOrderExtraData(tx, order.ID, extraMap); err != nil {
			return err
		}

		if err := tx.Model(&models.User{}).Where("id = ?", order.UserID).
			UpdateColumn("balance", gorm.Expr("balance + ?", deducted)).Error; err != nil {
			return err
		}

		var balUser models.User
		if err := tx.Select("balance").First(&balUser, order.UserID).Error; err != nil {
			return err
		}
		balAfter := utils.Round2(balUser.Balance)
		desc := fmt.Sprintf("订单 %s 余额抵扣退回", order.OrderNo)
		oid := int64(order.ID)
		if err := tx.Create(&models.BalanceLog{
			UserID:         order.UserID,
			ChangeType:     "order_balance_refund",
			Amount:         deducted,
			BalanceBefore: utils.Round2(balAfter - deducted),
			BalanceAfter:  balAfter,
			RelatedOrderID: &oid,
			Description:   &desc,
		}).Error; err != nil {
			return fmt.Errorf("记录退款流水失败: %w", err)
		}

		refunded = deducted
		return nil
	})
	if err != nil {
		return 0, err
	}
	if refunded > 0 {
		utils.SysInfo("balance", fmt.Sprintf("退还订单余额抵扣 %.2f 元 -> order_id=%d", refunded, orderID))
	}
	return refunded, nil
}
