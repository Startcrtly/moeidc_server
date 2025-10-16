package infrastructure

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/application"
	rbacApp "moeserver/internal/contexts/rbac/application"
)

// RBACPermissionAdapter RBAC权限服务适配器（防腐层）
type RBACPermissionAdapter struct {
	rbacService rbacApp.RBACApplicationService
}

// NewRBACPermissionAdapter 创建RBAC权限服务适配器
func NewRBACPermissionAdapter(rbacService rbacApp.RBACApplicationService) application.RBACPermissionService {
	return &RBACPermissionAdapter{
		rbacService: rbacService,
	}
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证
func (a *RBACPermissionAdapter) GetUserPermissionsForAuth(ctx context.Context, userID string) (*application.UserPermissionsForAuth, error) {
	if a.rbacService == nil {
		return &application.UserPermissionsForAuth{
			UserID:      userID,
			Roles:       []string{},
			Permissions: []string{},
			LastUpdated: time.Now(),
			CacheHit:    false,
		}, nil
	}

	return a.rbacService.GetUserPermissionsForAuth(ctx, userID)
}

// ValidateUserPermission 验证用户权限
func (a *RBACPermissionAdapter) ValidateUserPermission(ctx context.Context, userID, permission string) (*application.PermissionValidationResult, error) {
	if a.rbacService == nil {
		// 如果RBAC服务未配置，返回无权限（安全默认）
		return &application.PermissionValidationResult{
			UserID:        userID,
			Permission:    permission,
			HasPermission: false,
			GrantedBy:     []string{},
			ValidatedAt:   time.Now(),
			CacheHit:      false,
		}, nil
	}

	return a.rbacService.ValidateUserPermissionForAuth(ctx, userID, permission)
}

// BatchGetUserPermissions 批量获取用户权限（优化性能）
func (a *RBACPermissionAdapter) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string]*application.UserPermissionsForAuth, error) {
	if a.rbacService == nil {
		result := make(map[string]*application.UserPermissionsForAuth)
		for _, userID := range userIDs {
			result[userID] = &application.UserPermissionsForAuth{
				UserID:      userID,
				Roles:       []string{},
				Permissions: []string{},
				LastUpdated: time.Now(),
				CacheHit:    false,
			}
		}
		return result, nil
	}

	// 使用RBAC服务的批量获取方法
	permissions, err := a.rbacService.BatchGetUserPermissions(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to batch get user permissions: %w", err)
	}

	result := make(map[string]*application.UserPermissionsForAuth)
	for userID, perms := range permissions {
		// 获取用户角色信息
		userRoles, err := a.rbacService.GetUserRoles(ctx, userID)
		if err != nil {
			// 如果获取角色失败，只返回权限信息
			result[userID] = &application.UserPermissionsForAuth{
				UserID:      userID,
				Roles:       []string{},
				Permissions: perms,
				LastUpdated: time.Now(),
				CacheHit:    false,
			}
			continue
		}

		// 提取角色名称
		roleNames := make([]string, len(userRoles.RoleAssignments))
		for i, assignment := range userRoles.RoleAssignments {
			roleNames[i] = assignment.RoleName
		}

		result[userID] = &application.UserPermissionsForAuth{
			UserID:      userID,
			Roles:       roleNames,
			Permissions: perms,
			LastUpdated: time.Now(),
			CacheHit:    false,
		}
	}

	return result, nil
}

// InvalidateUserPermissionCache 缓存管理
func (a *RBACPermissionAdapter) InvalidateUserPermissionCache(ctx context.Context, userID string) error {
	if a.rbacService == nil {
		return nil
	}

	return a.rbacService.InvalidateUserPermissionCache(ctx, userID)
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (a *RBACPermissionAdapter) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	if a.rbacService == nil {
		return nil
	}

	// 先使缓存失效
	if err := a.rbacService.InvalidateUserPermissionCache(ctx, userID); err != nil {
		return fmt.Errorf("failed to invalidate user permission cache: %w", err)
	}

	// 重新获取权限以预热缓存
	_, err := a.rbacService.GetUserPermissionsForAuth(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to refresh user permission cache: %w", err)
	}

	return nil
}

