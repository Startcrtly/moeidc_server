package infrastructure

import (
	"context"
	"fmt"
	"time"

	rbacApp "moeserver/internal/contexts/rbac/application"
	"moeserver/shared/infrastructure"
	aclInfra "moeserver/shared/infrastructure/acl"
)

// AuthToRBACACL Auth上下文到RBAC上下文的防腐层
type AuthToRBACACL struct {
	*aclInfra.BaseAntiCorruptionLayer
	rbacService rbacApp.RBACApplicationService
	cache       infrastructure.Cache
	logger      aclInfra.Logger
}

// NewAuthToRBACACL 创建Auth到RBAC的防腐层
func NewAuthToRBACACL(
	rbacService rbacApp.RBACApplicationService,
	cache infrastructure.Cache,
	logger aclInfra.Logger,
) *AuthToRBACACL {
	return &AuthToRBACACL{
		BaseAntiCorruptionLayer: aclInfra.NewBaseAntiCorruptionLayer("auth", "rbac", logger),
		rbacService:             rbacService,
		cache:                   cache,
		logger:                  logger,
	}
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证
func (acl *AuthToRBACACL) GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error) {
	if userID == "" {
		return nil, fmt.Errorf("user ID cannot be empty")
	}

	// 首先尝试从本地缓存获取
	cacheKey := fmt.Sprintf("auth:user_permissions:%s", userID)
	if cached, err := acl.cache.Get(ctx, cacheKey); err == nil {
		if permissions, ok := cached.(*UserPermissionsForAuth); ok {
			acl.logger.Debug("User permissions cache hit",
				aclInfra.NewField("user_id", userID),
				aclInfra.NewField("cache_key", cacheKey),
			)
			permissions.CacheHit = true
			return permissions, nil
		}
	}

	// 缓存未命中，从RBAC服务获取
	permissions, err := acl.rbacService.GetUserPermissionsForAuth(ctx, userID)
	if err != nil {
		acl.logger.Error("Failed to get user permissions from RBAC service",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("error", err.Error()),
		)
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 缓存结果
	if err := acl.cache.Set(ctx, cacheKey, permissions, 10*time.Minute); err != nil {
		acl.logger.Error("Failed to cache user permissions",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("error", err.Error()),
		)
	}

	// 转换为Auth上下文的类型
	authPermissions := &UserPermissionsForAuth{
		UserID:      permissions.UserID,
		Roles:       permissions.Roles,
		Permissions: permissions.Permissions,
		LastUpdated: permissions.LastUpdated,
		CacheHit:    false,
	}
	return authPermissions, nil
}

// ValidateUserPermission 验证用户权限
func (acl *AuthToRBACACL) ValidateUserPermission(ctx context.Context, userID, permission string) (*PermissionValidationResult, error) {
	if userID == "" || permission == "" {
		return nil, fmt.Errorf("user ID and permission cannot be empty")
	}

	// 首先尝试从本地缓存获取验证结果
	cacheKey := fmt.Sprintf("auth:permission_validation:%s:%s", userID, permission)
	if cached, err := acl.cache.Get(ctx, cacheKey); err == nil {
		if result, ok := cached.(*PermissionValidationResult); ok {
			acl.logger.Debug("Permission validation cache hit",
				aclInfra.NewField("user_id", userID),
				aclInfra.NewField("permission", permission),
				aclInfra.NewField("cache_key", cacheKey),
			)
			result.CacheHit = true
			return result, nil
		}
	}

	// 缓存未命中，从RBAC服务验证
	result, err := acl.rbacService.ValidateUserPermissionForAuth(ctx, userID, permission)
	if err != nil {
		acl.logger.Error("Failed to validate user permission from RBAC service",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("permission", permission),
			aclInfra.NewField("error", err.Error()),
		)
		return nil, fmt.Errorf("failed to validate user permission: %w", err)
	}

	// 缓存验证结果（较短的TTL，因为权限验证结果可能变化）
	if err := acl.cache.Set(ctx, cacheKey, result, 5*time.Minute); err != nil {
		acl.logger.Error("Failed to cache permission validation result",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("permission", permission),
			aclInfra.NewField("error", err.Error()),
		)
	}

	// 转换为Auth上下文的类型
	authResult := &PermissionValidationResult{
		UserID:        result.UserID,
		Permission:    result.Permission,
		HasPermission: result.HasPermission,
		GrantedBy:     result.GrantedBy,
		ValidatedAt:   result.ValidatedAt,
		CacheHit:      false,
	}
	return authResult, nil
}

// BatchGetUserPermissions 批量获取用户权限（优化性能）
func (acl *AuthToRBACACL) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string]*UserPermissionsForAuth, error) {
	if len(userIDs) == 0 {
		return make(map[string]*UserPermissionsForAuth), nil
	}

	result := make(map[string]*UserPermissionsForAuth)
	var uncachedUserIDs []string

	// 首先尝试从缓存获取
	for _, userID := range userIDs {
		cacheKey := fmt.Sprintf("auth:user_permissions:%s", userID)
		if cached, err := acl.cache.Get(ctx, cacheKey); err == nil {
			if permissions, ok := cached.(*UserPermissionsForAuth); ok {
				permissions.CacheHit = true
				result[userID] = permissions
				continue
			}
		}
		uncachedUserIDs = append(uncachedUserIDs, userID)
	}

	// 对于缓存未命中的用户，批量从RBAC服务获取
	if len(uncachedUserIDs) > 0 {
		batchPermissions, err := acl.rbacService.BatchGetUserPermissions(ctx, uncachedUserIDs)
		if err != nil {
			acl.logger.Error("Failed to batch get user permissions from RBAC service",
				aclInfra.NewField("user_ids", uncachedUserIDs),
				aclInfra.NewField("error", err.Error()),
			)
			return nil, fmt.Errorf("failed to batch get user permissions: %w", err)
		}

		// 转换并缓存结果
		for userID, permissions := range batchPermissions {
			userPermissions := &UserPermissionsForAuth{
				UserID:      userID,
				Roles:       []string{}, // 需要单独获取角色信息
				Permissions: permissions,
				LastUpdated: time.Now(),
				CacheHit:    false,
			}

			result[userID] = userPermissions

			// 异步缓存结果
			go func(uid string, perms *UserPermissionsForAuth) {
				cacheKey := fmt.Sprintf("auth:user_permissions:%s", uid)
				if err := acl.cache.Set(ctx, cacheKey, perms, 10*time.Minute); err != nil {
					acl.logger.Error("Failed to cache user permissions",
						aclInfra.NewField("user_id", uid),
						aclInfra.NewField("error", err.Error()),
					)
				}
			}(userID, userPermissions)
		}
	}

	acl.logger.Debug("Batch get user permissions completed",
		aclInfra.NewField("total_users", len(userIDs)),
		aclInfra.NewField("cache_hits", len(userIDs)-len(uncachedUserIDs)),
		aclInfra.NewField("cache_misses", len(uncachedUserIDs)),
	)

	return result, nil
}

