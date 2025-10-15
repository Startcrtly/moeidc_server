package http

import (
	"fmt"
	"strings"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// PermissionMiddleware RBAC权限验证中间件
type PermissionMiddleware struct {
	authService application.AuthorizationService
	logger      logging.Logger
	formatter   *ResponseFormatter
}

// NewPermissionMiddleware 创建权限验证中间件
func NewPermissionMiddleware(
	authService application.AuthorizationService,
	logger logging.Logger,
) *PermissionMiddleware {
	return &PermissionMiddleware{
		authService: authService,
		logger:      logger,
		formatter:   NewResponseFormatter(),
	}
}

// RequirePermission 需要指定权限的中间件
func (m *PermissionMiddleware) RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := m.getUserID(c)
		if userID == "" {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		hasPermission, err := m.authService.HasPermission(c.Request.Context(), userID, permission)
		if err != nil {
			m.logger.Error("Permission check error",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
			c.Abort()
			return
		}

		if !hasPermission {
			m.logger.Warn("Permission denied",
				logging.NewField("user_id", userID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要权限: %s", permission))
			c.Abort()
			return
		}

		m.logger.Debug("Permission granted",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireAnyPermission 需要任意一个权限的中间件
func (m *PermissionMiddleware) RequireAnyPermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(permissions) == 0 {
			m.logger.Warn("No permissions specified for RequireAnyPermission")
			c.Next()
			return
		}

		userID := m.getUserID(c)
		if userID == "" {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		hasPermission, err := m.authService.HasAnyPermission(c.Request.Context(), userID, permissions)
		if err != nil {
			m.logger.Error("Permission check error",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userID),
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
			c.Abort()
			return
		}

		if !hasPermission {
			m.logger.Warn("Permission denied",
				logging.NewField("user_id", userID),
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要以下任意权限: %s", strings.Join(permissions, ", ")))
			c.Abort()
			return
		}

		m.logger.Debug("Permission granted (any)",
			logging.NewField("user_id", userID),
			logging.NewField("permissions", strings.Join(permissions, ",")),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireAllPermissions 需要所有权限的中间件
func (m *PermissionMiddleware) RequireAllPermissions(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(permissions) == 0 {
			m.logger.Warn("No permissions specified for RequireAllPermissions")
			c.Next()
			return
		}

		userID := m.getUserID(c)
		if userID == "" {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		hasPermissions, err := m.authService.HasAllPermissions(c.Request.Context(), userID, permissions)
		if err != nil {
			m.logger.Error("Permission check error",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userID),
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
			c.Abort()
			return
		}

		if !hasPermissions {
			m.logger.Warn("Permission denied",
				logging.NewField("user_id", userID),
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要以下所有权限: %s", strings.Join(permissions, ", ")))
			c.Abort()
			return
		}

		m.logger.Debug("Permission granted (all)",
			logging.NewField("user_id", userID),
			logging.NewField("permissions", strings.Join(permissions, ",")),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireAPIAccess 需要API访问权限的中间件
func (m *PermissionMiddleware) RequireAPIAccess(resource, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := m.getUserID(c)
		if userID == "" {
			m.logger.Warn("API access check failed: user not authenticated",
				logging.NewField("resource", resource),
				logging.NewField("action", action),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		err := m.authService.ValidateAPIAccess(c.Request.Context(), userID, resource, action)
		if err != nil {
			m.logger.Warn("API access denied",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userID),
				logging.NewField("resource", resource),
				logging.NewField("action", action),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，无法访问资源 %s 的 %s 操作", resource, action))
			c.Abort()
			return
		}

		m.logger.Debug("API access granted",
			logging.NewField("user_id", userID),
			logging.NewField("resource", resource),
			logging.NewField("action", action),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequirePermissionRequirements 需要满足权限要求的中间件
func (m *PermissionMiddleware) RequirePermissionRequirements(requirements []application.PermissionRequirement) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(requirements) == 0 {
			c.Next()
			return
		}

		userID := m.getUserID(c)
		if userID == "" {
			m.logger.Warn("Permission requirements check failed: user not authenticated",
				logging.NewField("requirements_count", len(requirements)),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		hasPermissions, err := m.authService.ValidatePermissionRequirements(c.Request.Context(), userID, requirements)
		if err != nil {
			m.logger.Error("Permission requirements check error",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userID),
				logging.NewField("requirements_count", len(requirements)),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
			c.Abort()
			return
		}

		if !hasPermissions {
			m.logger.Warn("Permission requirements not met",
				logging.NewField("user_id", userID),
				logging.NewField("requirements_count", len(requirements)),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, "权限不足，不满足访问要求")
			c.Abort()
			return
		}

		m.logger.Debug("Permission requirements met",
			logging.NewField("user_id", userID),
			logging.NewField("requirements_count", len(requirements)),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// getUserID 从上下文获取用户ID
func (m *PermissionMiddleware) getUserID(c *gin.Context) string {
	// 首先尝试从user_id字段获取
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok && id != "" {
			return id
		}
	}

	// 然后尝试从user_info获取
	if userInfo, exists := c.Get("user_info"); exists {
		if info, ok := userInfo.(*UserInfo); ok && info != nil {
			return info.ID
		}
	}

	return ""
}

// PermissionMiddlewareConfig 权限中间件配置
type PermissionMiddlewareConfig struct {
	// 是否启用权限验证
	Enabled bool

	// 跳过权限验证的路径
	SkipPaths []string

	// 默认权限要求
	DefaultPermissions []string

	// 是否记录权限验证日志
	LogPermissionChecks bool
}

// DefaultPermissionMiddlewareConfig 默认权限中间件配置
func DefaultPermissionMiddlewareConfig() *PermissionMiddlewareConfig {
	return &PermissionMiddlewareConfig{
		Enabled: true,
		SkipPaths: []string{
			"/health",
			"/ready",
			"/api/v1/auth/login",
			"/api/v1/auth/register",
			"/api/v1/ping",
		},
		DefaultPermissions:  []string{},
		LogPermissionChecks: true,
	}
}

// ShouldSkipPermissionCheck 检查是否应该跳过权限验证
func (config *PermissionMiddlewareConfig) ShouldSkipPermissionCheck(path string) bool {
	if !config.Enabled {
		return true
	}

	for _, skipPath := range config.SkipPaths {
		if strings.HasPrefix(path, skipPath) {
			return true
		}
	}

	return false
}

// ConditionalPermissionMiddleware 条件权限中间件
func (m *PermissionMiddleware) ConditionalPermissionMiddleware(config *PermissionMiddlewareConfig) gin.HandlerFunc {
	if config == nil {
		config = DefaultPermissionMiddlewareConfig()
	}

	return func(c *gin.Context) {
		// 检查是否跳过权限验证
		if config.ShouldSkipPermissionCheck(c.Request.URL.Path) {
			c.Next()
			return
		}

		// 如果有默认权限要求，则验证
		if len(config.DefaultPermissions) > 0 {
			userID := m.getUserID(c)
			if userID == "" {
				m.formatter.Unauthorized(c, "用户未认证")
				c.Abort()
				return
			}

			hasPermissions, err := m.authService.HasAnyPermission(c.Request.Context(), userID, config.DefaultPermissions)
			if err != nil {
				m.logger.Error("Default permission check error",
					logging.NewField("error", err.Error()),
					logging.NewField("user_id", userID),
					logging.NewField("path", c.Request.URL.Path))
				m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
				c.Abort()
				return
			}

			if !hasPermissions {
				m.logger.Warn("Default permission denied",
					logging.NewField("user_id", userID),
					logging.NewField("default_permissions", strings.Join(config.DefaultPermissions, ",")),
					logging.NewField("path", c.Request.URL.Path))
				m.formatter.Forbidden(c, "权限不足")
				c.Abort()
				return
			}
		}

		c.Next()
	}
}
