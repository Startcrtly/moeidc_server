// Package application 包含认证上下文应用层
package application

import (
	"context"
	"errors"
	"fmt"
	userDomain "moeserver/internal/contexts/user/domain"
	sharedLogging "moeserver/shared/infrastructure/logging"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
)

// 用于存储认证信息的上下文键
const (
	UserContextKey    = "auth:user"
	ClaimsContextKey  = "auth:claims"
	ClientContextKey  = "auth:client"
	SessionContextKey = "auth:session"
	ServicesKey       = "auth:services" // 用于存储服务依赖
)

// ContextServices 上下文服务依赖
type ContextServices struct {
	JWTService     JWTService                // JWT服务
	UserRepository userDomain.UserRepository // 用户仓储
	RBACCache      RBACPermissionService     // RBAC缓存服务
	Logger         sharedLogging.Logger      // 日志服务
}

// UserDataSource 用户数据来源枚举
type UserDataSource int

const (
	DataSourceContext  UserDataSource = iota // 从上下文获取
	DataSourceJWT                            // 从JWT解析
	DataSourceCache                          // 从缓存获取
	DataSourceDatabase                       // 从数据库获取
)

// String 返回数据源的字符串表示
func (ds UserDataSource) String() string {
	switch ds {
	case DataSourceContext:
		return "context"
	case DataSourceJWT:
		return "jwt"
	case DataSourceCache:
		return "cache"
	case DataSourceDatabase:
		return "database"
	default:
		return "unknown"
	}
}

// UserInfo 扩展的用户信息
type UserInfo struct {
	*AuthenticatedUser
	Source      UserDataSource `json:"source"`      // 数据来源
	LoadedAt    time.Time      `json:"loaded_at"`   // 加载时间
	CacheHit    bool           `json:"cache_hit"`   // 是否命中缓存
	Permissions []string       `json:"permissions"` // 用户权限
	Roles       []string       `json:"roles"`       // 用户角色
}

// SetServices 设置上下文服务依赖
func SetServices(c *gin.Context, services *ContextServices) {
	if services != nil {
		c.Set(ServicesKey, services)
	}
}

// GetServices 获取上下文服务依赖
func GetServices(c *gin.Context) (*ContextServices, error) {
	if services, exists := c.Get(ServicesKey); exists {
		if contextServices, ok := services.(*ContextServices); ok && contextServices != nil {
			return contextServices, nil
		}
		return nil, errors.New("上下文中的服务依赖数据无效")
	}
	return nil, errors.New("上下文中未找到服务依赖")
}

// GetCurrentUserID 从请求上下文中提取当前用户ID
// 如果没有用户认证或上下文无效，返回空字符串
func GetCurrentUserID(c *gin.Context) string {
	// 首先尝试从JWT声明中获取用户ID
	if claims, exists := c.Get(ClaimsContextKey); exists {
		if jwtClaims, ok := claims.(*JWTClaims); ok && jwtClaims != nil {
			return jwtClaims.UserID
		}
	}

	// 尝试从认证用户对象中获取用户ID
	if user, exists := c.Get(UserContextKey); exists {
		if authUser, ok := user.(*AuthenticatedUser); ok && authUser != nil {
			return authUser.ID
		}
	}

	// 如果没有找到用户信息，返回空字符串
	return ""
}

// GetCurrentUserIDWithFallback 从多个数据源获取当前用户ID
// 按优先级顺序：上下文 -> JWT -> 缓存 -> 数据库
func GetCurrentUserIDWithFallback(c *gin.Context) (string, UserDataSource, error) {
	// 1. 尝试从上下文获取
	if userID := GetCurrentUserID(c); userID != "" {
		return userID, DataSourceContext, nil
	}

	// 2. 尝试从JWT Token获取（如果有Authorization头）
	if authHeader := c.GetHeader("Authorization"); authHeader != "" {
		if userID, err := extractUserIDFromToken(c, authHeader); err == nil && userID != "" {
			return userID, DataSourceJWT, nil
		}
	}

	return "", DataSourceContext, errors.New("无法获取用户ID")
}

