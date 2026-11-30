package handlers

import (
	"testing"
	"time"

	"cboard/v2/internal/models"
	"cboard/v2/internal/services"
)

func testSubscriptionContext(softwareName, subType string) *subscriptionContext {
	return &subscriptionContext{
		Sub: &models.Subscription{
			ID:          1,
			ExpireTime:  time.Now().Add(24 * time.Hour),
			DeviceLimit: 5,
		},
		CurrentDevices: 1,
		DeviceLimit:    5,
		ClientInfo: &services.ClientInfo{
			SoftwareName:     softwareName,
			SubscriptionType: subType,
		},
	}
}

// 回归 review/01-backend P3：V2RayN 会额外剔除 socks 节点，其订阅内容与
// Hiddify 等通用 universal 客户端不同，缓存 key 必须区分，否则会互相串味。
func TestBuildSubscriptionPayloadCacheKeyDistinguishesV2RayN(t *testing.T) {
	v2rayn := buildSubscriptionPayloadCacheKey(testSubscriptionContext("v2rayN", "v2ray"), "v2ray", nil)
	hiddify := buildSubscriptionPayloadCacheKey(testSubscriptionContext("Hiddify", "v2ray"), "v2ray", nil)
	if v2rayn == hiddify {
		t.Fatalf("V2RayN 与通用客户端的缓存 key 不应相同: %s", v2rayn)
	}

	// 同类客户端 key 必须稳定（否则缓存永不命中）
	anotherHiddify := buildSubscriptionPayloadCacheKey(testSubscriptionContext("Hiddify", "v2ray"), "v2ray", nil)
	if hiddify != anotherHiddify {
		t.Fatalf("同客户端类型的缓存 key 应稳定: %q != %q", hiddify, anotherHiddify)
	}

	// Shadowrocket 跳过 universal 协议过滤，与通用客户端也不能共用缓存
	shadow := buildSubscriptionPayloadCacheKey(testSubscriptionContext("Shadowrocket", "shadowrocket"), "shadowrocket", nil)
	if shadow == hiddify {
		t.Fatalf("Shadowrocket 与通用客户端缓存 key 不应相同")
	}
}

// 缓存 key 需要把 exclude 参数计入（同 token 不同 exclude 不能互相命中）。
func TestBuildSubscriptionPayloadCacheKeyIncludesExclude(t *testing.T) {
	ctx := testSubscriptionContext("Hiddify", "v2ray")
	none := buildSubscriptionPayloadCacheKey(ctx, "v2ray", nil)
	excluded := buildSubscriptionPayloadCacheKey(ctx, "v2ray", []string{"ss", "vmess"})
	if none == excluded {
		t.Fatalf("不同 exclude 参数的缓存 key 不应相同")
	}
}
