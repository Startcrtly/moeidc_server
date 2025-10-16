package application

import (
	"context"
	"fmt"
	"net/http"

	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware 认证中间件
type AuthMiddleware struct {
	jwtService            JWTService
	authService           *AuthService
	rbacPermissionService RBACPermissionService
	logger                logging.Logger
}

// NewAuthMiddleware 创建认证中间件实例
func NewAuthMiddleware(
	jwtService JWTService,
	authService *AuthService,
	rbacPermissionService RBACPermissionService,
	logger logging.Logger,
) *AuthMiddleware {
	return &AuthMiddleware{
		jwtService:            jwtService,
		authService:           authService,
		rbacPermissionService: rbacPermissionService,
		logger:                logger,
	}
}

// RequireAuth 需要认证的中间件
// 验证JWT token并设置用户上下文信息
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 提取JWT token
		token, err := ExtractTokenFromRequest(c)
		if err != nil {
			m.logger.Warn("Authentication failed: token extraction error",
				logging.NewField("error", err.Error()),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method),
				logging.NewField("ip", c.ClientIP()))

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "认证失败：未找到有效的认证令牌",
			})
			c.Abort()
			return
		}

		// 验证JWT token
		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			m.logger.Warn("Authentication failed: token validation error",
				logging.NewField("error", err.Error()),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method),
				logging.NewField("ip", c.ClientIP()))

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "认证失败：令牌无效或已过期",
			})
			c.Abort()
			return
		}

		// 检查用户是否激活
		if !claims.IsActive {
			m.logger.Warn("Authentication failed: user inactive",
				logging.NewField("user_id", claims.UserID),
				logging.NewField("username", claims.Username),
				logging.NewField("path", c.Request.URL.Path))

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "认证失败：用户账户未激活",
			})
			c.Abort()
			return
		}

		// 构建认证用户信息
		user := &AuthenticatedUser{
			ID:       claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			IsActive: claims.IsActive,
		}

		// 设置用户上下文
		SetUserContext(c, user, claims)

		// 设置服务依赖到上下文
		services := &ContextServices{
			JWTService: m.jwtService,
			RBACCache:  m.rbacPermissionService,
			Logger:     m.logger,
		}
		SetServices(c, services)

		// 记录认证成功日志
		m.logger.Debug("Authentication successful",
			logging.NewField("user_id", claims.UserID),
			logging.NewField("username", claims.Username),
			logging.NewField("path", c.Request.URL.Path),
			logging.NewField("method", c.Request.Method))

		c.Next()
	}
}

// OptionalAuth 可选认证的中间件
// 如果存在有效token则设置用户上下文，否则继续处理请求
func (m *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 尝试提取JWT token
		token, err := ExtractTokenFromRequest(c)
		if err != nil {
			// 没有token，继续处理请求
			m.logger.Debug("Optional auth: no token found",
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method))
			c.Next()
			return
		}

		// 尝试验证JWT token
		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			// token无效，记录警告但继续处理请求
			m.logger.Debug("Optional auth: token validation failed",
				logging.NewField("error", err.Error()),
				logging.NewField("path", c.Request.URL.Path))
			c.Next()
			return
		}

		// 检查用户是否激活
		if !claims.IsActive {
			m.logger.Debug("Optional auth: user inactive",
				logging.NewField("user_id", claims.UserID),
				logging.NewField("username", claims.Username))
			c.Next()
			return
		}

		// 构建认证用户信息
		user := &AuthenticatedUser{
			ID:       claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			IsActive: claims.IsActive,
		}

		// 设置用户上下文
		SetUserContext(c, user, claims)

		// 设置服务依赖到上下文
		services := &ContextServices{
			JWTService: m.jwtService,
			RBACCache:  m.rbacPermissionService,
			Logger:     m.logger,
		}
		SetServices(c, services)

		m.logger.Debug("Optional auth: authentication successful",
			logging.NewField("user_id", claims.UserID),
			logging.NewField("username", claims.Username))

		c.Next()
	}
}

// RequirePermission 需要特定权限的中间件
// 要求用户已认证并具有指定权限
func (m *AuthMiddleware) RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 确保用户已认证
		userID := GetCurrentUserID(c)
		if userID == "" {
			m.logger.Warn("Permission check failed: user not authenticated",
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method))

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "需要认证才能访问此资源",
			})
			c.Abort()
			return
		}

		// 检查权限
		hasPermission, err := m.checkUserPermission(c.Request.Context(), userID, permission)
		if err != nil {
			m.logger.Error("Permission check error",
				logging.NewField("user_id", userID),
				logging.NewField("permission", permission),
				logging.NewField("error", err.Error()))

			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "权限检查失败",
			})
			c.Abort()
			return
		}

		if !hasPermission {
			m.logger.Warn("Permission denied",
				logging.NewField("user_id", userID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method))

			c.JSON(http.StatusForbidden, gin.H{
				"error":      "权限不足",
				"permission": permission,
			})
			c.Abort()
			return
		}

		m.logger.Debug("Permission check passed",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission))

		c.Next()
	}
}

// RequireTwoFactor 需要双因子认证的中间件
// 要求用户已完成双因子认证
func (m *AuthMiddleware) RequireTwoFactor() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 确保用户已认证
		claims, err := GetUserClaims(c)
		if err != nil {
			m.logger.Warn("Two-factor check failed: user not authenticated",
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method))

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "需要认证才能访问此资源",
			})
			c.Abort()
			return
		}

		// 检查是否已完成双因子认证
		if !claims.TwoFactorCompleted {
			m.logger.Warn("Two-factor authentication required",
				logging.NewField("user_id", claims.UserID),
				logging.NewField("username", claims.Username),
				logging.NewField("totp_enabled", claims.TOTPEnabled),
				logging.NewField("path", c.Request.URL.Path))

			c.JSON(http.StatusForbidden, gin.H{
				"error":                "需要完成双因子认证",
				"requires_two_factor":  true,
				"totp_enabled":         claims.TOTPEnabled,
				"two_factor_completed": claims.TwoFactorCompleted,
			})
			c.Abort()
			return
		}

		m.logger.Debug("Two-factor authentication check passed",
			logging.NewField("user_id", claims.UserID),
			logging.NewField("username", claims.Username))

		c.Next()
	}
}

// checkUserPermission 检查用户权限的辅助方法
func (m *AuthMiddleware) checkUserPermission(ctx context.Context, userID, permission string) (bool, error) {
	if m.rbacPermissionService == nil {
		// 如果没有RBAC服务，尝试从JWT claims中检查
		return m.checkPermissionFromClaims(ctx, permission)
	}

	// 使用RBAC服务验证权限
	result, err := m.rbacPermissionService.ValidateUserPermission(ctx, userID, permission)
	if err != nil {
		return false, fmt.Errorf("权限验证失败: %w", err)
	}

	return result.HasPermission, nil
}

// checkPermissionFromClaims 从JWT claims中检查权限
func (m *AuthMiddleware) checkPermissionFromClaims(ctx context.Context, permission string) (bool, error) {
	// 从上下文中获取Gin context
	ginCtx, ok := ctx.(*gin.Context)
	if !ok {
		return false, fmt.Errorf("无法获取Gin上下文")
	}

	claims, err := GetUserClaims(ginCtx)
	if err != nil {
		return false, fmt.Errorf("无法获取用户声明: %w", err)
	}

	// 检查权限列表
	for _, userPermission := range claims.Permissions {
		if userPermission == permission {
			return true, nil
		}
	}

	return false, nil
}
