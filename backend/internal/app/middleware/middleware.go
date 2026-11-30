// Package middleware 请求ID与访问日志中间件。
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

const RequestIDKey = "X-Request-ID"

// randHex8 生成8位十六进制随机串（crypto/rand，免第三方依赖）
func randHex8() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// RequestID 为每个请求生成唯一ID（优先复用客户端带来的值），存入上下文并回显响应头。
// 后续所有请求级日志携带该值，可与客户端报障时提供的 X-Request-ID 互相定位。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDKey)
		if id == "" {
			id = randHex8()
		}
		c.Set("request_id", id)
		c.Header(RequestIDKey, id)
		c.Next()
	}
}

// slowRequestWarn 单请求耗时超过该阈值时，即使成功也升级为 warn，便于定位性能问题
const slowRequestWarn = 3 * time.Second

// AccessLog 访问日志，按结果分级输出（一条请求一行，字段固定便于过滤聚合）：
//   - 5xx                → error  服务端错误，必须排查
//   - 4xx                → warn   客户端问题或攻击探测，需关注
//   - 成功但超过 3 秒     → warn   慢请求（大图/多页PDF属正常，偶发则排查）
//   - /v1/inksight/version|health 探活 → debug  高频心跳，默认级别下不输出，避免刷屏
//   - 其余成功            → info
func AccessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		cost := time.Since(start)
		attrs := []any{
			"request_id", c.GetString("request_id"),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"ip", c.ClientIP(),
			"cost_ms", cost.Milliseconds(),
		}

		switch {
		case status >= 500:
			log.Error("请求处理失败", attrs...)
		case status >= 400:
			log.Warn("请求被拒绝", attrs...)
		case cost > slowRequestWarn:
			log.Warn("慢请求", attrs...)
		case c.Request.URL.Path == "/v1/inksight/version", c.Request.URL.Path == "/v1/inksight/health":
			log.Debug("探活", attrs...)
		default:
			log.Info("请求完成", attrs...)
		}
	}
}