// GetCacheStats 缓存统计
func (a *RBACPermissionAdapter) GetCacheStats(ctx context.Context) (*application.PermissionCacheStats, error) {
	if a.rbacService == nil {
		return &application.PermissionCacheStats{
			UserPermissionCount:       0,
			PermissionValidationCount: 0,
			CacheHitRatio:             0,
			TotalRequests:             0,
			CacheHits:                 0,
			LastUpdated:               time.Now(),
			TotalCacheSize:            0,
			UserPermissionsCacheSize:  0,
			RolePermissionsCacheSize:  0,
			UserRolesCacheSize:        0,
			PermissionCheckCacheSize:  0,
			MemoryUsage:               0,
			AverageResponseTime:       0,
			MaxResponseTime:           0,
			MinResponseTime:           0,
			CacheEfficiency:           0,
			InvalidationCount:         0,
		}, nil
	}

	// 获取RBAC服务的缓存统计
	rbacStats, err := a.rbacService.GetCacheStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get RBAC cache stats: %w", err)
	}

	// 转换为Auth上下文的缓存统计格式
	return &application.PermissionCacheStats{
		UserPermissionCount:       rbacStats.UserPermissionCount,
		PermissionValidationCount: rbacStats.RolePermissionCount, // 复用字段
		CacheHitRatio:             0.95,                          // 示例值，实际应该从监控系统获取
		TotalRequests:             1000,                          // 示例值
		CacheHits:                 950,                           // 示例值
		LastUpdated:               rbacStats.LastUpdated,
		TotalCacheSize:            int64(rbacStats.TotalKeys * 1024), // 估算
		UserPermissionsCacheSize:  int64(rbacStats.UserPermissionCount * 512),
		RolePermissionsCacheSize:  int64(rbacStats.RolePermissionCount * 256),
		UserRolesCacheSize:        int64(rbacStats.UserPermissionCount * 128),
		PermissionCheckCacheSize:  int64(rbacStats.BlacklistedTokenCount * 64),
		MemoryUsage:               int64(rbacStats.TotalKeys * 1024),
		AverageResponseTime:       5.0,  // 示例值，单位毫秒
		MaxResponseTime:           50.0, // 示例值
		MinResponseTime:           1.0,  // 示例值
		CacheEfficiency:           0.95, // 示例值
		InvalidationCount:         100,  // 示例值
	}, nil
}

// HasPermission 检查用户是否拥有指定权限（便捷方法）
func (a *RBACPermissionAdapter) HasPermission(ctx context.Context, userID, permission string) (bool, error) {
	if a.rbacService == nil {
		return false, nil
	}

	return a.rbacService.HasPermission(ctx, userID, permission)
}

// HasAnyPermission 检查用户是否拥有任意一个权限（便捷方法）
func (a *RBACPermissionAdapter) HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error) {
	if a.rbacService == nil {
		return false, nil
	}

	return a.rbacService.HasAnyPermission(ctx, userID, permissions)
}

// HasAllPermissions 检查用户是否拥有所有权限（便捷方法）
func (a *RBACPermissionAdapter) HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error) {
	if a.rbacService == nil {
		return false, nil
	}

	return a.rbacService.HasAllPermissions(ctx, userID, permissions)
}

// GetUserPermissions 获取用户权限列表（便捷方法）
func (a *RBACPermissionAdapter) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	if a.rbacService == nil {
		return []string{}, nil
	}

	return a.rbacService.GetUserPermissions(ctx, userID)
}

// ValidateAPIAccess 验证API访问权限（便捷方法）
func (a *RBACPermissionAdapter) ValidateAPIAccess(ctx context.Context, userID, resource, action string) error {
	if a.rbacService == nil {
		return fmt.Errorf("access denied: RBAC service not configured")
	}

	return a.rbacService.ValidateAPIAccess(ctx, userID, resource, action)
}
