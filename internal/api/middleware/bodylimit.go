package middleware

import (
	"net/http"
	"strings"

	"cboard/v2/internal/utils"

	"github.com/gin-gonic/gin"
)

// DefaultJSONBodyLimit 非 multipart 请求体的默认上限（8 MiB）。
//
// 背景（task-22）：写接口（JSON body）此前没有任何 body 上限，`c.ShouldBindJSON`
// 会把请求体整体读入内存，超大请求可造成内存放大/DoS。这里提供一个可复用的
// 限制中间件；**不改变 multipart 上传**（工单附件/备份上传/CSV 导入各有自己的
// 大小限制），因此接入不会破坏上传类功能。
const DefaultJSONBodyLimit int64 = 8 << 20

// JSONBodyLimit 限制「非 multipart」请求体大小。
//
//   - 仅对 `application/json` 与 `application/x-www-form-urlencoded` 生效；
//     GET/HEAD/OPTIONS 与 multipart/form-data（上传）直接跳过；
//   - Content-Length 已知且超限：直接 413，不读取 body；
//   - 未声明 Content-Length（chunked）：用 http.MaxBytesReader 在读时限制，
//     读取超过上限会返回错误（handler 的绑定错误按原有 400 返回），**不会静默截断**。
//
// 错误响应沿用 utils.Error 的统一格式（code=41300）。
func JSONBodyLimit(maxBytes int64) gin.HandlerFunc {
	if maxBytes <= 0 {
		maxBytes = DefaultJSONBodyLimit
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		lowerCT := strings.ToLower(c.GetHeader("Content-Type"))
		isJSON := strings.Contains(lowerCT, "application/json")
		isForm := strings.Contains(lowerCT, "application/x-www-form-urlencoded")
		if !isJSON && !isForm {
			// multipart/form-data 及其它类型交给各接口自己的限制（上传/备份等）
			c.Next()
			return
		}
		if c.Request.ContentLength > maxBytes {
			c.Abort()
			utils.Error(c, http.StatusRequestEntityTooLarge, 41300, "请求体过大")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
