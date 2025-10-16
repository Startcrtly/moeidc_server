package application

import (
	"context"
	"time"
)

// RBACPermissionService RBAC权限服务接口（Auth上下文专用）
type RBACPermissionService interface {
	// 获取用户权限信息用于认证
	GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error)

	// 验证用户权限
	ValidateUserPermission(ctx context.Context, userID, permission string) (*PermissionValidationResult, error)

	// 批量获取用户权限（优化性能）
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string]*UserPermissionsForAuth, error)

	// 缓存管理
	InvalidateUserPermissionCache(ctx context.Context, userID string) error
	RefreshUserPermissionCache(ctx context.Context, userID string) error

	// 缓存统计
	GetCacheStats(ctx context.Context) (*PermissionCacheStats, error)
}

// UserPermissionsForAuth 用户权限信息（Auth上下文专用）
type UserPermissionsForAuth struct {
	UserID      string    `json:"user_id"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	LastUpdated time.Time `json:"last_updated"`
	CacheHit    bool      `json:"cache_hit"`
}

// PermissionValidationResult 权限验证结果
type PermissionValidationResult struct {
	UserID        string    `json:"user_id"`
	Permission    string    `json:"permission"`
	HasPermission bool      `json:"has_permission"`
	GrantedBy     []string  `json:"granted_by"` // 授予权限的角色列表
	ValidatedAt   time.Time `json:"validated_at"`
	CacheHit      bool      `json:"cache_hit"`
}

// PermissionCacheStats 权限缓存统计信息
type PermissionCacheStats struct {
	UserPermissionCount       int       `json:"user_permission_count"`
	PermissionValidationCount int       `json:"permission_validation_count"`
	CacheHitRatio             float64   `json:"cache_hit_ratio"`
	TotalRequests             int64     `json:"total_requests"`
	CacheHits                 int64     `json:"cache_hits"`
	LastUpdated               time.Time `json:"last_updated"`
}
