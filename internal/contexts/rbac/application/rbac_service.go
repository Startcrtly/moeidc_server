package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/rbac/domain"
)

// RBACApplicationService RBAC应用服务接口
type RBACApplicationService interface {
	// HasPermission 权限验证相关
	HasPermission(ctx context.Context, userID string, permission string) (bool, error)
	HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error)
	HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error)
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	ValidateAPIAccess(ctx context.Context, userID string, resource string, action string) error

	// Auth上下文专用方法
	GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error)
	ValidateUserPermissionForAuth(ctx context.Context, userID string, permission string) (*PermissionValidationResult, error)
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)

	// CreateRole 角色管理相关
	CreateRole(ctx context.Context, req *CreateRoleRequest) (*RoleResponse, error)
	UpdateRole(ctx context.Context, req *UpdateRoleRequest) (*RoleResponse, error)
	DeleteRole(ctx context.Context, roleID string) error
	GetRole(ctx context.Context, roleID string) (*RoleResponse, error)
	ListRoles(ctx context.Context, req *ListRolesRequest) (*ListRolesResponse, error)

	// CreatePermission 权限管理相关
	CreatePermission(ctx context.Context, req *CreatePermissionRequest) (*PermissionResponse, error)
	UpdatePermission(ctx context.Context, req *UpdatePermissionRequest) (*PermissionResponse, error)
	DeletePermission(ctx context.Context, permissionID string) error
	GetPermission(ctx context.Context, permissionID string) (*PermissionResponse, error)
	ListPermissions(ctx context.Context, req *ListPermissionsRequest) (*ListPermissionsResponse, error)

	// AssignRole 用户角色管理相关
	AssignRole(ctx context.Context, req *AssignRoleRequest) error
	RemoveRole(ctx context.Context, req *RemoveRoleRequest) error
	GetUserRoles(ctx context.Context, userID string) (*UserRolesResponse, error)
	GetRoleUsers(ctx context.Context, roleID string) (*RoleUsersResponse, error)

	// InvalidateUserPermissionCache 缓存管理相关
	InvalidateUserPermissionCache(ctx context.Context, userID string) error
	InvalidateRolePermissionCache(ctx context.Context, roleID string) error
	WarmupPermissionCache(ctx context.Context) error
	GetCacheStats(ctx context.Context) (*CacheStatsResponse, error)
}

// RBACApplicationServiceImpl RBAC应用服务实现
type RBACApplicationServiceImpl struct {
	authorizationService AuthorizationService
	roleService          RoleService
	permissionService    PermissionService
	userRoleService      UserRoleService
	rbacRepo             domain.RBACRepository
	cacheRepo            PermissionCacheRepository
	auditLogger          AuditLogger
}

// NewRBACApplicationService 创建RBAC应用服务实例
func NewRBACApplicationService(
	authorizationService AuthorizationService,
	roleService RoleService,
	permissionService PermissionService,
	userRoleService UserRoleService,
	rbacRepo domain.RBACRepository,
	cacheRepo PermissionCacheRepository,
	auditLogger AuditLogger,
) RBACApplicationService {
	return &RBACApplicationServiceImpl{
		authorizationService: authorizationService,
		roleService:          roleService,
		permissionService:    permissionService,
		userRoleService:      userRoleService,
		rbacRepo:             rbacRepo,
		cacheRepo:            cacheRepo,
		auditLogger:          auditLogger,
	}
}

// ============================================================================
// 权限验证相关方法
// ============================================================================

// HasPermission 检查用户是否拥有指定权限
func (s *RBACApplicationServiceImpl) HasPermission(ctx context.Context, userID string, permission string) (bool, error) {
	return s.authorizationService.HasPermission(ctx, userID, permission)
}

// HasAnyPermission 检查用户是否拥有任意一个权限
func (s *RBACApplicationServiceImpl) HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error) {
	return s.authorizationService.HasAnyPermission(ctx, userID, permissions)
}

// HasAllPermissions 检查用户是否拥有所有权限
func (s *RBACApplicationServiceImpl) HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error) {
	return s.authorizationService.HasAllPermissions(ctx, userID, permissions)
}

// GetUserPermissions 获取用户权限列表
func (s *RBACApplicationServiceImpl) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	return s.authorizationService.GetUserPermissions(ctx, userID)
}

