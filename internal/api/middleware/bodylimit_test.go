package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newBodyLimitTestRouter(limit int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(JSONBodyLimit(limit))
	r.POST("/json", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			// 模拟现有 handler：读/绑定失败 → 400（不会拿到被截断的 body）
			c.JSON(http.StatusBadRequest, gin.H{"code": 40000, "message": "参数错误: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"len": len(body)})
	})
	r.POST("/upload", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 40000, "message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"len": len(body)})
	})
	return r
}

func doBodyLimitRequest(r *gin.Engine, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestJSONBodyLimitSmallJSONPasses(t *testing.T) {
	r := newBodyLimitTestRouter(64)
	w := doBodyLimitRequest(r, "/json", "application/json", strings.NewReader(`{"a":1}`))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestJSONBodyLimitOversizeKnownContentLengthReturns413(t *testing.T) {
	r := newBodyLimitTestRouter(32)
	big := `{"data":"` + strings.Repeat("a", 100) + `"}`
	w := doBodyLimitRequest(r, "/json", "application/json", strings.NewReader(big))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	if resp.Code != 41300 || resp.Message != "请求体过大" {
		t.Fatalf("响应体异常: %+v", resp)
	}
}

// 未声明 Content-Length（chunked）时，读取超限必须返回错误而不是静默截断。
func TestJSONBodyLimitChunkedOversizeErrorsOnRead(t *testing.T) {
	r := newBodyLimitTestRouter(32)
	// 用 io.Pipe 构造 ContentLength=-1 的请求
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte(strings.Repeat("b", 100)))
		_ = pw.Close()
	}()
	req := httptest.NewRequest(http.MethodPost, "/json", pr)
	req.Header.Set("Content-Type", "application/json")
	req.ContentLength = -1
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "request body too large") {
		t.Fatalf("应收到读超限错误（不静默截断），body=%s", w.Body.String())
	}
}

// multipart 上传完全不受 JSONBodyLimit 限制（大 body 原样读入）。
func TestJSONBodyLimitSkipsMultipartUpload(t *testing.T) {
	r := newBodyLimitTestRouter(16)
	payload := strings.Repeat("c", 1024)
	w := doBodyLimitRequest(r, "/upload", "multipart/form-data; boundary=x", strings.NewReader(payload))
	if w.Code != http.StatusOK {
		t.Fatalf("multipart 不应被限制, status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Len int `json:"len"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Len != len(payload) {
		t.Fatalf("multipart body 被截断: len=%d want %d", resp.Len, len(payload))
	}
}

// form-urlencoded 同样受限。
func TestJSONBodyLimitAppliesToFormURLEncoded(t *testing.T) {
	r := newBodyLimitTestRouter(32)
	small := strings.NewReader("a=1")
	if w := doBodyLimitRequest(r, "/json", "application/x-www-form-urlencoded", small); w.Code != http.StatusOK {
		t.Fatalf("小表单应放行, status=%d", w.Code)
	}
	big := strings.NewReader("a=" + strings.Repeat("d", 100))
	if w := doBodyLimitRequest(r, "/json", "application/x-www-form-urlencoded", big); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限表单应 413, status=%d body=%s", w.Code, w.Body.String())
	}
}

// 非 JSON/form 的自定义 Content-Type（如 text/plain）不在此中间件范围。
func TestJSONBodyLimitSkipsOtherContentTypes(t *testing.T) {
	r := newBodyLimitTestRouter(16)
	w := doBodyLimitRequest(r, "/upload", "text/plain", strings.NewReader(strings.Repeat("e", 64)))
	if w.Code != http.StatusOK {
		t.Fatalf("其它类型不应被限制, status=%d", w.Code)
	}
}