// extractUserIDFromToken 从JWT Token中提取用户ID
func extractUserIDFromToken(c *gin.Context, authHeader string) (string, error) {
	services, err := GetServices(c)
	if err != nil {
		return "", err
	}

	// 提取token（去掉"Bearer "前缀）
	token := authHeader
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		token = authHeader[7:]
	}

	// 解析JWT claims
	claims, err := services.JWTService.ExtractClaims(token)
	if err != nil {
		return "", fmt.Errorf("解析JWT失败: %w", err)
	}

	return claims.UserID, nil
}

// GetCurrentUser 从请求上下文中提取完整的用户信息
// 如果没有用户认证或上下文无效，返回nil和错误
func GetCurrentUser(c *gin.Context) (*AuthenticatedUser, error) {
	// 尝试从上下文中获取用户
	if user, exists := c.Get(UserContextKey); exists {
		if authUser, ok := user.(*AuthenticatedUser); ok && authUser != nil {
			return authUser, nil
		}
		return nil, errors.New("上下文中的用户数据无效")
	}

	// 如果用户对象不可用，尝试从JWT声明构造用户
	if claims, exists := c.Get(ClaimsContextKey); exists {
		if jwtClaims, ok := claims.(*JWTClaims); ok && jwtClaims != nil {
			return &AuthenticatedUser{
				ID:       jwtClaims.UserID,
				Username: jwtClaims.Username,
				Email:    jwtClaims.Email,
				IsActive: jwtClaims.IsActive,
			}, nil
		}
		return nil, errors.New("上下文中的声明数据无效")
	}

	return nil, errors.New("上下文中未找到用户信息")
}

// GetCurrentUserInfo 从多个数据源获取完整的用户信息
// 按优先级顺序：上下文 -> JWT -> 缓存 -> 数据库
func GetCurrentUserInfo(c *gin.Context) (*UserInfo, error) {
	ctx := c.Request.Context()

	// 1. 尝试从上下文获取
	if user, err := GetCurrentUser(c); err == nil {
		userInfo := &UserInfo{
			AuthenticatedUser: user,
			Source:            DataSourceContext,
			LoadedAt:          time.Now(),
			CacheHit:          true,
		}

		// 尝试从JWT获取权限和角色信息
		if claims, err := GetUserClaims(c); err == nil {
			userInfo.Permissions = claims.Permissions
			userInfo.Roles = claims.Roles
		}

		return userInfo, nil
	}

	// 2. 尝试从JWT获取
	if userInfo, err := getUserInfoFromJWT(c, ctx); err == nil {
		return userInfo, nil
	}

	// 3. 尝试从缓存获取
	if userInfo, err := getUserInfoFromCache(c, ctx); err == nil {
		return userInfo, nil
	}

	// 4. 尝试从数据库获取
	if userInfo, err := getUserInfoFromDatabase(c, ctx); err == nil {
		return userInfo, nil
	}

	return nil, errors.New("无法从任何数据源获取用户信息")
}

// getUserInfoFromJWT 从JWT获取用户信息
func getUserInfoFromJWT(c *gin.Context, ctx context.Context) (*UserInfo, error) {
	services, err := GetServices(c)
	if err != nil {
		return nil, err
	}

	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return nil, errors.New("缺少Authorization头")
	}

	// 提取token
	token := authHeader
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		token = authHeader[7:]
	}

	// 验证并解析JWT
	claims, err := services.JWTService.ValidateToken(token)
	if err != nil {
		return nil, fmt.Errorf("JWT验证失败: %w", err)
	}

	userInfo := &UserInfo{
		AuthenticatedUser: &AuthenticatedUser{
			ID:       claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			IsActive: claims.IsActive,
		},
		Source:      DataSourceJWT,
		LoadedAt:    time.Now(),
		CacheHit:    false,
		Permissions: claims.Permissions,
		Roles:       claims.Roles,
	}

	// 将用户信息设置到上下文中以供后续使用
	SetUserContext(c, userInfo.AuthenticatedUser, claims)

	return userInfo, nil
}