// ValidateAPIAccess 验证API访问权限
func (s *RBACApplicationServiceImpl) ValidateAPIAccess(ctx context.Context, userID string, resource string, action string) error {
	return s.authorizationService.ValidateAPIAccess(ctx, userID, resource, action)
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证
func (s *RBACApplicationServiceImpl) GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error) {
	// 获取用户权限
	permissions, err := s.authorizationService.GetUserPermissions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 获取用户角色
	userRoles, err := s.GetUserRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user roles: %w", err)
	}

	// 提取角色名称
	roleNames := make([]string, len(userRoles.RoleAssignments))
	for i, assignment := range userRoles.RoleAssignments {
		roleNames[i] = assignment.RoleName
	}

	return &UserPermissionsForAuth{
		UserID:      userID,
		Roles:       roleNames,
		Permissions: permissions,
		LastUpdated: time.Now(),
		CacheHit:    false,
	}, nil
}

// ValidateUserPermissionForAuth 验证用户权限用于认证
func (s *RBACApplicationServiceImpl) ValidateUserPermissionForAuth(ctx context.Context, userID string, permission string) (*PermissionValidationResult, error) {
	// 检查用户是否拥有权限
	hasPermission, err := s.authorizationService.HasPermission(ctx, userID, permission)
	if err != nil {
		return nil, fmt.Errorf("failed to validate user permission: %w", err)
	}

	// 获取授予权限的角色（简化实现）
	var grantedBy []string
	if hasPermission {
		userRoles, err := s.GetUserRoles(ctx, userID)
		if err == nil {
			for _, assignment := range userRoles.RoleAssignments {
				if assignment.IsActive {
					grantedBy = append(grantedBy, assignment.RoleName)
				}
			}
		}
	}

	return &PermissionValidationResult{
		UserID:        userID,
		Permission:    permission,
		HasPermission: hasPermission,
		GrantedBy:     grantedBy,
		ValidatedAt:   time.Now(),
		CacheHit:      false,
	}, nil
}

// BatchGetUserPermissions 批量获取用户权限
func (s *RBACApplicationServiceImpl) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error) {
	result := make(map[string][]string)

	for _, userID := range userIDs {
		permissions, err := s.authorizationService.GetUserPermissions(ctx, userID)
		if err != nil {
			// 记录错误但继续处理其他用户
			s.auditLogger.LogPermissionCheck(ctx, userID, "", false, fmt.Sprintf("failed to get permissions: %v", err))
			continue
		}
		result[userID] = permissions
	}

	return result, nil
}

// ============================================================================
// 角色管理相关方法
// ============================================================================

// CreateRole 创建角色
func (s *RBACApplicationServiceImpl) CreateRole(ctx context.Context, req *CreateRoleRequest) (*RoleResponse, error) {
	role, err := s.roleService.CreateRole(ctx, req)
	if err != nil {
		return nil, err
	}

	// 创建角色后，预热相关缓存
	go func() {
		s.warmupRolePermissionCache(context.Background(), role.ID)
	}()

	return role, nil
}

// UpdateRole 更新角色
func (s *RBACApplicationServiceImpl) UpdateRole(ctx context.Context, req *UpdateRoleRequest) (*RoleResponse, error) {
	role, err := s.roleService.UpdateRole(ctx, req)
	if err != nil {
		return nil, err
	}

	// 更新角色后，使相关缓存失效
	if err := s.InvalidateRolePermissionCache(ctx, role.ID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_role_cache", role.ID, false, err.Error())
	}

	// 使拥有该角色的用户权限缓存失效
	go func() {
		s.invalidateUsersWithRoleCache(context.Background(), role.ID)
	}()

	return role, nil
}

// DeleteRole 删除角色
func (s *RBACApplicationServiceImpl) DeleteRole(ctx context.Context, roleID string) error {
	// 删除角色前，使相关缓存失效
	if err := s.InvalidateRolePermissionCache(ctx, roleID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_role_cache", roleID, false, err.Error())
	}

	// 使拥有该角色的用户权限缓存失效
	go func() {
		s.invalidateUsersWithRoleCache(context.Background(), roleID)
	}()

	return s.roleService.DeleteRole(ctx, roleID)
}

// GetRole 获取角色
func (s *RBACApplicationServiceImpl) GetRole(ctx context.Context, roleID string) (*RoleResponse, error) {
	return s.roleService.GetRole(ctx, roleID)
}

// ListRoles 列出角色
func (s *RBACApplicationServiceImpl) ListRoles(ctx context.Context, req *ListRolesRequest) (*ListRolesResponse, error) {
	return s.roleService.ListRoles(ctx, req)
}

// ============================================================================
// 权限管理相关方法
// ============================================================================

