package middleware

import "testing"

// CSRF token 在有效期内必须稳定：批量测速/批量操作会对同一接口并发发多个 POST，
// 若每次校验成功都轮换 token，第 3 个请求开始就会 403（历史线上问题）。
func TestCSRFTokenStableAcrossMultipleUses(t *testing.T) {
	uid := uint(987654)
	token := generateCSRFToken(uid)
	if token == "" {
		t.Fatal("token 不应为空")
	}
	if got := generateCSRFToken(uid); got != token {
		t.Fatal("有效期内重复获取应返回同一 token")
	}
	for i := 0; i < 10; i++ {
		if !validateCSRFToken(uid, token) {
			t.Fatalf("第 %d 次校验失败：token 不应在使用后失效", i+1)
		}
	}
	if !validateCSRFToken(uid, token) {
		t.Fatal("多次使用后 token 仍应有效")
	}
}

func TestCSRFRejectsWrongAndEmptyToken(t *testing.T) {
	uid := uint(987655)
	token := generateCSRFToken(uid)
	if validateCSRFToken(uid, "") {
		t.Fatal("空 token 应拒绝")
	}
	if validateCSRFToken(uid, "not-a-real-token") {
		t.Fatal("错误 token 应拒绝")
	}
	if validateCSRFToken(uid+1, token) {
		t.Fatal("其他用户的 token 应拒绝")
	}
}
