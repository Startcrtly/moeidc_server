package interfaces

import (
	"net/http"
	"strings"

	"moeserver/internal/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware 认证中间件
type AuthMiddleware struct {
	authService *application.AuthService
}

// NewAuthMiddleware 创建认证中间件
func NewAuthMiddleware(authService *application.AuthService) *AuthMiddleware {
	return &AuthMiddleware{
		authService: authService,
	}
}

// RequireAuth 需要认证的中间件
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := m.getSessionIDFromRequest(c)
		if sessionID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "未找到会话信息",
			})
			c.Abort()
			return
		}

		// 验证会话
		sessionInfo, err := m.authService.ValidateSession(c.Request.Context(), sessionID)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error":   "会话验证失败",
				"details": err.Error(),
			})
			c.Abort()
			return
		}

		// 将用户信息存储到上下文中
		c.Set("user_id", sessionInfo.User.ID)
		c.Set("username", sessionInfo.User.Username)
		c.Set("user_roles", sessionInfo.User.Roles)
		c.Set("session_id", sessionInfo.SessionID)
		c.Set("session_info", sessionInfo)

		c.Next()
	}
}

// OptionalAuth 可选认证的中间件
func (m *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := m.getSessionIDFromRequest(c)
		if sessionID == "" {
			c.Next()
			return
		}

		// 尝试验证会话
		sessionInfo, err := m.authService.ValidateSession(c.Request.Context(), sessionID)
		if err != nil {
			// 验证失败，但不阻止请求继续
			c.Next()
			return
		}

		// 将用户信息存储到上下文中
		c.Set("user_id", sessionInfo.User.ID)
		c.Set("username", sessionInfo.User.Username)
		c.Set("user_roles", sessionInfo.User.Roles)
		c.Set("session_id", sessionInfo.SessionID)
		c.Set("session_info", sessionInfo)

		c.Next()
	}
}

// RequireRoles 需要特定角色的中间件
func (m *AuthMiddleware) RequireRoles(requiredRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 首先确保用户已认证
		userRoles, exists := c.Get("user_roles")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "未认证",
			})
			c.Abort()
			return
		}

		roles, ok := userRoles.([]string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "用户角色信息格式错误",
			})
			c.Abort()
			return
		}

		// 检查用户是否具有所需角色
		if !m.hasAnyRole(roles, requiredRoles) {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "权限不足",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// getSessionIDFromRequest 从请求中获取会话ID
func (m *AuthMiddleware) getSessionIDFromRequest(c *gin.Context) string {
	// 首先尝试从Cookie获取
	if sessionID, err := c.Cookie("session_id"); err == nil && sessionID != "" {
		return sessionID
	}

	// 然后尝试从Header获取
	if sessionID := c.GetHeader("X-Session-ID"); sessionID != "" {
		return sessionID
	}

	// 最后尝试从Authorization Header获取
	if auth := c.GetHeader("Authorization"); auth != "" {
		// 假设格式为 "Bearer <session_id>"
		if len(auth) > 7 && auth[:7] == "Bearer " {
			return auth[7:]
		}
	}

	return ""
}

// hasAnyRole 检查用户是否具有任一所需角色
func (m *AuthMiddleware) hasAnyRole(userRoles, requiredRoles []string) bool {
	for _, userRole := range userRoles {
		for _, requiredRole := range requiredRoles {
			if strings.EqualFold(userRole, requiredRole) {
				return true
			}
		}
	}
	return false
}

// GetCurrentUser 获取当前用户信息的辅助函数
func GetCurrentUser(c *gin.Context) *application.UserDTO {
	sessionInfo, exists := c.Get("session_info")
	if !exists {
		return nil
	}

	info, ok := sessionInfo.(*application.SessionInfo)
	if !ok {
		return nil
	}

	return info.User
}

// GetCurrentUserID 获取当前用户ID的辅助函数
func GetCurrentUserID(c *gin.Context) string {
	userID, exists := c.Get("user_id")
	if !exists {
		return ""
	}

	id, ok := userID.(string)
	if !ok {
		return ""
	}

	return id
}

// GetCurrentSessionID 获取当前会话ID的辅助函数
func GetCurrentSessionID(c *gin.Context) string {
	sessionID, exists := c.Get("session_id")
	if !exists {
		return ""
	}

	id, ok := sessionID.(string)
	if !ok {
		return ""
	}

	return id
}