// getUserInfoFromCache 从缓存获取用户信息
func getUserInfoFromCache(c *gin.Context, ctx context.Context) (*UserInfo, error) {
	services, err := GetServices(c)
	if err != nil {
		return nil, err
	}

	userID, _, err := GetCurrentUserIDWithFallback(c)
	if err != nil {
		return nil, err
	}

	// 尝试从RBAC缓存获取用户权限信息
	userPermissions, err := services.RBACCache.GetUserPermissionsForAuth(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("从缓存获取用户权限失败: %w", err)
	}

	// 由于UserPermissionsForAuth没有用户基本信息，需要从数据库获取
	user, err := services.UserRepository.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("从数据库获取用户基本信息失败: %w", err)
	}

	userInfo := &UserInfo{
		AuthenticatedUser: &AuthenticatedUser{
			ID:       user.ID(),
			Username: user.Username().Value(),
			Email:    user.Email().Value(),
			IsActive: user.IsActive(),
		},
		Source:      DataSourceCache,
		LoadedAt:    time.Now(),
		CacheHit:    userPermissions.CacheHit,
		Permissions: userPermissions.Permissions,
		Roles:       userPermissions.Roles,
	}

	// 将用户信息设置到上下文中
	SetUserContext(c, userInfo.AuthenticatedUser, nil)

	return userInfo, nil
}

// getUserInfoFromDatabase 从数据库获取用户信息
func getUserInfoFromDatabase(c *gin.Context, ctx context.Context) (*UserInfo, error) {
	services, err := GetServices(c)
	if err != nil {
		return nil, err
	}

	userID, _, err := GetCurrentUserIDWithFallback(c)
	if err != nil {
		return nil, err
	}

	// 从数据库获取用户信息
	user, err := services.UserRepository.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("从数据库获取用户失败: %w", err)
	}

	userInfo := &UserInfo{
		AuthenticatedUser: &AuthenticatedUser{
			ID:       user.ID(),
			Username: user.Username().Value(),
			Email:    user.Email().Value(),
			IsActive: user.IsActive(),
		},
		Source:   DataSourceDatabase,
		LoadedAt: time.Now(),
		CacheHit: false,
		Roles:    user.Roles(),
	}

	// 尝试获取用户权限（如果RBAC服务可用）
	if services.RBACCache != nil {
		if userPermissions, err := services.RBACCache.GetUserPermissionsForAuth(ctx, userID); err == nil {
			userInfo.Permissions = userPermissions.Permissions
		}
	}

	// 将用户信息设置到上下文中
	SetUserContext(c, userInfo.AuthenticatedUser, nil)

	// 记录数据库访问日志
	if services.Logger != nil {
		services.Logger.Info("从数据库加载用户信息",
			sharedLogging.NewField("user_id", userID),
			sharedLogging.NewField("username", user.Username().Value()),
			sharedLogging.NewField("source", "database"),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	}

	return userInfo, nil
}

// GetUserClaims 从请求上下文中提取JWT声明
// 如果没有找到声明或上下文无效，返回nil和错误
func GetUserClaims(c *gin.Context) (*JWTClaims, error) {
	if claims, exists := c.Get(ClaimsContextKey); exists {
		if jwtClaims, ok := claims.(*JWTClaims); ok && jwtClaims != nil {
			return jwtClaims, nil
		}
		return nil, errors.New("上下文中的声明数据无效")
	}

	return nil, errors.New("上下文中未找到声明")
}

// SetUserContext 在请求上下文中设置用户信息
// 此函数通常由认证中间件调用
func SetUserContext(c *gin.Context, user *AuthenticatedUser, claims *JWTClaims) {
	if user != nil {
		c.Set(UserContextKey, user)
	}

	if claims != nil {
		c.Set(ClaimsContextKey, claims)
	}
}