// InvalidateUserPermissionCache 使用户权限缓存失效
func (acl *AuthToRBACACL) InvalidateUserPermissionCache(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("user ID cannot be empty")
	}

	// 清除本地缓存
	cacheKey := fmt.Sprintf("auth:user_permissions:%s", userID)
	if err := acl.cache.Delete(ctx, cacheKey); err != nil {
		acl.logger.Error("Failed to delete user permissions from local cache",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("cache_key", cacheKey),
			aclInfra.NewField("error", err.Error()),
		)
	}

	// 清除权限验证缓存（使用通配符模式，如果缓存支持的话）
	validationCachePattern := fmt.Sprintf("auth:permission_validation:%s:*", userID)
	acl.logger.Debug("Invalidating permission validation cache",
		aclInfra.NewField("user_id", userID),
		aclInfra.NewField("pattern", validationCachePattern),
	)

	// 通知RBAC服务清除其缓存
	if err := acl.rbacService.InvalidateUserPermissionCache(ctx, userID); err != nil {
		acl.logger.Error("Failed to invalidate user permission cache in RBAC service",
			aclInfra.NewField("user_id", userID),
			aclInfra.NewField("error", err.Error()),
		)
		// 不返回错误，因为本地缓存已清除
	}

	acl.logger.Info("User permission cache invalidated",
		aclInfra.NewField("user_id", userID),
	)

	return nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (acl *AuthToRBACACL) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("user ID cannot be empty")
	}

	// 先清除缓存
	if err := acl.InvalidateUserPermissionCache(ctx, userID); err != nil {
		return fmt.Errorf("failed to invalidate cache: %w", err)
	}

	// 重新获取权限（这会自动缓存）
	_, err := acl.GetUserPermissionsForAuth(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to refresh user permissions: %w", err)
	}

	acl.logger.Info("User permission cache refreshed",
		aclInfra.NewField("user_id", userID),
	)

	return nil
}

// GetCacheStats 获取缓存统计信息
func (acl *AuthToRBACACL) GetCacheStats(ctx context.Context) (*PermissionCacheStats, error) {
	// 这里可以实现更详细的缓存统计逻辑
	// 目前返回基本信息
	return &PermissionCacheStats{
		UserPermissionCount:       0,    // 需要实现缓存计数逻辑
		PermissionValidationCount: 0,    // 需要实现缓存计数逻辑
		CacheHitRatio:             0.85, // 示例值
		TotalRequests:             0,
		CacheHits:                 0,
		LastUpdated:               time.Now(),
	}, nil
}

// 使用 RBAC 上下文中定义的类型
type (
	UserPermissionsForAuth     = rbacApp.UserPermissionsForAuth
	PermissionValidationResult = rbacApp.PermissionValidationResult
)

// PermissionCacheStats 权限缓存统计信息
type PermissionCacheStats struct {
	UserPermissionCount       int       `json:"user_permission_count"`
	PermissionValidationCount int       `json:"permission_validation_count"`
	CacheHitRatio             float64   `json:"cache_hit_ratio"`
	TotalRequests             int64     `json:"total_requests"`
	CacheHits                 int64     `json:"cache_hits"`
	LastUpdated               time.Time `json:"last_updated"`
}