// CreatePermission 创建权限
func (s *RBACApplicationServiceImpl) CreatePermission(ctx context.Context, req *CreatePermissionRequest) (*PermissionResponse, error) {
	return s.permissionService.CreatePermission(ctx, req)
}

// UpdatePermission 更新权限
func (s *RBACApplicationServiceImpl) UpdatePermission(ctx context.Context, req *UpdatePermissionRequest) (*PermissionResponse, error) {
	permission, err := s.permissionService.UpdatePermission(ctx, req)
	if err != nil {
		return nil, err
	}

	// 更新权限后，使相关角色和用户缓存失效
	go func() {
		s.invalidatePermissionRelatedCache(context.Background(), permission.ID)
	}()

	return permission, nil
}

// DeletePermission 删除权限
func (s *RBACApplicationServiceImpl) DeletePermission(ctx context.Context, permissionID string) error {
	// 删除权限前，使相关缓存失效
	go func() {
		s.invalidatePermissionRelatedCache(context.Background(), permissionID)
	}()

	return s.permissionService.DeletePermission(ctx, permissionID)
}

// GetPermission 获取权限
func (s *RBACApplicationServiceImpl) GetPermission(ctx context.Context, permissionID string) (*PermissionResponse, error) {
	return s.permissionService.GetPermission(ctx, permissionID)
}

// ListPermissions 列出权限
func (s *RBACApplicationServiceImpl) ListPermissions(ctx context.Context, req *ListPermissionsRequest) (*ListPermissionsResponse, error) {
	return s.permissionService.ListPermissions(ctx, req)
}

// ============================================================================
// 用户角色管理相关方法
// ============================================================================

// AssignRole 分配角色给用户
func (s *RBACApplicationServiceImpl) AssignRole(ctx context.Context, req *AssignRoleRequest) error {
	err := s.userRoleService.AssignRole(ctx, req)
	if err != nil {
		return err
	}

	// 分配角色后，使用户权限缓存失效
	if err := s.InvalidateUserPermissionCache(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_cache", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogRoleAssignment(ctx, req.UserID, req.RoleID, req.AssignedBy, "role assigned successfully")

	return nil
}

// RemoveRole 从用户移除角色
func (s *RBACApplicationServiceImpl) RemoveRole(ctx context.Context, req *RemoveRoleRequest) error {
	err := s.userRoleService.RemoveRole(ctx, req)
	if err != nil {
		return err
	}

	// 移除角色后，使用户权限缓存失效
	if err := s.InvalidateUserPermissionCache(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_cache", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogRoleRemoval(ctx, req.UserID, req.RoleID, req.RemovedBy, "role removed successfully")

	return nil
}

// GetUserRoles 获取用户角色
func (s *RBACApplicationServiceImpl) GetUserRoles(ctx context.Context, userID string) (*UserRolesResponse, error) {
	return s.userRoleService.GetUserRoles(ctx, userID)
}

// GetRoleUsers 获取角色用户
func (s *RBACApplicationServiceImpl) GetRoleUsers(ctx context.Context, roleID string) (*RoleUsersResponse, error) {
	return s.userRoleService.GetRoleUsers(ctx, roleID)
}

// ============================================================================
// 缓存管理相关方法
// ============================================================================

// InvalidateUserPermissionCache 使用户权限缓存失效
func (s *RBACApplicationServiceImpl) InvalidateUserPermissionCache(ctx context.Context, userID string) error {
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, userID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userID, false, err.Error())
		return fmt.Errorf("failed to invalidate user permission cache: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userID, true, "cache invalidated successfully")
	return nil
}

// InvalidateRolePermissionCache 使角色权限缓存失效
func (s *RBACApplicationServiceImpl) InvalidateRolePermissionCache(ctx context.Context, roleID string) error {
	if err := s.cacheRepo.InvalidateRolePermissions(ctx, roleID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_role_permissions", roleID, false, err.Error())
		return fmt.Errorf("failed to invalidate role permission cache: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "invalidate_role_permissions", roleID, true, "cache invalidated successfully")
	return nil
}

// WarmupPermissionCache 预热权限缓存
func (s *RBACApplicationServiceImpl) WarmupPermissionCache(ctx context.Context) error {
	// 获取活跃用户和常用角色进行预热
	activeUsers, err := s.rbacRepo.GetActiveUsers(ctx, 100) // 获取前100个活跃用户
	if err != nil {
		return fmt.Errorf("failed to get active users for warmup: %w", err)
	}

	commonRoles, err := s.rbacRepo.GetCommonRoles(ctx, 20) // 获取前20个常用角色
	if err != nil {
		return fmt.Errorf("failed to get common roles for warmup: %w", err)
	}

	// 预热用户权限缓存
	userPermissions := make(map[string][]string)
	for _, userRole := range activeUsers {
		permissions, err := s.rbacRepo.FindUserPermissionCodes(ctx, userRole.UserID())
		if err != nil {
			continue // 跳过错误的用户
		}
		userPermissions[userRole.UserID().Value()] = permissions
	}

	if err := s.cacheRepo.WarmupUserPermissions(ctx, userPermissions, 15*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "warmup_user_permissions", "batch", false, err.Error())
		return fmt.Errorf("failed to warmup user permissions: %w", err)
	}

	// 预热角色权限缓存
	rolePermissions := make(map[string][]string)
	for _, role := range commonRoles {
		permissions, err := s.rbacRepo.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			continue // 跳过错误的角色
		}

		permissionCodes := make([]string, len(permissions))
		for i, perm := range permissions {
			permissionCodes[i] = perm.Code().Value()
		}
		rolePermissions[role.RoleID().Value()] = permissionCodes
	}

	if err := s.cacheRepo.WarmupRolePermissions(ctx, rolePermissions, 30*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "warmup_role_permissions", "batch", false, err.Error())
		return fmt.Errorf("failed to warmup role permissions: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "warmup_permissions", "all", true,
		fmt.Sprintf("warmed up %d users and %d roles", len(userPermissions), len(rolePermissions)))

	return nil
}

// GetCacheStats 获取缓存统计信息
func (s *RBACApplicationServiceImpl) GetCacheStats(ctx context.Context) (*CacheStatsResponse, error) {
	stats, err := s.cacheRepo.GetCacheStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get cache stats: %w", err)
	}

	return &CacheStatsResponse{
		UserPermissionCount:   stats.UserPermissionCount,
		RolePermissionCount:   stats.RolePermissionCount,
		BlacklistedTokenCount: stats.BlacklistedTokenCount,
		TotalKeys:             stats.TotalKeys,
		LastUpdated:           time.Now(),
	}, nil
}

// ============================================================================
// 私有辅助方法
// ============================================================================

// warmupRolePermissionCache 预热角色权限缓存
func (s *RBACApplicationServiceImpl) warmupRolePermissionCache(ctx context.Context, roleID string) {
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return
	}

	permissions, err := s.rbacRepo.FindRolePermissions(ctx, id)
	if err != nil {
		return
	}

	permissionCodes := make([]string, len(permissions))
	for i, perm := range permissions {
		permissionCodes[i] = perm.Code().Value()
	}

	if err := s.cacheRepo.SetRolePermissions(ctx, roleID, permissionCodes, 30*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "warmup_role_permissions", roleID, false, err.Error())
	} else {
		s.auditLogger.LogCacheOperation(ctx, "warmup_role_permissions", roleID, true, "cache warmed up successfully")
	}
}