// GetClientInfo 从请求上下文中提取客户端信息
// 返回包含可用信息的ClientInfo结构体
func GetClientInfo(c *gin.Context) ClientInfo {
	if clientInfo, exists := c.Get(ClientContextKey); exists {
		if info, ok := clientInfo.(ClientInfo); ok {
			return info
		}
	}

	// 如果在上下文中未找到，返回空的ClientInfo
	return ClientInfo{}
}

// SetClientInfo 在请求上下文中设置客户端信息
// 此函数通常由提取客户端信息的中间件调用
func SetClientInfo(c *gin.Context, clientInfo ClientInfo) {
	c.Set(ClientContextKey, clientInfo)
}

// GetSessionInfo 从请求上下文中提取会话信息
// 如果没有找到会话信息，返回nil和错误
func GetSessionInfo(c *gin.Context) (*SessionInfo, error) {
	if sessionInfo, exists := c.Get(SessionContextKey); exists {
		if session, ok := sessionInfo.(*SessionInfo); ok && session != nil {
			return session, nil
		}
		return nil, errors.New("上下文中的会话数据无效")
	}

	return nil, errors.New("上下文中未找到会话信息")
}

// SetSessionInfo 在请求上下文中设置会话信息
// 此函数通常由认证中间件调用
func SetSessionInfo(c *gin.Context, sessionInfo *SessionInfo) {
	if sessionInfo != nil {
		c.Set(SessionContextKey, sessionInfo)
	}
}

// IsUserAuthenticated 检查用户是否在当前上下文中已认证
// 如果在上下文中找到有效的用户信息，返回true
func IsUserAuthenticated(c *gin.Context) bool {
	userID := GetCurrentUserID(c)
	return userID != ""
}

// RequireAuthentication 检查用户是否已认证，如果未认证则返回错误
// 这是一个用于需要认证的处理器的辅助函数
func RequireAuthentication(c *gin.Context) (*AuthenticatedUser, error) {
	user, err := GetCurrentUser(c)
	if err != nil {
		return nil, fmt.Errorf("需要认证: %w", err)
	}

	if user == nil {
		return nil, errors.New("需要认证: 未找到用户")
	}

	if !user.IsActive {
		return nil, errors.New("需要认证: 用户账户未激活")
	}

	return user, nil
}

// GetUserRoles 从上下文中的JWT声明提取用户角色
// 如果没有找到角色或上下文无效，返回空切片
func GetUserRoles(c *gin.Context) []string {
	claims, err := GetUserClaims(c)
	if err != nil || claims == nil {
		return []string{}
	}

	if claims.Roles == nil {
		return []string{}
	}

	return claims.Roles
}

// GetUserPermissions 从上下文中的JWT声明提取用户权限
// 如果没有找到权限或上下文无效，返回空切片
func GetUserPermissions(c *gin.Context) []string {
	claims, err := GetUserClaims(c)
	if err != nil || claims == nil {
		return []string{}
	}

	if claims.Permissions == nil {
		return []string{}
	}

	return claims.Permissions
}

// HasRole 检查当前用户是否具有特定角色
// 如果用户未认证或没有该角色，返回false
func HasRole(c *gin.Context, role string) bool {
	roles := GetUserRoles(c)
	return slices.Contains(roles, role)
}

// HasPermission 检查当前用户是否具有特定权限
// 如果用户未认证或没有该权限，返回false
func HasPermission(c *gin.Context, permission string) bool {
	permissions := GetUserPermissions(c)
	return slices.Contains(permissions, permission)
}

// HasRoleWithFallback 从多个数据源检查用户角色
func HasRoleWithFallback(c *gin.Context, role string) (bool, error) {
	userInfo, err := GetCurrentUserInfo(c)
	if err != nil {
		return false, err
	}

	return slices.Contains(userInfo.Roles, role), nil
}

// HasPermissionWithFallback 从多个数据源检查用户权限
func HasPermissionWithFallback(c *gin.Context, permission string) (bool, error) {
	userInfo, err := GetCurrentUserInfo(c)
	if err != nil {
		return false, err
	}

	return slices.Contains(userInfo.Permissions, permission), nil
}

