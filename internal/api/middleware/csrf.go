package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"sync"
	"time"

	"cboard/v2/internal/utils"

	"github.com/gin-gonic/gin"
)

type csrfToken struct {
	token     string
	createdAt time.Time
}

type csrfStore struct {
	mu     sync.RWMutex
	tokens map[uint]*csrfToken // userID -> 当前 token
}

var store = &csrfStore{
	tokens: make(map[uint]*csrfToken),
}

const csrfTokenExpiry = 1 * time.Hour

// 定期清理过期 token
func init() {
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			store.mu.Lock()
			now := time.Now()
			for userID, token := range store.tokens {
				if now.Sub(token.createdAt) > csrfTokenExpiry {
					delete(store.tokens, userID)
				}
			}
			store.mu.Unlock()
		}
	}()
}

// CSRFProtection CSRF 保护中间件（用于敏感操作）。
//
// 注意：token 在有效期内**保持稳定**，校验成功后不做「每请求轮换」。
// 历史上这里每成功一次就轮换 token，且只保留上一枚 token 的 5 分钟宽限，
// 导致「批量测速 / 批量操作」这类一个页面对同一接口并发发 N 个 POST 的场景：
// 第 3 个请求开始就带着已作废的 token，用户侧表现为「CSRF token 无效或已过期」。
// CSRF token 本身不是一次性凭证，保持稳定同样安全，且不会打崩并发客户端。
func CSRFProtection() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 仅对 POST/PUT/DELETE/PATCH 请求进行 CSRF 检查
		if c.Request.Method == "GET" || c.Request.Method == "HEAD" || c.Request.Method == "OPTIONS" {
			c.Next()
			return
		}

		userID, exists := c.Get("user_id")
		if !exists {
			utils.Unauthorized(c, "请先登录")
			c.Abort()
			return
		}

		uid := userID.(uint)
		csrfToken := c.GetHeader("X-CSRF-Token")
		if csrfToken == "" {
			csrfToken = c.PostForm("csrf_token")
		}

		if !validateCSRFToken(uid, csrfToken) {
			utils.Forbidden(c, "CSRF token 无效或已过期")
			c.Abort()
			return
		}

		c.Next()
	}
}

// GetCSRFToken 获取或生成 CSRF token
func GetCSRFToken(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "请先登录")
		return
	}

	uid := userID.(uint)
	token := generateCSRFToken(uid)

	utils.Success(c, gin.H{"csrf_token": token})
}

func generateCSRFToken(userID uint) string {
	store.mu.Lock()
	defer store.mu.Unlock()

	// 检查是否已有有效 token
	if existing, ok := store.tokens[userID]; ok {
		if time.Since(existing.createdAt) < csrfTokenExpiry {
			return existing.token
		}
	}

	// 安全上限：防止极端情况下 map 无限增长
	if len(store.tokens) > 50000 {
		now := time.Now()
		for uid, t := range store.tokens {
			if now.Sub(t.createdAt) > csrfTokenExpiry {
				delete(store.tokens, uid)
			}
		}
	}

	return generateNewTokenLocked(userID)
}

// generateNewTokenLocked 生成新 token 并存储（调用方需持有锁）
func generateNewTokenLocked(userID uint) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	token := base64.URLEncoding.EncodeToString(b)

	store.tokens[userID] = &csrfToken{
		token:     token,
		createdAt: time.Now(),
	}

	return token
}

func validateCSRFToken(userID uint, token string) bool {
	if token == "" {
		return false
	}

	store.mu.RLock()
	defer store.mu.RUnlock()

	stored, ok := store.tokens[userID]
	if !ok {
		return false
	}
	if time.Since(stored.createdAt) > csrfTokenExpiry {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(stored.token)) == 1
}
