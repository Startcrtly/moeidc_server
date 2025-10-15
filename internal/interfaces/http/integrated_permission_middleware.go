package http

import (
	"context"
	"fmt"
	"strings"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// IntegratedPermissionMiddleware 集成权限中间件
// 与现有的Session+JWT认证系统集成
type IntegratedPermissionMiddleware struct {
	authService     application.AuthorizationService
	authMiddleware  *AuthMiddleware
	logger          logging.Logger
	formatter       *ResponseFormatter
	config          *IntegratedPermissionConfig
}

// IntegratedPermissionConfig 集成权限配置
type IntegratedPermissionConfig struct {
	// 是否启用权限验证
	Enabled bool

	// 跳过权限验证的路径
	SkipPaths []string

	// 是否在用户信息中缓存权限
	CachePermissionsInSession bool

	// 权限缓存TTL（秒）
	PermissionCacheTTL int

	// 是否记录权限验证日志
	LogPermissionChecks bool

	// 是否允许降级到角色验证
	FallbackToRoleCheck bool
}

// DefaultIntegratedPermissionConfig 默认集成权限配置
func DefaultIntegratedPermissionConfig() *IntegratedPermissionConfig {
	return &IntegratedPermissionConfig{
		Enabled:                   true,
		SkipPaths:                []string{
			"/health",
			"/ready",
			"/api/v1/auth/login",
			"/api/v1/auth/register",
			"/api/v1/ping",
		},
		CachePermissionsInSession: true,
		PermissionCacheTTL:        300, // 5分钟
		LogPermissionChecks:       true,
		FallbackToRoleCheck:       true,
	}
}

// NewIntegratedPermissionMiddleware 创建集成权限中间件
func NewIntegratedPermissionMiddleware(
	authService application.AuthorizationService,
	authMiddleware *AuthMiddleware,
	logger logging.Logger,
	config *IntegratedPermissionConfig,
) *IntegratedPermissionMiddleware {
	if config == nil {
		config = DefaultIntegratedPermissionConfig()
	}

	return &IntegratedPermissionMiddleware{
		authService:    authService,
		authMiddleware: authMiddleware,
		logger:         logger,
		formatter:      NewResponseFormatter(),
		config:         config,
	}
}

// RequirePermission 需要指定权限的中间件
func (m *IntegratedPermissionMiddleware) RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 检查是否跳过权限验证
		if m.shouldSkipPermissionCheck(c.Request.URL.Path) {
			c.Next()
			return
		}

		// 获取用户信息（依赖现有的认证中间件）
		userInfo := m.getUserInfo(c)
		if userInfo == nil {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		// 验证权限
		hasPermission, err := m.checkUserPermission(c.Request.Context(), userInfo.ID, permission)
		if err != nil {
			m.logger.Error("Permission check error",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userInfo.ID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
			c.Abort()
			return
		}

		if !hasPermission {
			// 如果启用了角色降级检查，尝试通过角色验证
			if m.config.FallbackToRoleCheck {
				if rolePermission := m.extractRoleFromPermission(permission); rolePermission != "" {
					if userInfo.HasRole(rolePermission) {
						m.logger.Debug("Permission granted via role fallback",
							logging.NewField("user_id", userInfo.ID),
							logging.NewField("permission", permission),
							logging.NewField("role", rolePermission),
							logging.NewField("path", c.Request.URL.Path))
						c.Next()
						return
					}
				}
			}

			m.logger.Warn("Permission denied",
				logging.NewField("user_id", userInfo.ID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要权限: %s", permission))
			c.Abort()
			return
		}

		m.logger.Debug("Permission granted",
			logging.NewField("user_id", userInfo.ID),
			logging.NewField("permission", permission),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireAnyPermission 需要任意一个权限的中间件
func (m *IntegratedPermissionMiddleware) RequireAnyPermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(permissions) == 0 {
			c.Next()
			return
		}

		// 检查是否跳过权限验证
		if m.shouldSkipPermissionCheck(c.Request.URL.Path) {
			c.Next()
			return
		}

		userInfo := m.getUserInfo(c)
		if userInfo == nil {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		// 检查是否拥有任意一个权限
		for _, permission := range permissions {
			hasPermission, err := m.checkUserPermission(c.Request.Context(), userInfo.ID, permission)
			if err != nil {
				m.logger.Error("Permission check error",
					logging.NewField("error", err.Error()),
					logging.NewField("user_id", userInfo.ID),
					logging.NewField("permission", permission))
				continue
			}

			if hasPermission {
				m.logger.Debug("Permission granted (any)",
					logging.NewField("user_id", userInfo.ID),
					logging.NewField("granted_permission", permission),
					logging.NewField("path", c.Request.URL.Path))
				c.Next()
				return
			}
		}

		// 如果启用了角色降级检查
		if m.config.FallbackToRoleCheck {
			for _, permission := range permissions {
				if rolePermission := m.extractRoleFromPermission(permission); rolePermission != "" {
					if userInfo.HasRole(rolePermission) {
						m.logger.Debug("Permission granted via role fallback (any)",
							logging.NewField("user_id", userInfo.ID),
							logging.NewField("permission", permission),
							logging.NewField("role", rolePermission),
							logging.NewField("path", c.Request.URL.Path))
						c.Next()
						return
					}
				}
			}
		}

		m.logger.Warn("Permission denied (any)",
			logging.NewField("user_id", userInfo.ID),
			logging.NewField("permissions", strings.Join(permissions, ",")),
			logging.NewField("path", c.Request.URL.Path),
			logging.NewField("client_ip", c.ClientIP()))
		m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要以下任意权限: %s", strings.Join(permissions, ", ")))
		c.Abort()
	}
}

// RequireAllPermissions 需要所有权限的中间件
func (m *IntegratedPermissionMiddleware) RequireAllPermissions(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(permissions) == 0 {
			c.Next()
			return
		}

		// 检查是否跳过权限验证
		if m.shouldSkipPermissionCheck(c.Request.URL.Path) {
			c.Next()
			return
		}

		userInfo := m.getUserInfo(c)
		if userInfo == nil {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permissions", strings.Join(permissions, ",")),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		// 检查是否拥有所有权限
		for _, permission := range permissions {
			hasPermission, err := m.checkUserPermission(c.Request.Context(), userInfo.ID, permission)
			if err != nil {
				m.logger.Error("Permission check error",
					logging.NewField("error", err.Error()),
					logging.NewField("user_id", userInfo.ID),
					logging.NewField("permission", permission),
					logging.NewField("path", c.Request.URL.Path))
				m.formatter.InternalError(c, fmt.Errorf("权限验证失败"))
				c.Abort()
				return
			}

			if !hasPermission {
				// 尝试角色降级检查
				if m.config.FallbackToRoleCheck {
					if rolePermission := m.extractRoleFromPermission(permission); rolePermission != "" {
						if !userInfo.HasRole(rolePermission) {
							m.logger.Warn("Permission denied (all)",
								logging.NewField("user_id", userInfo.ID),
								logging.NewField("missing_permission", permission),
								logging.NewField("path", c.Request.URL.Path))
							m.formatter.Forbidden(c, fmt.Sprintf("权限不足，缺少权限: %s", permission))
							c.Abort()
							return
						}
						continue
					}
				}

				m.logger.Warn("Permission denied (all)",
					logging.NewField("user_id", userInfo.ID),
					logging.NewField("missing_permission", permission),
					logging.NewField("path", c.Request.URL.Path))
				m.formatter.Forbidden(c, fmt.Sprintf("权限不足，缺少权限: %s", permission))
				c.Abort()
				return
			}
		}

		m.logger.Debug("Permission granted (all)",
			logging.NewField("user_id", userInfo.ID),
			logging.NewField("permissions", strings.Join(permissions, ",")),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireAPIAccess 需要API访问权限的中间件
func (m *IntegratedPermissionMiddleware) RequireAPIAccess(resource, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 检查是否跳过权限验证
		if m.shouldSkipPermissionCheck(c.Request.URL.Path) {
			c.Next()
			return
		}

		userInfo := m.getUserInfo(c)
		if userInfo == nil {
			m.logger.Warn("API access check failed: user not authenticated",
				logging.NewField("resource", resource),
				logging.NewField("action", action),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Unauthorized(c, "用户未认证")
			c.Abort()
			return
		}

		err := m.authService.ValidateAPIAccess(c.Request.Context(), userInfo.ID, resource, action)
		if err != nil {
			m.logger.Warn("API access denied",
				logging.NewField("error", err.Error()),
				logging.NewField("user_id", userInfo.ID),
				logging.NewField("resource", resource),
				logging.NewField("action", action),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，无法访问资源 %s 的 %s 操作", resource, action))
			c.Abort()
			return
		}

		m.logger.Debug("API access granted",
			logging.NewField("user_id", userInfo.ID),
			logging.NewField("resource", resource),
			logging.NewField("action", action),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// EnhanceUserContext 增强用户上下文中间件（添加权限信息）
func (m *IntegratedPermissionMiddleware) EnhanceUserContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		userInfo := m.getUserInfo(c)
		if userInfo != nil && m.config.CachePermissionsInSession {
			// 获取用户权限并添加到上下文
			permissions, err := m.authService.GetUserPermissions(c.Request.Context(), userInfo.ID)
			if err != nil {
				m.logger.Warn("Failed to get user permissions for context enhancement",
					logging.NewField("error", err.Error()),
					logging.NewField("user_id", userInfo.ID))
			} else {
				c.Set("user_permissions", permissions)
				m.logger.Debug("User context enhanced with permissions",
					logging.NewField("user_id", userInfo.ID),
					logging.NewField("permissions_count", len(permissions)))
			}
		}
		c.Next()
	}
}

// 私有方法

// getUserInfo 从上下文获取用户信息
func (m *IntegratedPermissionMiddleware) getUserInfo(c *gin.Context) *UserInfo {
	if userInfo, exists := c.Get("user_info"); exists {
		if info, ok := userInfo.(*UserInfo); ok {
			return info
		}
	}
	return nil
}

// checkUserPermission 检查用户权限
func (m *IntegratedPermissionMiddleware) checkUserPermission(ctx context.Context, userID, permission string) (bool, error) {
	return m.authService.HasPermission(ctx, userID, permission)
}

// shouldSkipPermissionCheck 检查是否应该跳过权限验证
func (m *IntegratedPermissionMiddleware) shouldSkipPermissionCheck(path string) bool {
	if !m.config.Enabled {
		return true
	}

	for _, skipPath := range m.config.SkipPaths {
		if strings.HasPrefix(path, skipPath) {
			return true
		}
	}

	return false
}

// extractRoleFromPermission 从权限中提取角色（用于降级检查）
func (m *IntegratedPermissionMiddleware) extractRoleFromPermission(permission string) string {
	// 简单的权限到角色映射逻辑
	// 例如：admin:users:create -> admin
	parts := strings.Split(permission, ":")
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

// GetUserPermissions 获取用户权限（辅助方法）
func (m *IntegratedPermissionMiddleware) GetUserPermissions(c *gin.Context) ([]string, error) {
	userInfo := m.getUserInfo(c)
	if userInfo == nil {
		return nil, fmt.Errorf("user not authenticated")
	}

	// 首先尝试从上下文获取缓存的权限
	if permissions, exists := c.Get("user_permissions"); exists {
		if perms, ok := permissions.([]string); ok {
			return perms, nil
		}
	}

	// 从权限服务获取
	return m.authService.GetUserPermissions(c.Request.Context(), userInfo.ID)
}

// HasPermission 检查用户是否有权限（辅助方法）
func (m *IntegratedPermissionMiddleware) HasPermission(c *gin.Context, permission string) (bool, error) {
	userInfo := m.getUserInfo(c)
	if userInfo == nil {
		return false, fmt.Errorf("user not authenticated")
	}

	return m.checkUserPermission(c.Request.Context(), userInfo.ID, permission)
}
