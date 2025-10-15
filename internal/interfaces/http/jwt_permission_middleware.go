package http

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// JWTPermissionClaims JWT权限声明
type JWTPermissionClaims struct {
	UserID      string   `json:"user_id"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	IsActive    bool     `json:"is_active"`
	jwt.RegisteredClaims
}

// JWTPermissionMiddleware JWT权限验证中间件
type JWTPermissionMiddleware struct {
	authService   application.AuthorizationService
	logger        logging.Logger
	formatter     *ResponseFormatter
	jwtSecret     []byte
	tokenHeader   string
	tokenPrefix   string
	skipPaths     []string
	refreshBuffer time.Duration // 权限刷新缓冲时间
}

// JWTPermissionConfig JWT权限中间件配置
type JWTPermissionConfig struct {
	JWTSecret     string        `json:"jwt_secret"`
	TokenHeader   string        `json:"token_header"`
	TokenPrefix   string        `json:"token_prefix"`
	SkipPaths     []string      `json:"skip_paths"`
	RefreshBuffer time.Duration `json:"refresh_buffer"`
}

// DefaultJWTPermissionConfig 默认JWT权限配置
func DefaultJWTPermissionConfig() *JWTPermissionConfig {
	return &JWTPermissionConfig{
		JWTSecret:   "your-secret-key", // 应该从环境变量获取
		TokenHeader: "Authorization",
		TokenPrefix: "Bearer ",
		SkipPaths: []string{
			"/health",
			"/ready",
			"/api/v1/auth/login",
			"/api/v1/auth/register",
			"/api/v1/ping",
		},
		RefreshBuffer: 5 * time.Minute,
	}
}

// NewJWTPermissionMiddleware 创建JWT权限验证中间件
func NewJWTPermissionMiddleware(
	config *JWTPermissionConfig,
	authService application.AuthorizationService,
	logger logging.Logger,
) *JWTPermissionMiddleware {
	if config == nil {
		config = DefaultJWTPermissionConfig()
	}

	return &JWTPermissionMiddleware{
		authService:   authService,
		logger:        logger,
		formatter:     NewResponseFormatter(),
		jwtSecret:     []byte(config.JWTSecret),
		tokenHeader:   config.TokenHeader,
		tokenPrefix:   config.TokenPrefix,
		skipPaths:     config.SkipPaths,
		refreshBuffer: config.RefreshBuffer,
	}
}

// RequireJWTAuth JWT认证中间件
func (m *JWTPermissionMiddleware) RequireJWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 检查是否跳过认证
		if m.shouldSkipAuth(c.Request.URL.Path) {
			c.Next()
			return
		}

		// 获取并验证JWT token
		claims, err := m.validateJWTToken(c)
		if err != nil {
			m.logger.Warn("JWT authentication failed",
				logging.NewField("error", err.Error()),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Unauthorized(c, "认证失败")
			c.Abort()
			return
		}

		// 检查用户是否激活
		if !claims.IsActive {
			m.logger.Warn("Inactive user attempted access",
				logging.NewField("user_id", claims.UserID),
				logging.NewField("path", c.Request.URL.Path))
			m.formatter.Forbidden(c, "用户账户已被禁用")
			c.Abort()
			return
		}

		// 设置用户信息到上下文
		m.setUserContext(c, claims)

		// 检查是否需要刷新权限信息
		if m.shouldRefreshPermissions(claims) {
			if err := m.refreshUserPermissions(c, claims); err != nil {
				m.logger.Warn("Failed to refresh user permissions",
					logging.NewField("error", err.Error()),
					logging.NewField("user_id", claims.UserID))
				// 权限刷新失败不阻止请求，使用token中的权限
			}
		}

		m.logger.Debug("JWT authentication successful",
			logging.NewField("user_id", claims.UserID),
			logging.NewField("username", claims.Username),
			logging.NewField("path", c.Request.URL.Path))

		c.Next()
	}
}

// RequireJWTPermission JWT权限验证中间件
func (m *JWTPermissionMiddleware) RequireJWTPermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 首先执行JWT认证
		m.RequireJWTAuth()(c)
		if c.IsAborted() {
			return
		}

		// 获取用户ID
		userID := m.getUserID(c)
		if userID == "" {
			m.formatter.Unauthorized(c, "用户信息缺失")
			c.Abort()
			return
		}

		// 验证权限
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
			m.logger.Warn("JWT permission denied",
				logging.NewField("user_id", userID),
				logging.NewField("permission", permission),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("client_ip", c.ClientIP()))
			m.formatter.Forbidden(c, fmt.Sprintf("权限不足，需要权限: %s", permission))
			c.Abort()
			return
		}

		c.Next()
	}
}

// OptionalJWTAuth 可选JWT认证中间件
func (m *JWTPermissionMiddleware) OptionalJWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 尝试验证JWT token，失败不阻止请求
		if claims, err := m.validateJWTToken(c); err == nil && claims.IsActive {
			m.setUserContext(c, claims)

			// 尝试刷新权限信息
			if m.shouldRefreshPermissions(claims) {
				if err := m.refreshUserPermissions(c, claims); err != nil {
					m.logger.Debug("Failed to refresh user permissions in optional auth",
						logging.NewField("error", err.Error()),
						logging.NewField("user_id", claims.UserID))
				}
			}
		}

		c.Next()
	}
}

// validateJWTToken 验证JWT token
func (m *JWTPermissionMiddleware) validateJWTToken(c *gin.Context) (*JWTPermissionClaims, error) {
	// 获取token
	tokenString := m.getTokenFromRequest(c)
	if tokenString == "" {
		return nil, fmt.Errorf("token not found")
	}

	// 检查token是否在黑名单中
	if blacklisted, err := m.IsTokenBlacklisted(c.Request.Context(), tokenString); err != nil {
		m.logger.Warn("Failed to check token blacklist",
			logging.NewField("error", err.Error()),
			logging.NewField("token", tokenString))
		// 如果检查黑名单失败，我们仍然继续验证token，但记录警告
	} else if blacklisted {
		return nil, fmt.Errorf("token is blacklisted")
	}

	// 解析token
	token, err := jwt.ParseWithClaims(tokenString, &JWTPermissionClaims{}, func(token *jwt.Token) (interface{}, error) {
		// 验证签名方法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return m.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	// 验证token有效性
	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	// 获取claims
	claims, ok := token.Claims.(*JWTPermissionClaims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	// 验证token是否过期
	if claims.ExpiresAt != nil && claims.ExpiresAt.Time.Before(time.Now()) {
		return nil, fmt.Errorf("token expired")
	}

	return claims, nil
}

// getTokenFromRequest 从请求中获取token
func (m *JWTPermissionMiddleware) getTokenFromRequest(c *gin.Context) string {
	// 从Header获取
	authHeader := c.GetHeader(m.tokenHeader)
	if authHeader != "" && strings.HasPrefix(authHeader, m.tokenPrefix) {
		return strings.TrimPrefix(authHeader, m.tokenPrefix)
	}

	// 从Query参数获取
	if token := c.Query("token"); token != "" {
		return token
	}

	// 从Cookie获取
	if token, err := c.Cookie("jwt_token"); err == nil && token != "" {
		return token
	}

	return ""
}

// setUserContext 设置用户上下文信息
func (m *JWTPermissionMiddleware) setUserContext(c *gin.Context, claims *JWTPermissionClaims) {
	// 设置用户信息
	userInfo := &UserInfo{
		ID:       claims.UserID,
		Username: claims.Username,
		Email:    claims.Email,
		Roles:    claims.Roles,
		IsActive: claims.IsActive,
	}

	c.Set("user_info", userInfo)
	c.Set("user_id", claims.UserID)
	c.Set("user_roles", claims.Roles)
	c.Set("user_permissions", claims.Permissions)
	c.Set("jwt_claims", claims)
}

// shouldSkipAuth 检查是否应该跳过认证
func (m *JWTPermissionMiddleware) shouldSkipAuth(path string) bool {
	for _, skipPath := range m.skipPaths {
		if strings.HasPrefix(path, skipPath) {
			return true
		}
	}
	return false
}

// shouldRefreshPermissions 检查是否需要刷新权限
func (m *JWTPermissionMiddleware) shouldRefreshPermissions(claims *JWTPermissionClaims) bool {
	// 如果token即将过期，刷新权限
	if claims.ExpiresAt != nil {
		timeUntilExpiry := time.Until(claims.ExpiresAt.Time)
		if timeUntilExpiry < m.refreshBuffer {
			return true
		}
	}

	// 如果权限列表为空，尝试刷新
	if len(claims.Permissions) == 0 {
		return true
	}

	return false
}

// refreshUserPermissions 刷新用户权限
func (m *JWTPermissionMiddleware) refreshUserPermissions(c *gin.Context, claims *JWTPermissionClaims) error {
	ctx := c.Request.Context()

	// 从权限服务获取最新权限
	permissions, err := m.authService.GetUserPermissions(ctx, claims.UserID)
	if err != nil {
		return fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 更新上下文中的权限信息
	c.Set("user_permissions", permissions)

	m.logger.Debug("User permissions refreshed",
		logging.NewField("user_id", claims.UserID),
		logging.NewField("permissions_count", len(permissions)))

	return nil
}

// getUserID 从上下文获取用户ID
func (m *JWTPermissionMiddleware) getUserID(c *gin.Context) string {
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(string); ok {
			return id
		}
	}
	return ""
}

// GenerateJWTToken 生成JWT token（包含权限信息）
func (m *JWTPermissionMiddleware) GenerateJWTToken(ctx context.Context, userID, username, email string, roles []string, expiration time.Duration) (string, error) {
	// 获取用户权限
	permissions, err := m.authService.GetUserPermissions(ctx, userID)
	if err != nil {
		m.logger.Warn("Failed to get user permissions for token generation",
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", userID))
		// 权限获取失败时使用空权限列表
		permissions = []string{}
	}

	// 创建claims
	now := time.Now()
	claims := &JWTPermissionClaims{
		UserID:      userID,
		Username:    username,
		Email:       email,
		Roles:       roles,
		Permissions: permissions,
		IsActive:    true,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiration)),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "moeserver-server",
			Subject:   userID,
		},
	}

	// 生成token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(m.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	m.logger.Info("JWT token generated",
		logging.NewField("user_id", userID),
		logging.NewField("username", username),
		logging.NewField("permissions_count", len(permissions)),
		logging.NewField("expires_at", claims.ExpiresAt.Time))

	return tokenString, nil
}

// RefreshJWTToken 刷新JWT token
func (m *JWTPermissionMiddleware) RefreshJWTToken(ctx context.Context, tokenString string, expiration time.Duration) (string, error) {
	// 解析现有token
	claims, err := m.validateJWTToken(&gin.Context{
		Request: &http.Request{
			Header: http.Header{
				m.tokenHeader: []string{m.tokenPrefix + tokenString},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to validate existing token: %w", err)
	}

	// 生成新token
	return m.GenerateJWTToken(ctx, claims.UserID, claims.Username, claims.Email, claims.Roles, expiration)
}

// InvalidateUserTokens 使用户token失效（通过权限缓存失效实现）
func (m *JWTPermissionMiddleware) InvalidateUserTokens(ctx context.Context, userID string) error {
	// 这里可以实现token黑名单机制
	// 目前通过权限缓存失效来间接实现
	if authService, ok := m.authService.(*application.AuthorizationServiceImpl); ok {
		return authService.InvalidateUserPermissionCache(ctx, userID)
	}
	return nil
}

// AddTokenToBlacklist 将token添加到黑名单
func (m *JWTPermissionMiddleware) AddTokenToBlacklist(ctx context.Context, tokenString string) error {
	// 获取token的过期时间
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return m.jwtSecret, nil
	})
	if err != nil {
		return fmt.Errorf("failed to parse token: %w", err)
	}

	// 检查token是否有效
	if !token.Valid {
		return fmt.Errorf("invalid token")
	}

	// 获取claims
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return fmt.Errorf("invalid token claims")
	}

	// 获取过期时间
	exp, ok := claims["exp"].(float64)
	if !ok {
		return fmt.Errorf("missing expiration time")
	}

	// 计算剩余过期时间
	expiration := time.Until(time.Unix(int64(exp), 0))
	if expiration <= 0 {
		return fmt.Errorf("token already expired")
	}

	// 如果authService实现了TokenBlacklist接口，则使用它来添加token到黑名单
	if blacklistService, ok := m.authService.(interface {
		AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	}); ok {
		return blacklistService.AddTokenToBlacklist(ctx, tokenString, expiration)
	}

	return nil
}

// IsTokenBlacklisted 检查token是否在黑名单中
func (m *JWTPermissionMiddleware) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 如果authService实现了TokenBlacklist接口，则使用它来检查token是否在黑名单中
	if blacklistService, ok := m.authService.(interface {
		IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)
	}); ok {
		return blacklistService.IsTokenBlacklisted(ctx, tokenString)
	}

	return false, nil
}
