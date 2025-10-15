package http

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// AuthConfig 认证配置
type AuthConfig struct {
	CookieName     string        // Cookie名称
	CookieDomain   string        // Cookie域名
	CookiePath     string        // Cookie路径
	CookieSecure   bool          // 是否只在HTTPS下发送
	CookieHttpOnly bool          // 是否HttpOnly
	CookieSameSite string        // SameSite策略
	SessionTimeout time.Duration // 会话超时时间
	SkipPaths      []string      // 跳过认证的路径
}

// DefaultAuthConfig 默认认证配置
func DefaultAuthConfig() *AuthConfig {
	return &AuthConfig{
		CookieName:     "session_id",
		CookieDomain:   "",
		CookiePath:     "/",
		CookieSecure:   false,     // 开发环境为false，生产环境应该为true
		CookieHttpOnly: true,     // 防止XSS攻击
		CookieSameSite: "Lax", // 默认为Lax，生产环境跨域应为None
		SessionTimeout: 24 * time.Hour,
		SkipPaths: []string{
			"/health",
			"/ready",
			"/api/v1/auth/login",
			"/api/v1/auth/register",
			"/api/v1/ping",
		},
	}
}

// UserInfo 用户信息
type UserInfo struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Email    string   `json:"email"`
	Roles    []string `json:"roles"`
	IsActive bool     `json:"is_active"`
}

// HasRole 检查用户是否有指定角色
func (u *UserInfo) HasRole(role string) bool {
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// HasAnyRole 检查用户是否有任意指定角色
func (u *UserInfo) HasAnyRole(roles ...string) bool {
	for _, role := range roles {
		if u.HasRole(role) {
			return true
		}
	}
	return false
}

// SessionStore 会话存储接口
type SessionStore interface {
	Set(sessionID string, userInfo *UserInfo, expiration time.Duration) error
	Get(sessionID string) (*UserInfo, error)
	Delete(sessionID string) error
	Refresh(sessionID string, expiration time.Duration) error
}

// AuthMiddleware 认证中间件
type AuthMiddleware struct {
	config       *AuthConfig
	sessionStore SessionStore
	logger       logging.Logger
	formatter    *ResponseFormatter
}

// NewAuthMiddleware 创建认证中间件
func NewAuthMiddleware(config *AuthConfig, sessionStore SessionStore, logger logging.Logger) *AuthMiddleware {
	if config == nil {
		config = DefaultAuthConfig()
	}

	return &AuthMiddleware{
		config:       config,
		sessionStore: sessionStore,
		logger:       logger,
		formatter:    NewResponseFormatter(),
	}
}

// RequireAuth 需要认证的中间件
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 检查是否跳过认证
		if m.shouldSkipAuth(c.Request.URL.Path) {
			c.Next()
			return
		}

		// 获取会话ID
		sessionID, err := m.getSessionID(c)
		if err != nil {
			// 检查是否为QQ内置浏览器
			userAgent := c.GetHeader("User-Agent")
			isQQBrowser := m.isQQBrowser(userAgent)
			
			// 添加详细的调试信息
			m.logger.Warn("Missing session cookie",
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()),
				logging.NewField("user_agent", userAgent),
				logging.NewField("is_qq_browser", isQQBrowser),
				logging.NewField("origin", c.GetHeader("Origin")),
				logging.NewField("referer", c.GetHeader("Referer")),
				logging.NewField("cookies", c.Request.Header.Get("Cookie")),
				logging.NewField("x_session_id", c.GetHeader("X-Session-ID")),
				logging.NewField("authorization", c.GetHeader("Authorization")))

			// 根据不同的错误情况返回不同的错误信息
			if isQQBrowser {
				m.formatter.Unauthorized(c, "检测到您正在使用QQ内置浏览器，可能存在Cookie兼容性问题，请尝试使用系统浏览器访问")
			} else {
				m.formatter.Unauthorized(c, "认证信息缺失，请先登录")
			}
			c.Abort()
			return
		}

		// 验证会话
		userInfo, err := m.sessionStore.Get(sessionID)
		if err != nil {
			m.logger.Warn("Session validation failed",
				logging.NewField("error", err.Error()),
				logging.NewField("session_id", sessionID),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))

			m.formatter.Unauthorized(c, "认证信息无效或已过期，请重新登录")
			c.Abort()
			return
		}

		// 检查用户是否激活
		if !userInfo.IsActive {
			m.logger.Warn("Inactive user attempted access",
				logging.NewField("user_id", userInfo.ID),
				logging.NewField("path", c.Request.URL.Path))

			m.formatter.Forbidden(c, "用户账户已被禁用，请联系管理员")
			c.Abort()
			return
		}

		// 刷新会话过期时间
		if err := m.sessionStore.Refresh(sessionID, m.config.SessionTimeout); err != nil {
			m.logger.Warn("Failed to refresh session",
				logging.NewField("error", err.Error()),
				logging.NewField("session_id", sessionID))
		}

		// 设置用户信息到上下文
		c.Set("user_info", userInfo)
		c.Set("user_id", userInfo.ID)
		c.Set("user_roles", userInfo.Roles)
		c.Set("session_id", sessionID)

		m.logger.Debug("User authenticated",
			logging.NewField("user_id", userInfo.ID),
			logging.NewField("username", userInfo.Username),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireRole 需要特定角色的中间件
func (m *AuthMiddleware) RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userInfo, exists := c.Get("user_info")
		if !exists {
			m.formatter.Unauthorized(c, "用户信息缺失")
			c.Abort()
			return
		}

		user, ok := userInfo.(*UserInfo)
		if !ok {
			m.formatter.Unauthorized(c, "用户信息格式错误")
			c.Abort()
			return
		}

		// 检查用户是否有所需角色
		if !user.HasAnyRole(roles...) {
			m.logger.Warn("Insufficient permissions",
				logging.NewField("user_id", user.ID),
				logging.NewField("user_roles", user.Roles),
				logging.NewField("required_roles", roles),
				logging.NewField("path", c.Request.URL.Path))

			m.formatter.Forbidden(c, "权限不足")
			c.Abort()
			return
		}

		c.Next()
	}
}

