package application

import (
	"context"
	"fmt"
	"time"
)

// EnhancedRBACService 增强的RBAC服务接口，包含权限组功能
type EnhancedRBACService interface {
	// 继承原有RBAC服务的所有方法
	RBACApplicationService

	// 权限组管理
	CreatePermissionGroup(ctx context.Context, req *CreatePermissionGroupRequest) (*PermissionGroupResponse, error)
	UpdatePermissionGroup(ctx context.Context, req *UpdatePermissionGroupRequest) (*PermissionGroupResponse, error)
	DeletePermissionGroup(ctx context.Context, groupID string) error
	GetPermissionGroup(ctx context.Context, groupID string) (*PermissionGroupResponse, error)
	ListPermissionGroups(ctx context.Context, req *ListPermissionGroupsRequest) (*ListPermissionGroupsResponse, error)

	// 用户权限组分配
	AssignUserToPermissionGroup(ctx context.Context, req *AssignUserToGroupRequest) error
	RemoveUserFromPermissionGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error
	BatchAssignUsersToPermissionGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error

	// 权限继承计算
	GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error)
	GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error)
	GetUserPermissionSources(ctx context.Context, userID string, permission string) (*UserPermissionSourcesResponse, error)

	// 权限组模板
	GetPermissionGroupTemplates(ctx context.Context) (*GetPermissionGroupTemplatesResponse, error)
	CreatePermissionGroupFromTemplate(ctx context.Context, req *CreatePermissionGroupFromTemplateRequest) (*PermissionGroupResponse, error)

	// 缓存管理
	InvalidatePermissionGroupCache(ctx context.Context, groupID string) error
	RefreshUserPermissionCache(ctx context.Context, userID string) error
}

// EnhancedRBACServiceImpl 增强的RBAC服务实现
type EnhancedRBACServiceImpl struct {
	// 嵌入原有的RBAC服务
	*RBACApplicationServiceImpl

	// 权限组相关服务
	permissionGroupService       PermissionGroupService
	userPermissionGroupService   UserPermissionGroupService
	permissionInheritanceService PermissionInheritanceService
}

// NewEnhancedRBACService 创建增强的RBAC服务实例
func NewEnhancedRBACService(
	rbacService *RBACApplicationServiceImpl,
	permissionGroupService PermissionGroupService,
	userPermissionGroupService UserPermissionGroupService,
	permissionInheritanceService PermissionInheritanceService,
) EnhancedRBACService {
	return &EnhancedRBACServiceImpl{
		RBACApplicationServiceImpl:   rbacService,
		permissionGroupService:       permissionGroupService,
		userPermissionGroupService:   userPermissionGroupService,
		permissionInheritanceService: permissionInheritanceService,
	}
}

// ============================================================================
// 权限组管理方法
// ============================================================================

// CreatePermissionGroup 创建权限组
func (s *EnhancedRBACServiceImpl) CreatePermissionGroup(ctx context.Context, req *CreatePermissionGroupRequest) (*PermissionGroupResponse, error) {
	return s.permissionGroupService.CreatePermissionGroup(ctx, req)
}

// UpdatePermissionGroup 更新权限组
func (s *EnhancedRBACServiceImpl) UpdatePermissionGroup(ctx context.Context, req *UpdatePermissionGroupRequest) (*PermissionGroupResponse, error) {
	return s.permissionGroupService.UpdatePermissionGroup(ctx, req)
}

// DeletePermissionGroup 删除权限组
func (s *EnhancedRBACServiceImpl) DeletePermissionGroup(ctx context.Context, groupID string) error {
	return s.permissionGroupService.DeletePermissionGroup(ctx, groupID)
}

// GetPermissionGroup 获取权限组
func (s *EnhancedRBACServiceImpl) GetPermissionGroup(ctx context.Context, groupID string) (*PermissionGroupResponse, error) {
	return s.permissionGroupService.GetPermissionGroup(ctx, groupID)
}

