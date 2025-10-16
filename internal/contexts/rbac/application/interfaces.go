package application

import (
	"context"
	"time"
)

// RBACAuthService RBAC上下文对外提供的认证服务接口
type RBACAuthService interface {
	// 权限验证相关
	HasPermission(ctx context.Context, userID string, permission string) (bool, error)
	HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error)
	HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error)
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	GetUserRoles(ctx context.Context, userID string) ([]string, error)

	// 批量权限查询（优化性能）
	BatchHasPermission(ctx context.Context, userIDs []string, permission string) (map[string]bool, error)
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)

	// 缓存管理
	InvalidateUserPermissionCache(ctx context.Context, userID string) error
	RefreshUserPermissionCache(ctx context.Context, userID string) error

	// 用于认证上下文的专用方法
	GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error)
	ValidateUserPermissionForAuth(ctx context.Context, userID string, permission string) (*PermissionValidationResult, error)
}

// UserPermissionsForAuth 为认证上下文提供的用户权限信息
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

// PermissionCacheService 权限缓存服务接口
type PermissionCacheService interface {
	// 用户权限缓存
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error
	InvalidateUserPermissions(ctx context.Context, userID string) error

	// 批量操作
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)
	BatchSetUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error

	// 权限验证结果缓存
	GetPermissionValidation(ctx context.Context, userID, permission string) (*PermissionValidationResult, error)
	SetPermissionValidation(ctx context.Context, userID, permission string, result *PermissionValidationResult, ttl time.Duration) error

	// 缓存统计和管理
	GetCacheStats(ctx context.Context) (*PermissionCacheStats, error)
	WarmupUserPermissions(ctx context.Context, userIDs []string) error
	ClearUserPermissionCache(ctx context.Context, userID string) error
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

// RoleInfo 角色信息
type RoleInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
}

// RoleService 角色服务接口
type RoleService interface {
	// 角色CRUD操作
	CreateRole(ctx context.Context, req *CreateRoleRequest) (*RoleResponse, error)
	UpdateRole(ctx context.Context, req *UpdateRoleRequest) (*RoleResponse, error)
	DeleteRole(ctx context.Context, roleID string) error
	GetRole(ctx context.Context, roleID string) (*RoleResponse, error)
	ListRoles(ctx context.Context, req *ListRolesRequest) (*ListRolesResponse, error)

	// 角色查询操作
	GetRoleByID(ctx context.Context, roleID string) (*RoleInfo, error)
	GetDefaultRoles(ctx context.Context) ([]*RoleInfo, error)

	// 用户角色操作
	AssignRoleToUser(ctx context.Context, request *AssignRoleRequest) error
	RemoveRoleFromUser(ctx context.Context, userID, roleID, removedBy string) error
	GetUserRoles(ctx context.Context, userID string) ([]*RoleInfo, error)
}