// OptionalAuth 可选认证中间件
func (m *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := m.getSessionID(c)
		if err == nil {
			if userInfo, err := m.sessionStore.Get(sessionID); err == nil && userInfo.IsActive {
				c.Set("user_info", userInfo)
				c.Set("user_id", userInfo.ID)
				c.Set("user_roles", userInfo.Roles)
				c.Set("session_id", sessionID)
			}
		}
		c.Next()
	}
}

// CreateSession 创建会话
func (m *AuthMiddleware) CreateSession(c *gin.Context, userInfo *UserInfo) (string, error) {
	// 生成会话ID
	sessionID := m.generateSessionID()

	// 存储会话
	if err := m.sessionStore.Set(sessionID, userInfo, m.config.SessionTimeout); err != nil {
		return "", fmt.Errorf("failed to create session: %w", err)
	}

	// 设置Cookie
	m.setSessionCookie(c, sessionID)

	m.logger.Info("Session created",
		logging.NewField("user_id", userInfo.ID),
		logging.NewField("session_id", sessionID))

	return sessionID, nil
}

// DestroySession 销毁会话
func (m *AuthMiddleware) DestroySession(c *gin.Context) error {
	sessionID, err := m.getSessionID(c)
	if err != nil {
		return nil // 没有会话就不需要销毁
	}

	// 删除会话存储
	if err := m.sessionStore.Delete(sessionID); err != nil {
		m.logger.Warn("Failed to delete session",
			logging.NewField("error", err.Error()),
			logging.NewField("session_id", sessionID))
	}

	// 清除Cookie
	m.clearSessionCookie(c)

	m.logger.Info("Session destroyed",
		logging.NewField("session_id", sessionID))

	return nil
}

// shouldSkipAuth 检查是否应该跳过认证
func (m *AuthMiddleware) shouldSkipAuth(path string) bool {
	for _, skipPath := range m.config.SkipPaths {
		if strings.HasPrefix(path, skipPath) {
			return true
		}
	}
	return false
}

// getSessionID 获取会话ID
func (m *AuthMiddleware) getSessionID(c *gin.Context) (string, error) {
	// 首先尝试从Cookie获取
	if cookie, err := c.Cookie(m.config.CookieName); err == nil && cookie != "" {
		return cookie, nil
	}

	// 然后尝试从Header获取
	if sessionID := c.GetHeader("X-Session-ID"); sessionID != "" {
		return sessionID, nil
	}

	// 最后尝试从Authorization Header获取
	if auth := c.GetHeader("Authorization"); auth != "" {
		// 假设格式为 "Bearer <session_id>"
		if len(auth) > 7 && auth[:7] == "Bearer " {
			return auth[7:], nil
		}
		// 支持直接传递session_id的格式
		return auth, nil
	}

	return "", fmt.Errorf("session not found")
}

// generateSessionID 生成会话ID
func (m *AuthMiddleware) generateSessionID() string {
	// 使用加密安全的随机数生成器生成会话ID
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		// 如果随机数生成失败，回退到基于时间戳的方案（但仍添加一些随机性）
		m.logger.Error("Failed to generate secure random session ID, falling back to timestamp-based method",
			logging.NewField("error", err.Error()))
		
		// 添加一些额外的随机性到时间戳方法
		fallbackBytes := make([]byte, 8)
		rand.Read(fallbackBytes) // 即使出错也继续
		return fmt.Sprintf("sess_%d_%s", time.Now().UnixNano(), hex.EncodeToString(fallbackBytes))
	}
	
	return "sess_" + hex.EncodeToString(bytes)
}

// setSessionCookie 设置会话Cookie
func (m *AuthMiddleware) setSessionCookie(c *gin.Context, sessionID string) {
	sameSite := http.SameSiteLaxMode
	switch strings.ToLower(m.config.CookieSameSite) {
	case "lax":
		sameSite = http.SameSiteLaxMode
	case "none":
		sameSite = http.SameSiteNoneMode
	case "strict":
		sameSite = http.SameSiteStrictMode
	}

	c.SetSameSite(sameSite)
	c.SetCookie(
		m.config.CookieName,
		sessionID,
		int(m.config.SessionTimeout.Seconds()),
		m.config.CookiePath,
		m.config.CookieDomain,
		m.config.CookieSecure,
		m.config.CookieHttpOnly,
	)
}

// clearSessionCookie 清除会话Cookie
func (m *AuthMiddleware) clearSessionCookie(c *gin.Context) {
	c.SetCookie(
		m.config.CookieName,
		"",
		-1, // 立即过期
		m.config.CookiePath,
		m.config.CookieDomain,
		m.config.CookieSecure,
		m.config.CookieHttpOnly,
	)
}

// isQQBrowser 检查是否为QQ内置浏览器
func (m *AuthMiddleware) isQQBrowser(userAgent string) bool {
	if userAgent == "" {
		return false
	}
	
	userAgent = strings.ToLower(userAgent)
	// QQ内置浏览器的User-Agent特征
	qqBrowserPatterns := []string{
		"qq/",           // QQ客户端内置浏览器
		"qqbrowser",     // QQ浏览器
		"mqqbrowser",    // 手机QQ浏览器
		"qzone/",        // QQ空间
	}
	
	for _, pattern := range qqBrowserPatterns {
		if strings.Contains(userAgent, pattern) {
			return true
		}
	}
	
	return false
}
