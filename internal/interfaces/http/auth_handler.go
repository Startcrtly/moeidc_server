package http

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// AuthHandler 认证处理器
type AuthHandler struct {
	*BaseHandler
	authService *application.AuthService
}

// NewAuthHandler 创建认证处理器
func NewAuthHandler(logger logging.Logger, authService *application.AuthService) *AuthHandler {
	return &AuthHandler{
		BaseHandler: NewBaseHandler(logger),
		authService: authService,
	}
}

// Register 用户注册
// @Summary 用户注册
// @Description 注册新用户，无需认证
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body application.RegisterRequest true "注册请求参数"
// @Success 201 {object} APIResponse{data=application.UserDTO} "注册成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 409 {object} APIResponse "用户已存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var request application.RegisterRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	user, err := h.authService.Register(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, user, "用户注册成功")
}

// Login 用户登录
// @Summary 用户登录
// @Description 用户登录获取认证令牌，无需认证
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body application.LoginRequest true "登录请求参数"
// @Success 200 {object} APIResponse{data=application.LoginResponse} "登录成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "用户名或密码错误"
// @Failure 403 {object} APIResponse "用户账户已被禁用"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var request application.LoginRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 设置客户端信息
	request.ClientIP = c.ClientIP()
	request.UserAgent = c.GetHeader("User-Agent")

	// 调用应用服务
	response, err := h.authService.Login(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	// 设置会话Cookie
	h.setSessionCookie(c, response.SessionID, response.ExpiresAt)

	h.Success(c, response, "登录成功")
}

// Logout 用户登出
// @Summary 用户登出
// @Description 用户登出，需要认证
// @Tags Auth
// @Produce json
// @Security Bearer
// @Success 200 {object} APIResponse "登出成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		h.formatter.Unauthorized(c, "未找到会话信息")
		return
	}

	// 调用应用服务
	if err := h.authService.Logout(c.Request.Context(), sessionID); err != nil {
		h.HandleError(c, err)
		return
	}

	// 清除会话Cookie
	h.clearSessionCookie(c)

	h.Success(c, nil, "登出成功")
}

// GetProfile 获取用户档案
// @Summary 获取用户档案
// @Description 获取当前登录用户的信息，需要认证
// @Tags Auth
// @Produce json
// @Security Bearer
// @Success 200 {object} APIResponse{data=application.UserDTO} "获取用户档案成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "用户账户已被禁用"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/auth/profile [get]
func (h *AuthHandler) GetProfile(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		h.formatter.Unauthorized(c, "未找到会话信息")
		return
	}

	// 验证会话
	sessionInfo, err := h.authService.ValidateSession(c.Request.Context(), sessionID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, sessionInfo.User, "获取用户档案成功")
}

// RefreshSession 刷新会话
// @Summary 刷新会话
// @Description 刷新用户会话，延长登录状态，需要认证
// @Tags Auth
// @Produce json
// @Security Bearer
// @Success 200 {object} APIResponse{data=application.SessionInfo} "会话刷新成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) RefreshSession(c *gin.Context) {
	sessionID := h.getSessionIDFromRequest(c)
	if sessionID == "" {
		h.formatter.Unauthorized(c, "未找到会话信息")
		return
	}

	// 刷新会话
	sessionInfo, err := h.authService.RefreshSession(c.Request.Context(), sessionID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	// 更新会话Cookie
	h.setSessionCookie(c, sessionInfo.SessionID, sessionInfo.ExpiresAt)

	h.Success(c, sessionInfo, "会话刷新成功")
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
	authConfig := DefaultAuthConfig()
	
	// 从环境变量中获取配置值（如果有的话）
	if cookieDomain := os.Getenv("AUTH_COOKIE_DOMAIN"); cookieDomain != "" {
		authConfig.CookieDomain = cookieDomain
	}
	if cookieSecure := os.Getenv("AUTH_COOKIE_SECURE"); cookieSecure != "" {
		if secure, err := strconv.ParseBool(cookieSecure); err == nil {
			authConfig.CookieSecure = secure
		}
	}
	if cookieSameSite := os.Getenv("AUTH_COOKIE_SAME_SITE"); cookieSameSite != "" {
		authConfig.CookieSameSite = cookieSameSite
	}
	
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
		"session_id",     // name
		sessionID,        // value
		maxAge,           // maxAge
		authConfig.CookiePath,    // path
		authConfig.CookieDomain,  // domain
		authConfig.CookieSecure,  // secure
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