// ListPermissionGroups 列出权限组
func (s *EnhancedRBACServiceImpl) ListPermissionGroups(ctx context.Context, req *ListPermissionGroupsRequest) (*ListPermissionGroupsResponse, error) {
	return s.permissionGroupService.ListPermissionGroups(ctx, req)
}

// ============================================================================
// 用户权限组分配方法
// ============================================================================

// AssignUserToPermissionGroup 分配用户到权限组
func (s *EnhancedRBACServiceImpl) AssignUserToPermissionGroup(ctx context.Context, req *AssignUserToGroupRequest) error {
	err := s.userPermissionGroupService.AssignUserToGroup(ctx, req)
	if err != nil {
		return err
	}

	// 使用户权限缓存失效
	if err := s.InvalidateUserPermissionCache(ctx, req.UserID); err != nil {
		// 记录日志但不返回错误
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_cache", req.UserID, false, err.Error())
	}

	return nil
}

// RemoveUserFromPermissionGroup 从权限组移除用户
func (s *EnhancedRBACServiceImpl) RemoveUserFromPermissionGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error {
	err := s.userPermissionGroupService.RemoveUserFromGroup(ctx, req)
	if err != nil {
		return err
	}

	// 使用户权限缓存失效
	if err := s.InvalidateUserPermissionCache(ctx, req.UserID); err != nil {
		// 记录日志但不返回错误
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_cache", req.UserID, false, err.Error())
	}

	return nil
}

// BatchAssignUsersToPermissionGroup 批量分配用户到权限组
func (s *EnhancedRBACServiceImpl) BatchAssignUsersToPermissionGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error {
	err := s.userPermissionGroupService.BatchAssignUsersToGroup(ctx, req)
	if err != nil {
		return err
	}

	// 批量使用户权限缓存失效
	for _, userID := range req.UserIDs {
		if err := s.InvalidateUserPermissionCache(ctx, userID); err != nil {
			// 记录日志但不返回错误
			s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_cache", userID, false, err.Error())
		}
	}

	return nil
}

// ============================================================================
// 权限继承计算方法（重写原有方法以支持权限组）
// ============================================================================

// GetUserEffectiveRoles 获取用户有效角色（包括权限组继承的）
func (s *EnhancedRBACServiceImpl) GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error) {
	return s.permissionInheritanceService.GetUserEffectiveRoles(ctx, userID)
}

// GetUserEffectivePermissions 获取用户有效权限（包括权限组继承的）
func (s *EnhancedRBACServiceImpl) GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error) {
	return s.permissionInheritanceService.GetUserEffectivePermissions(ctx, userID)
}

// GetUserPermissionSources 获取用户权限来源
func (s *EnhancedRBACServiceImpl) GetUserPermissionSources(ctx context.Context, userID string, permission string) (*UserPermissionSourcesResponse, error) {
	return s.permissionInheritanceService.GetUserPermissionSources(ctx, userID, permission)
}

// ============================================================================
// 重写原有权限验证方法以支持权限组
// ============================================================================

// HasPermission 检查用户是否拥有指定权限（支持权限组继承）
func (s *EnhancedRBACServiceImpl) HasPermission(ctx context.Context, userID string, permission string) (bool, error) {
	// 使用增强的权限计算
	permissions, err := s.GetUserEffectivePermissions(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("failed to get user effective permissions: %w", err)
	}

	for _, perm := range permissions {
		if perm == permission {
			return true, nil
		}
	}

	return false, nil
}

