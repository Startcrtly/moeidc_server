// Package interfaces contains the auth context interfaces layer
package interfaces

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"moeserver/internal/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// AuthHandler 认证处理器
type AuthHandler struct {
	authService    *application.AuthService
	sessionService *application.SessionService
}

// NewAuthHandler 创建认证处理器
func NewAuthHandler(authService *application.AuthService, sessionService *application.SessionService) *AuthHandler {
	return &AuthHandler{
		authService:    authService,
		sessionService: sessionService,
	}
}

// Login 用户登录
func (h *AuthHandler) Login(c *gin.Context) {
	var request application.LoginRequest

	// 绑定并验证请求参数
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "请求参数错误",
			"details": err.Error(),
		})
		return
	}

	// 验证请求
	if err := request.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "请求验证失败",
			"details": err.Error(),
		})
		return
	}

	// 设置客户端信息
	request.ClientIP = c.ClientIP()
	request.UserAgent = c.GetHeader("User-Agent")

	// 调用应用服务
	response, err := h.authService.Login(c.Request.Context(), &request)
	if err != nil {
		h.handleError(c, err)
		return
	}

	// 检查是否需要双因子认证
	if response.RequiresTwoFactor {
		// 需要双因子认证，不设置会话Cookie，返回双因子认证信息
		c.JSON(http.StatusOK, gin.H{
			"message": "需要双因子认证",
			"data": gin.H{
				"requires_two_factor":   true,
				"two_factor_session_id": response.TwoFactorSessionID,
				"user_id":               response.User.ID,
				"username":              response.User.Username,
			},
		})
		return
	}

	// 不需要双因子认证，设置会话Cookie
	h.setSessionCookie(c, response.SessionID, response.ExpiresAt)

	c.JSON(http.StatusOK, gin.H{
		"message": "登录成功",
		"data":    response,
	})
}

// Logout 用户登出
func (h *AuthHandler) Logout(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "未找到会话信息",
		})
		return
	}

	// 调用应用服务
	if err := h.authService.Logout(c.Request.Context(), sessionID); err != nil {
		h.handleError(c, err)
		return
	}

	// 清除会话Cookie
	h.clearSessionCookie(c)

	c.JSON(http.StatusOK, gin.H{
		"message": "登出成功",
	})
}

// ValidateSession 验证会话
func (h *AuthHandler) ValidateSession(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "未找到会话信息",
		})
		return
	}

	// 验证会话
	sessionInfo, err := h.authService.ValidateSession(c.Request.Context(), sessionID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "会话验证成功",
		"data":    sessionInfo,
	})
}

// RefreshSession 刷新会话
func (h *AuthHandler) RefreshSession(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "未找到会话信息",
		})
		return
	}

	// 刷新会话
	sessionInfo, err := h.authService.RefreshSession(c.Request.Context(), sessionID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	// 更新会话Cookie
	h.setSessionCookie(c, sessionInfo.SessionID, sessionInfo.ExpiresAt)

	c.JSON(http.StatusOK, gin.H{
		"message": "会话刷新成功",
		"data":    sessionInfo,
	})
}

// GetUserSessions 获取用户会话列表
func (h *AuthHandler) GetUserSessions(c *gin.Context) {
	userID := c.Param("userID")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	sessions, err := h.authService.GetUserSessions(c.Request.Context(), userID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取用户会话成功",
		"data": gin.H{
			"sessions": sessions,
		},
	})
}

// InvalidateUserSessions 使用户所有会话失效
func (h *AuthHandler) InvalidateUserSessions(c *gin.Context) {
	userID := c.Param("userID")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	if err := h.authService.InvalidateUserSessions(c.Request.Context(), userID); err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "用户会话已全部失效",
	})
}

// 私有辅助方法

// getSessionIDFromRequest 从请求中获取会话ID
func (h *AuthHandler) getSessionIDFromRequest(c *gin.Context) string {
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

// setSessionCookie 设置会话Cookie
func (h *AuthHandler) setSessionCookie(c *gin.Context, sessionID string, expiresAt time.Time) {
	// 从配置中获取认证配置
	authConfig := h.getAuthConfig()

	maxAge := int(time.Until(expiresAt).Seconds())

	// 设置SameSite属性
	sameSite := http.SameSiteLaxMode
	switch strings.ToLower(authConfig.CookieSameSite) {
	case "lax":
		sameSite = http.SameSiteLaxMode
	case "none":
		sameSite = http.SameSiteNoneMode
	case "strict":
		sameSite = http.SameSiteStrictMode
	}

	c.SetSameSite(sameSite)
	c.SetCookie(
		"session_id",              // name
		sessionID,                 // value
		maxAge,                    // maxAge
		authConfig.CookiePath,     // path
		authConfig.CookieDomain,   // domain
		authConfig.CookieSecure,   // secure
		authConfig.CookieHttpOnly, // httpOnly
	)
}

// clearSessionCookie 清除会话Cookie
func (h *AuthHandler) clearSessionCookie(c *gin.Context) {
	c.SetCookie(
		"session_id", // name
		"",           // value
		-1,           // maxAge (negative to delete)
		"/",          // path
		"",           // domain
		false,        // secure
		true,         // httpOnly
	)
}

// handleError 处理错误
func (h *AuthHandler) handleError(c *gin.Context, err error) {
	// 这里可以根据错误类型返回不同的HTTP状态码
	// 暂时简化处理
	c.JSON(http.StatusInternalServerError, gin.H{
		"error":   "内部服务器错误",
		"details": err.Error(),
	})
}

// getAuthConfig 获取认证配置
func (h *AuthHandler) getAuthConfig() *AuthConfig {
	config := &AuthConfig{
		CookiePath:     "/",
		CookieDomain:   "",
		CookieSecure:   false,
		CookieHttpOnly: true,
		CookieSameSite: "lax",
	}

	// 从环境变量中获取配置值
	if cookieDomain := os.Getenv("AUTH_COOKIE_DOMAIN"); cookieDomain != "" {
		config.CookieDomain = cookieDomain
	}
	if cookieSecure := os.Getenv("AUTH_COOKIE_SECURE"); cookieSecure != "" {
		if secure, err := strconv.ParseBool(cookieSecure); err == nil {
			config.CookieSecure = secure
		}
	}
	if cookieSameSite := os.Getenv("AUTH_COOKIE_SAME_SITE"); cookieSameSite != "" {
		config.CookieSameSite = cookieSameSite
	}

	return config
}

// AuthConfig 认证配置
type AuthConfig struct {
	CookiePath     string
	CookieDomain   string
	CookieSecure   bool
	CookieHttpOnly bool
	CookieSameSite string
}