// HasAnyRole 检查用户是否具有任意一个指定角色
func HasAnyRole(c *gin.Context, roles []string) bool {
	userRoles := GetUserRoles(c)
	for _, role := range roles {
		if slices.Contains(userRoles, role) {
			return true
		}
	}
	return false
}

// HasAllRoles 检查用户是否具有所有指定角色
func HasAllRoles(c *gin.Context, roles []string) bool {
	userRoles := GetUserRoles(c)
	for _, role := range roles {
		if !slices.Contains(userRoles, role) {
			return false
		}
	}
	return true
}

// HasAnyPermission 检查用户是否具有任意一个指定权限
func HasAnyPermission(c *gin.Context, permissions []string) bool {
	userPermissions := GetUserPermissions(c)
	for _, permission := range permissions {
		if slices.Contains(userPermissions, permission) {
			return true
		}
	}
	return false
}

// HasAllPermissions 检查用户是否具有所有指定权限
func HasAllPermissions(c *gin.Context, permissions []string) bool {
	userPermissions := GetUserPermissions(c)
	for _, permission := range permissions {
		if !slices.Contains(userPermissions, permission) {
			return false
		}
	}
	return true
}

// IsTwoFactorCompleted 检查当前用户是否已完成双因子认证
// 如果用户未认证或未完成2FA，返回false
func IsTwoFactorCompleted(c *gin.Context) bool {
	claims, err := GetUserClaims(c)
	if err != nil || claims == nil {
		return false
	}

	return claims.TwoFactorCompleted
}

// IsTOTPEnabled 检查当前用户是否启用了TOTP
// 如果用户未认证或未启用TOTP，返回false
func IsTOTPEnabled(c *gin.Context) bool {
	claims, err := GetUserClaims(c)
	if err != nil || claims == nil {
		return false
	}

	return claims.TOTPEnabled
}

// ClearUserContext 从上下文中移除所有用户相关信息
// 此函数通常在登出时调用
func ClearUserContext(c *gin.Context) {
	c.Set(UserContextKey, nil)
	c.Set(ClaimsContextKey, nil)
	c.Set(SessionContextKey, nil)
	// 注意：我们不清除ClientContextKey，因为客户端信息可能需要用于日志记录
}

// RefreshUserContext 刷新用户上下文信息
// 强制从数据库重新加载用户信息并更新缓存
func RefreshUserContext(c *gin.Context) (*UserInfo, error) {
	ctx := c.Request.Context()
	services, err := GetServices(c)
	if err != nil {
		return nil, err
	}

	userID := GetCurrentUserID(c)
	if userID == "" {
		return nil, errors.New("无法获取当前用户ID")
	}

	// 从数据库重新加载用户信息
	user, err := services.UserRepository.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("刷新用户信息失败: %w", err)
	}

	// 构建新的用户信息
	userInfo := &UserInfo{
		AuthenticatedUser: &AuthenticatedUser{
			ID:       user.ID(),
			Username: user.Username().Value(),
			Email:    user.Email().Value(),
			IsActive: user.IsActive(),
		},
		Source:   DataSourceDatabase,
		LoadedAt: time.Now(),
		CacheHit: false,
		Roles:    user.Roles(),
	}

	// 获取最新的权限信息
	if services.RBACCache != nil {
		// 先清除缓存
		services.RBACCache.InvalidateUserPermissionCache(ctx, userID)

		// 重新获取权限
		if userPermissions, err := services.RBACCache.GetUserPermissionsForAuth(ctx, userID); err == nil {
			userInfo.Permissions = userPermissions.Permissions
		}
	}

	// 更新上下文
	SetUserContext(c, userInfo.AuthenticatedUser, nil)

	// 记录刷新日志
	if services.Logger != nil {
		services.Logger.Info("刷新用户上下文信息",
			sharedLogging.NewField("user_id", userID),
			sharedLogging.NewField("username", user.Username().Value()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	}

	return userInfo, nil
}

// ValidateUserContext 验证当前用户上下文的有效性
func ValidateUserContext(c *gin.Context) error {
	ctx := c.Request.Context()
	services, err := GetServices(c)
	if err != nil {
		return err
	}

	userID := GetCurrentUserID(c)
	if userID == "" {
		return errors.New("用户未认证")
	}

	// 检查用户是否仍然存在且激活
	user, err := services.UserRepository.FindByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("用户验证失败: %w", err)
	}

	if !user.IsActive() {
		return errors.New("用户账户已被禁用")
	}

	return nil
}