// GetUserPermissions 获取用户权限列表（支持权限组继承）
func (s *EnhancedRBACServiceImpl) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	return s.GetUserEffectivePermissions(ctx, userID)
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证（支持权限组）
func (s *EnhancedRBACServiceImpl) GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error) {
	// 获取用户权限
	permissions, err := s.GetUserEffectivePermissions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user effective permissions: %w", err)
	}

	// 获取用户有效角色
	effectiveRoles, err := s.GetUserEffectiveRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user effective roles: %w", err)
	}

	// 提取角色名称
	roleNames := make([]string, len(effectiveRoles.AllRoles))
	for i, role := range effectiveRoles.AllRoles {
		roleNames[i] = role.Name
	}

	return &UserPermissionsForAuth{
		UserID:      userID,
		Roles:       roleNames,
		Permissions: permissions,
		LastUpdated: time.Now(),
		CacheHit:    false,
	}, nil
}

// ============================================================================
// 权限组模板方法
// ============================================================================

// GetPermissionGroupTemplates 获取权限组模板
func (s *EnhancedRBACServiceImpl) GetPermissionGroupTemplates(ctx context.Context) (*GetPermissionGroupTemplatesResponse, error) {
	return s.permissionGroupService.GetPermissionGroupTemplates(ctx)
}

// CreatePermissionGroupFromTemplate 从模板创建权限组
func (s *EnhancedRBACServiceImpl) CreatePermissionGroupFromTemplate(ctx context.Context, req *CreatePermissionGroupFromTemplateRequest) (*PermissionGroupResponse, error) {
	return s.permissionGroupService.CreatePermissionGroupFromTemplate(ctx, req)
}

// ============================================================================
// 缓存管理方法
// ============================================================================

// InvalidatePermissionGroupCache 使权限组缓存失效
func (s *EnhancedRBACServiceImpl) InvalidatePermissionGroupCache(ctx context.Context, groupID string) error {
	return s.permissionGroupService.InvalidatePermissionGroupCache(ctx, groupID)
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (s *EnhancedRBACServiceImpl) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	return s.permissionInheritanceService.RefreshUserPermissionCache(ctx, userID)
}

// ============================================================================
// 重写缓存预热方法以支持权限组
// ============================================================================

// WarmupPermissionCache 预热权限缓存（支持权限组）
func (s *EnhancedRBACServiceImpl) WarmupPermissionCache(ctx context.Context) error {
	// 调用原有的预热方法
	if err := s.RBACApplicationServiceImpl.WarmupPermissionCache(ctx); err != nil {
		return err
	}

	// 额外预热权限组相关的缓存
	// 这里可以添加权限组特定的预热逻辑

	return nil
}

// ============================================================================
// 统计和监控方法
// ============================================================================

// GetEnhancedCacheStats 获取增强的缓存统计信息
func (s *EnhancedRBACServiceImpl) GetEnhancedCacheStats(ctx context.Context) (*EnhancedCacheStatsResponse, error) {
	// 获取基础缓存统计
	baseStats, err := s.GetCacheStats(ctx)
	if err != nil {
		return nil, err
	}

	// 获取权限组统计
	groupStats, err := s.userPermissionGroupService.GetUserPermissionGroupStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get permission group stats: %w", err)
	}

	return &EnhancedCacheStatsResponse{
		CacheStatsResponse:               *baseStats,
		PermissionGroupAssignments:       groupStats.TotalAssignments,
		ActivePermissionGroupAssignments: groupStats.ActiveAssignments,
		LastUpdated:                      time.Now(),
	}, nil
}

// ValidateUserPermissionIntegrity 验证用户权限完整性
func (s *EnhancedRBACServiceImpl) ValidateUserPermissionIntegrity(ctx context.Context, userID string) (*UserPermissionInheritanceValidationResponse, error) {
	return s.permissionInheritanceService.ValidateUserPermissionInheritance(ctx, userID)
}

// EnhancedCacheStatsResponse 增强的缓存统计响应
type EnhancedCacheStatsResponse struct {
	CacheStatsResponse
	PermissionGroupAssignments       int64     `json:"permission_group_assignments"`
	ActivePermissionGroupAssignments int64     `json:"active_permission_group_assignments"`
	LastUpdated                      time.Time `json:"last_updated"`
}
