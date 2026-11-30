package handlers

import "testing"

// P2-2 回归：登出必须能清掉「轮换宽限」缓存，否则 60 秒内旧 refresh token 可重放。
func TestDeleteRotatedRefreshResult(t *testing.T) {
	hash := "test-delete-grace-hash"
	storeRotatedRefreshResult(hash, 42, "access-1", "refresh-1")
	if _, _, ok := lookupRotatedRefreshResult(hash); !ok {
		t.Fatal("grace entry should exist right after store")
	}
	deleteRotatedRefreshResult(hash)
	if _, _, ok := lookupRotatedRefreshResult(hash); ok {
		t.Fatal("grace entry should be gone after delete")
	}
}

func TestDeleteRotatedRefreshResultsForUser(t *testing.T) {
	hashes := []string{"test-grace-user7-a", "test-grace-user7-b", "test-grace-user8-a"}
	storeRotatedRefreshResult(hashes[0], 7, "a1", "r1")
	storeRotatedRefreshResult(hashes[1], 7, "a2", "r2")
	storeRotatedRefreshResult(hashes[2], 8, "a3", "r3")
	t.Cleanup(func() {
		for _, h := range hashes {
			deleteRotatedRefreshResult(h)
		}
	})

	deleteRotatedRefreshResultsForUser(7)

	if _, _, ok := lookupRotatedRefreshResult(hashes[0]); ok {
		t.Fatal("user 7 grace entry a should be removed on logout")
	}
	if _, _, ok := lookupRotatedRefreshResult(hashes[1]); ok {
		t.Fatal("user 7 grace entry b should be removed on logout")
	}
	if _, _, ok := lookupRotatedRefreshResult(hashes[2]); !ok {
		t.Fatal("user 8 grace entry must not be affected")
	}
}