// GetUserContextMetadata 获取用户上下文元数据
func GetUserContextMetadata(c *gin.Context) map[string]interface{} {
	metadata := make(map[string]interface{})

	// 基本信息
	if userID := GetCurrentUserID(c); userID != "" {
		metadata["user_id"] = userID
		metadata["authenticated"] = true
	} else {
		metadata["authenticated"] = false
	}

	// JWT信息
	if claims, err := GetUserClaims(c); err == nil {
		metadata["jwt_issued_at"] = time.Unix(claims.IssuedAt, 0)
		metadata["jwt_expires_at"] = time.Unix(claims.ExpiresAt, 0)
		metadata["two_factor_completed"] = claims.TwoFactorCompleted
		metadata["totp_enabled"] = claims.TOTPEnabled
	}

	// 会话信息
	if sessionInfo, err := GetSessionInfo(c); err == nil {
		metadata["session_id"] = sessionInfo.SessionID
		metadata["session_expires_at"] = sessionInfo.ExpiresAt
	}

	// 客户端信息
	clientInfo := GetClientInfo(c)
	if clientInfo.IPAddress != "" {
		metadata["client_ip"] = clientInfo.IPAddress
	}
	if clientInfo.UserAgent != "" {
		metadata["user_agent"] = clientInfo.UserAgent
	}

	// 权限统计
	roles := GetUserRoles(c)
	permissions := GetUserPermissions(c)
	metadata["roles_count"] = len(roles)
	metadata["permissions_count"] = len(permissions)

	return metadata
}

// LogUserActivity 记录用户活动日志
func LogUserActivity(c *gin.Context, activity string, details map[string]interface{}) {
	services, err := GetServices(c)
	if err != nil || services.Logger == nil {
		return
	}

	userID := GetCurrentUserID(c)
	clientInfo := GetClientInfo(c)

	fields := []sharedLogging.Field{
		sharedLogging.NewField("activity", activity),
		sharedLogging.NewField("user_id", userID),
		sharedLogging.NewField("client_ip", clientInfo.IPAddress),
		sharedLogging.NewField("user_agent", clientInfo.UserAgent),
		sharedLogging.NewField("timestamp", time.Now().UTC()),
		sharedLogging.NewField("request_path", c.Request.URL.Path),
		sharedLogging.NewField("request_method", c.Request.Method),
	}

	// 添加详细信息
	for key, value := range details {
		fields = append(fields, sharedLogging.NewField(key, value))
	}

	services.Logger.Info("用户活动", fields...)
}

// RequirePermissions 要求用户具有指定权限的中间件辅助函数
func RequirePermissions(permissions []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !HasAllPermissions(c, permissions) {
			c.JSON(403, gin.H{
				"error":                "权限不足",
				"required_permissions": permissions,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireRoles 要求用户具有指定角色的中间件辅助函数
func RequireRoles(roles []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !HasAllRoles(c, roles) {
			c.JSON(403, gin.H{
				"error":          "角色权限不足",
				"required_roles": roles,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireAnyPermission 要求用户具有任意一个指定权限的中间件辅助函数
func RequireAnyPermission(permissions []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !HasAnyPermission(c, permissions) {
			c.JSON(403, gin.H{
				"error":                "权限不足",
				"required_permissions": permissions,
				"note":                 "需要其中任意一个权限",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireAnyRole 要求用户具有任意一个指定角色的中间件辅助函数
func RequireAnyRole(roles []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !HasAnyRole(c, roles) {
			c.JSON(403, gin.H{
				"error":          "角色权限不足",
				"required_roles": roles,
				"note":           "需要其中任意一个角色",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
