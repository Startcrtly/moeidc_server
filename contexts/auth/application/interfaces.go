package application

import (
	"context"
	"time"

	rbacApp "moeserver/contexts/rbac/application"
)

// RBACPermissionService RBAC权限服务接口（Auth上下文专用）
type RBACPermissionService interface {
	// GetUserPermissionsForAuth 获取用户权限信息用于认证
	GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error)

	// ValidateUserPermission 验证用户权限
	ValidateUserPermission(ctx context.Context, userID, permission string) (*PermissionValidationResult, error)

	// BatchGetUserPermissions 批量获取用户权限（优化性能）
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string]*UserPermissionsForAuth, error)

	// InvalidateUserPermissionCache 缓存管理
	InvalidateUserPermissionCache(ctx context.Context, userID string) error
	RefreshUserPermissionCache(ctx context.Context, userID string) error

	// GetCacheStats 缓存统计
	GetCacheStats(ctx context.Context) (*PermissionCacheStats, error)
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

// UserAuthenticationService 用户认证服务接口
type UserAuthenticationService interface {
	// ValidateCredentials 验证用户凭据
	ValidateCredentials(ctx context.Context, username, password string) (*AuthenticatedUser, error)
}
