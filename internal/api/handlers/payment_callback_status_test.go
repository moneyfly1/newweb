package handlers

import (
	"testing"

	"cboard/v2/internal/models"
)

// P1-3 回归：支付回调必须允许对「已过期但用户已付款」的订单补开通，
// 同时不得把已支付/已退款/已取消的订单当作可再次激活。
func TestCallbackPayableOrderStatuses(t *testing.T) {
	statuses := callbackPayableOrderStatuses()
	contains := func(want string) bool {
		for _, s := range statuses {
			if s == want {
				return true
			}
		}
		return false
	}
	if !contains(models.OrderStatusPending) {
		t.Fatal("pending order must be payable by callback")
	}
	if !contains(models.OrderStatusExpired) {
		t.Fatal("expired order must remain payable by callback (late payment)")
	}
	for _, forbidden := range []string{models.OrderStatusPaid, models.OrderStatusRefunded, models.OrderStatusCancelled} {
		if contains(forbidden) {
			t.Fatalf("%s order must not be re-activated by callback", forbidden)
		}
	}
}
