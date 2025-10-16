package interfaces

import (
	"moeserver/internal/infrastructure/logging"
	"time"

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

		// 构建日志字段
		fields := map[string]interface{}{
			"status":     c.Writer.Status(),
			"method":     c.Request.Method,
			"path":       path,
			"ip":         c.ClientIP(),
			"user_agent": c.Request.UserAgent(),
			"latency":    latency.String(),
			"request_id": requestID,
		}

		if raw != "" {
			fields["query"] = raw
		}

		// 记录日志
		if c.Writer.Status() >= 400 {
			if len(c.Errors) > 0 {
				fields["errors"] = c.Errors.String()
			}
			logger.Error("HTTP request completed with error", convertMapToFields(fields)...)
		} else {
			logger.Info("HTTP request completed", convertMapToFields(fields)...)
		}
	}
}

// CORSMiddleware CORS中间件
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, X-Request-ID")
		c.Header("Access-Control-Expose-Headers", "Content-Length, X-Request-ID, X-Total-Count, X-Page, X-Page-Size, X-Total-Pages")
		c.Header("Access-Control-Allow-Credentials", "true")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// RecoveryMiddleware 恢复中间件
func RecoveryMiddleware(logger logging.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		requestID, _ := c.Get("request_id")

		logger.Error("Panic recovered",
			logging.NewField("error", recovered),
			logging.NewField("path", c.Request.URL.Path),
			logging.NewField("method", c.Request.Method),
			logging.NewField("ip", c.ClientIP()),
			logging.NewField("request_id", requestID))

		formatter := NewResponseFormatter()
		formatter.InternalError(c, gin.Error{
			Err:  gin.Error{Err: recovered.(error)}.Err,
			Type: gin.ErrorTypePublic,
		}.Err)
	})
}

// convertMapToFields 将map转换为Field切片
func convertMapToFields(m map[string]interface{}) []logging.Field {
	fields := make([]logging.Field, 0, len(m))
	for k, v := range m {
		fields = append(fields, logging.NewField(k, v))
	}
	return fields
}
