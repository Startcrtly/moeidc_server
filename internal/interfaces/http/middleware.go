package http

import (
	"time"

	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RequestIDMiddleware 请求ID中间件
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}

		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)

		c.Next()
	}
}

// LoggingMiddleware 日志中间件
func LoggingMiddleware(logger logging.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		// 处理请求
		c.Next()

		// 计算延迟
		latency := time.Since(start)

		// 获取请求ID
		requestID, _ := c.Get("request_id")

		// 构建完整路径
		if raw != "" {
			path = path + "?" + raw
		}

		// 记录日志
		fields := []logging.Field{
			logging.NewField("method", c.Request.Method),
			logging.NewField("path", path),
			logging.NewField("status", c.Writer.Status()),
			logging.NewField("latency", latency.String()),
			logging.NewField("client_ip", c.ClientIP()),
			logging.NewField("user_agent", c.Request.UserAgent()),
		}

		if requestID != nil {
			fields = append(fields, logging.NewField("request_id", requestID))
		}

		if len(c.Errors) > 0 {
			fields = append(fields, logging.NewField("errors", c.Errors.String()))
		}

		// 根据状态码选择日志级别
		if c.Writer.Status() >= 500 {
			logger.Error("HTTP request completed", fields...)
		} else if c.Writer.Status() >= 400 {
			logger.Warn("HTTP request completed", fields...)
		} else {
			logger.Info("HTTP request completed", fields...)
		}
	}
}

// DefaultCORSMiddleware 默认CORS中间件（简化版）
func DefaultCORSMiddleware() gin.HandlerFunc {
	corsMiddleware := NewCORSMiddleware(DefaultCORSConfig())
	return corsMiddleware.Handler()
}
