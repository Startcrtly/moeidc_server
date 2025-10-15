package interfaces

import (
	"fmt"
	"strings"
	"time"

	"moeserver/contexts/rbac/application"
	"moeserver/shared/domain"
	"moeserver/shared/infrastructure"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// PermissionMiddleware 权限验证中间件
type PermissionMiddleware struct {
	rbacService application.RBACApplicationService
	logger      infrastructure.Logger
	formatter   *ResponseFormatter
}

// NewPermissionMiddleware 创建权限验证中间件
func NewPermissionMiddleware(
	rbacService application.RBACApplicationService,
	logger infrastructure.Logger,
) *PermissionMiddleware {
	return &PermissionMiddleware{
		rbacService: rbacService,
		logger:      logger,
		formatter:   NewResponseFormatter(),
	}
}

// RequirePermission 要求特定权限的中间件
func (m *PermissionMiddleware) RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := m.getUserIDFromContext(c)
		if err != nil {
			m.logger.Warn("Permission check failed: no user ID",
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.Unauthorized(c, "用户身份验证失败")
			c.Abort()
			return
		}

		// 检查权限
		hasPermission, err := m.rbacService.HasPermission(c.Request.Context(), userID, permission)
		if err != nil {
			m.logger.Error("Permission check error",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permission", permission),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.InternalError(c, err)
			c.Abort()
			return
		}

		if !hasPermission {
			m.logger.Warn("Permission denied",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permission", permission),
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method))
			
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要权限: %s", permission))
			c.Abort()
			return
		}

		// 权限验证通过，继续处理请求
		c.Next()
	}
}

// RequireAnyPermission 要求任意一个权限的中间件
func (m *PermissionMiddleware) RequireAnyPermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := m.getUserIDFromContext(c)
		if err != nil {
			m.logger.Warn("Permission check failed: no user ID",
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.Unauthorized(c, "用户身份验证失败")
			c.Abort()
			return
		}

		// 检查是否拥有任意一个权限
		hasPermission, err := m.rbacService.HasAnyPermission(c.Request.Context(), userID, permissions)
		if err != nil {
			m.logger.Error("Permission check error",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permissions", strings.Join(permissions, ",")),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.InternalError(c, err)
			c.Abort()
			return
		}

		if !hasPermission {
			m.logger.Warn("Permission denied",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permissions", strings.Join(permissions, ",")),
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method))
			
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要以下权限之一: %s", strings.Join(permissions, ", ")))
			c.Abort()
			return
		}

		// 权限验证通过，继续处理请求
		c.Next()
	}
}

// RequireAllPermissions 要求所有权限的中间件
func (m *PermissionMiddleware) RequireAllPermissions(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := m.getUserIDFromContext(c)
		if err != nil {
			m.logger.Warn("Permission check failed: no user ID",
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.Unauthorized(c, "用户身份验证失败")
			c.Abort()
			return
		}

		// 检查是否拥有所有权限
		hasPermissions, err := m.rbacService.HasAllPermissions(c.Request.Context(), userID, permissions)
		if err != nil {
			m.logger.Error("Permission check error",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permissions", strings.Join(permissions, ",")),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.InternalError(c, err)
			c.Abort()
			return
		}

		if !hasPermissions {
			m.logger.Warn("Permission denied",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("permissions", strings.Join(permissions, ",")),
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method))
			
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要以下所有权限: %s", strings.Join(permissions, ", ")))
			c.Abort()
			return
		}

		// 权限验证通过，继续处理请求
		c.Next()
	}
}

// RequireResourcePermission 要求资源权限的中间件
func (m *PermissionMiddleware) RequireResourcePermission(resource, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := m.getUserIDFromContext(c)
		if err != nil {
			m.logger.Warn("Permission check failed: no user ID",
				infrastructure.NewField("path", c.Request.URL.Path),
				infrastructure.NewField("method", c.Request.Method),
				infrastructure.NewField("error", err.Error()))
			
			m.formatter.Unauthorized(c, "用户身份验证失败")
			c.Abort()
			return
		}

		// 验证API访问权限
		err = m.rbacService.ValidateAPIAccess(c.Request.Context(), userID, resource, action)
		if err != nil {
			if domain.IsForbiddenError(err) {
				m.logger.Warn("API access denied",
					infrastructure.NewField("user_id", userID),
					infrastructure.NewField("resource", resource),
					infrastructure.NewField("action", action),
					infrastructure.NewField("path", c.Request.URL.Path),
					infrastructure.NewField("method", c.Request.Method))
				
				m.formatter.Forbidden(c, fmt.Sprintf("权限不足，无法访问资源 %s 的 %s 操作", resource, action))
			} else {
				m.logger.Error("API access validation error",
					infrastructure.NewField("user_id", userID),
					infrastructure.NewField("resource", resource),
					infrastructure.NewField("action", action),
					infrastructure.NewField("error", err.Error()))
				
				m.formatter.InternalError(c, err)
			}
			c.Abort()
			return
		}

		// 权限验证通过，继续处理请求
		c.Next()
	}
}

// getUserIDFromContext 从上下文中获取用户ID
func (m *PermissionMiddleware) getUserIDFromContext(c *gin.Context) (string, error) {
	// 首先尝试从上下文中获取用户ID（通常由认证中间件设置）
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok && id != "" {
			return id, nil
		}
	}

	// 如果上下文中没有用户ID，尝试从请求头中获取
	if userID := c.GetHeader("X-User-ID"); userID != "" {
		return userID, nil
	}

	return "", fmt.Errorf("user ID not found in context or headers")
}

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
func LoggingMiddleware(logger infrastructure.Logger) gin.HandlerFunc {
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
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, X-Request-ID, X-User-ID")
		c.Header("Access-Control-Expose-Headers", "Content-Length, X-Request-ID")
		c.Header("Access-Control-Allow-Credentials", "true")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// RecoveryMiddleware 恢复中间件
func RecoveryMiddleware(logger infrastructure.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		requestID, _ := c.Get("request_id")

		logger.Error("Panic recovered",
			infrastructure.NewField("error", recovered),
			infrastructure.NewField("path", c.Request.URL.Path),
			infrastructure.NewField("method", c.Request.Method),
			infrastructure.NewField("ip", c.ClientIP()),
			infrastructure.NewField("request_id", requestID))

		formatter := NewResponseFormatter()
		formatter.InternalError(c, fmt.Errorf("internal server error: %v", recovered))
	})
}

// RateLimitMiddleware 限流中间件（简单实现）
func RateLimitMiddleware(logger infrastructure.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 这里可以实现更复杂的限流逻辑
		// 暂时只是记录请求
		logger.Debug("Rate limit check",
			infrastructure.NewField("ip", c.ClientIP()),
			infrastructure.NewField("path", c.Request.URL.Path),
			infrastructure.NewField("method", c.Request.Method))
		
		c.Next()
	}
}

// convertMapToFields 将map转换为Field切片
func convertMapToFields(m map[string]interface{}) []infrastructure.Field {
	fields := make([]infrastructure.Field, 0, len(m))
	for k, v := range m {
		fields = append(fields, infrastructure.NewField(k, v))
	}
	return fields
}