// invalidateUsersWithRoleCache 使拥有指定角色的用户权限缓存失效
func (s *RBACApplicationServiceImpl) invalidateUsersWithRoleCache(ctx context.Context, roleID string) {
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return
	}

	userRoles, err := s.rbacRepo.FindRoleUsers(ctx, id)
	if err != nil {
		return
	}

	for _, userRole := range userRoles {
		if err := s.cacheRepo.InvalidateUserPermissions(ctx, userRole.UserID().Value()); err != nil {
			s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userRole.UserID().Value(), false, err.Error())
		}
	}
}

// invalidatePermissionRelatedCache 使权限相关的缓存失效
func (s *RBACApplicationServiceImpl) invalidatePermissionRelatedCache(ctx context.Context, permissionID string) {
	// 这里可以实现更复杂的逻辑，比如找到所有拥有该权限的角色和用户
	// 为了简化，我们清空所有权限相关缓存
	if err := s.cacheRepo.ClearAllPermissionCache(ctx); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "clear_all_permission_cache", permissionID, false, err.Error())
	} else {
		s.auditLogger.LogCacheOperation(ctx, "clear_all_permission_cache", permissionID, true, "all permission cache cleared")
	}
}

// CacheStatsResponse 缓存统计响应
type CacheStatsResponse struct {
	UserPermissionCount   int       `json:"user_permission_count"`
	RolePermissionCount   int       `json:"role_permission_count"`
	BlacklistedTokenCount int       `json:"blacklisted_token_count"`
	TotalKeys             int       `json:"total_keys"`
	LastUpdated           time.Time `json:"last_updated"`
}
