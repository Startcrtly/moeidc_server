package application

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/domain"
)

// PermissionGroupService 权限组服务接口
type PermissionGroupService interface {
	// CreatePermissionGroup 权限组CRUD操作
	CreatePermissionGroup(ctx context.Context, req *CreatePermissionGroupRequest) (*PermissionGroupResponse, error)
	UpdatePermissionGroup(ctx context.Context, req *UpdatePermissionGroupRequest) (*PermissionGroupResponse, error)
	DeletePermissionGroup(ctx context.Context, groupID string) error
	GetPermissionGroup(ctx context.Context, groupID string) (*PermissionGroupResponse, error)
	ListPermissionGroups(ctx context.Context, req *ListPermissionGroupsRequest) (*ListPermissionGroupsResponse, error)

	// ActivatePermissionGroup 权限组状态管理
	ActivatePermissionGroup(ctx context.Context, groupID string) error
	DeactivatePermissionGroup(ctx context.Context, groupID string) error

	// AssignUserToGroup 用户权限组分配
	AssignUserToGroup(ctx context.Context, req *AssignUserToGroupRequest) error
	RemoveUserFromGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error
	BatchAssignUsersToGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error

	// GetUserPermissionGroups 用户权限组查询
	GetUserPermissionGroups(ctx context.Context, userID string) (*GetUserPermissionGroupsResponse, error)
	GetPermissionGroupUsers(ctx context.Context, groupID string) (*GetPermissionGroupUsersResponse, error)

	// GetUserEffectiveRoles 权限继承计算
	GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error)
	GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error)

	// GetPermissionGroupHierarchy 权限组层级管理
	GetPermissionGroupHierarchy(ctx context.Context, groupID string) (*PermissionGroupHierarchyResponse, error)
	ValidatePermissionGroupHierarchy(ctx context.Context, req *ValidatePermissionGroupHierarchyRequest) (*ValidatePermissionGroupHierarchyResponse, error)

	// GetPermissionGroupTemplates 权限组模板
	GetPermissionGroupTemplates(ctx context.Context) (*GetPermissionGroupTemplatesResponse, error)
	CreatePermissionGroupFromTemplate(ctx context.Context, req *CreatePermissionGroupFromTemplateRequest) (*PermissionGroupResponse, error)

	// InvalidatePermissionGroupCache 缓存管理
	InvalidatePermissionGroupCache(ctx context.Context, groupID string) error
	InvalidateUserPermissionGroupCache(ctx context.Context, userID string) error
}

// PermissionGroupServiceImpl 权限组服务实现
type PermissionGroupServiceImpl struct {
	permissionGroupRepo     domain.PermissionGroupRepository
	userPermissionGroupRepo domain.UserPermissionGroupRepository
	roleRepo                domain.RoleRepository
	rbacQueryService        domain.RBACQueryService
	cacheRepo               PermissionCacheRepository
	auditLogger             AuditLogger
}

// NewPermissionGroupService 创建权限组服务实例
func NewPermissionGroupService(
	permissionGroupRepo domain.PermissionGroupRepository,
	userPermissionGroupRepo domain.UserPermissionGroupRepository,
	roleRepo domain.RoleRepository,
	rbacQueryService domain.RBACQueryService,
	cacheRepo PermissionCacheRepository,
	auditLogger AuditLogger,
) PermissionGroupService {
	return &PermissionGroupServiceImpl{
		permissionGroupRepo:     permissionGroupRepo,
		userPermissionGroupRepo: userPermissionGroupRepo,
		roleRepo:                roleRepo,
		rbacQueryService:        rbacQueryService,
		cacheRepo:               cacheRepo,
		auditLogger:             auditLogger,
	}
}

// ============================================================================
// 权限组CRUD操作
// ============================================================================

// CreatePermissionGroup 创建权限组
func (s *PermissionGroupServiceImpl) CreatePermissionGroup(ctx context.Context, req *CreatePermissionGroupRequest) (*PermissionGroupResponse, error) {
	// 验证父权限组
	var parentID *domain.PermissionGroupID
	if req.ParentID != nil {
		var err error
		parentID, err = domain.NewPermissionGroupIDFromString(*req.ParentID)
		if err != nil {
			return nil, fmt.Errorf("invalid parent ID: %w", err)
		}

		// 检查父权限组是否存在
		_, err = s.permissionGroupRepo.FindPermissionGroupByID(ctx, parentID)
		if err != nil {
			return nil, fmt.Errorf("parent permission group not found: %w", err)
		}
	}

	// 检查权限组名称是否已存在
	existingGroup, err := s.permissionGroupRepo.FindPermissionGroupByName(ctx, req.Name)
	if err == nil && existingGroup != nil {
		return nil, fmt.Errorf("permission group with name '%s' already exists", req.Name)
	}

	// 创建权限组
	group, err := domain.NewPermissionGroup(req.Name, req.Description, parentID)
	if err != nil {
		return nil, fmt.Errorf("failed to create permission group: %w", err)
	}

	// 添加角色到权限组
	for _, roleIDStr := range req.RoleIDs {
		roleID, err := domain.NewRoleIDFromString(roleIDStr)
		if err != nil {
			return nil, fmt.Errorf("invalid role ID %s: %w", roleIDStr, err)
		}

		// 验证角色是否存在
		_, err = s.roleRepo.FindRoleByID(ctx, roleID)
		if err != nil {
			return nil, fmt.Errorf("role %s not found: %w", roleIDStr, err)
		}

		if err := group.AddRole(roleID); err != nil {
			return nil, fmt.Errorf("failed to add role %s to group: %w", roleIDStr, err)
		}
	}

	// 保存权限组
	if err := s.permissionGroupRepo.SavePermissionGroup(ctx, group); err != nil {
		return nil, fmt.Errorf("failed to save permission group: %w", err)
	}

	// 记录审计日志
	s.auditLogger.LogPermissionGroupCreation(ctx, group.PermissionGroupID().Value(), req.CreatedBy, "permission group created successfully")

	// 转换为响应对象
	return s.convertToPermissionGroupResponse(ctx, group)
}

// UpdatePermissionGroup 更新权限组
func (s *PermissionGroupServiceImpl) UpdatePermissionGroup(ctx context.Context, req *UpdatePermissionGroupRequest) (*PermissionGroupResponse, error) {
	// 获取权限组
	groupID, err := domain.NewPermissionGroupIDFromString(req.ID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission group ID: %w", err)
	}

	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("permission group not found: %w", err)
	}

	// 验证父权限组
	var parentID *domain.PermissionGroupID
	if req.ParentID != nil {
		parentID, err = domain.NewPermissionGroupIDFromString(*req.ParentID)
		if err != nil {
			return nil, fmt.Errorf("invalid parent ID: %w", err)
		}

		// 检查循环引用
		hasCircular, err := s.permissionGroupRepo.CheckCircularReference(ctx, groupID, parentID)
		if err != nil {
			return nil, fmt.Errorf("failed to check circular reference: %w", err)
		}
		if hasCircular {
			return nil, fmt.Errorf("setting parent would create circular reference")
		}
	}

	// 更新权限组信息
	if err := group.UpdateName(req.Name); err != nil {
		return nil, fmt.Errorf("failed to update name: %w", err)
	}

	group.UpdateDescription(req.Description)

	if err := group.SetParent(parentID); err != nil {
		return nil, fmt.Errorf("failed to set parent: %w", err)
	}

	// 保存更新
	if err := s.permissionGroupRepo.SavePermissionGroup(ctx, group); err != nil {
		return nil, fmt.Errorf("failed to save permission group: %w", err)
	}

	// 使相关缓存失效
	if err := s.InvalidatePermissionGroupCache(ctx, req.ID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_permission_group_cache", req.ID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogPermissionGroupUpdate(ctx, req.ID, req.UpdatedBy, "permission group updated successfully")

	// 转换为响应对象
	return s.convertToPermissionGroupResponse(ctx, group)
}

// DeletePermissionGroup 删除权限组
func (s *PermissionGroupServiceImpl) DeletePermissionGroup(ctx context.Context, groupID string) error {
	// 获取权限组
	id, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, id)
	if err != nil {
		return fmt.Errorf("permission group not found: %w", err)
	}

	// 检查是否可以删除
	if !group.CanBeDeleted() {
		return fmt.Errorf("permission group is active and cannot be deleted")
	}

	// 检查是否有用户使用该权限组
	inUse, err := s.permissionGroupRepo.IsPermissionGroupInUse(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to check if permission group is in use: %w", err)
	}
	if inUse {
		return fmt.Errorf("permission group is in use and cannot be deleted")
	}

	// 删除权限组
	if err := s.permissionGroupRepo.DeletePermissionGroup(ctx, id); err != nil {
		return fmt.Errorf("failed to delete permission group: %w", err)
	}

	// 使相关缓存失效
	if err := s.InvalidatePermissionGroupCache(ctx, groupID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_permission_group_cache", groupID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogPermissionGroupDeletion(ctx, groupID, "", "permission group deleted successfully")

	return nil
}

// GetPermissionGroup 获取权限组
func (s *PermissionGroupServiceImpl) GetPermissionGroup(ctx context.Context, groupID string) (*PermissionGroupResponse, error) {
	id, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission group ID: %w", err)
	}

	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("permission group not found: %w", err)
	}

	return s.convertToPermissionGroupResponse(ctx, group)
}

// ListPermissionGroups 列出权限组
func (s *PermissionGroupServiceImpl) ListPermissionGroups(ctx context.Context, req *ListPermissionGroupsRequest) (*ListPermissionGroupsResponse, error) {
	// 设置默认值
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	var groups []*domain.PermissionGroup
	var total int64
	var err error

	// 根据查询条件获取权限组
	if req.Search != "" {
		groups, err = s.permissionGroupRepo.FindPermissionGroupsByNamePattern(ctx, req.Search)
		if err != nil {
			return nil, fmt.Errorf("failed to search permission groups: %w", err)
		}
		total = int64(len(groups))
	} else if req.ParentID != nil {
		parentID, err := domain.NewPermissionGroupIDFromString(*req.ParentID)
		if err != nil {
			return nil, fmt.Errorf("invalid parent ID: %w", err)
		}
		groups, err = s.permissionGroupRepo.FindChildPermissionGroups(ctx, parentID)
		if err != nil {
			return nil, fmt.Errorf("failed to find child permission groups: %w", err)
		}
		total = int64(len(groups))
	} else {
		if req.IsActive != nil && *req.IsActive {
			groups, err = s.permissionGroupRepo.FindActivePermissionGroups(ctx)
		} else {
			groups, err = s.permissionGroupRepo.FindAllPermissionGroups(ctx)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to find permission groups: %w", err)
		}
		total = int64(len(groups))
	}

	// 分页处理
	start := (req.Page - 1) * req.PageSize
	end := start + req.PageSize
	if start >= len(groups) {
		groups = []*domain.PermissionGroup{}
	} else {
		if end > len(groups) {
			end = len(groups)
		}
		groups = groups[start:end]
	}

	// 转换为响应对象
	responses := make([]*PermissionGroupResponse, len(groups))
	for i, group := range groups {
		responses[i], err = s.convertToPermissionGroupResponse(ctx, group)
		if err != nil {
			return nil, fmt.Errorf("failed to convert permission group: %w", err)
		}
	}

	totalPages := int(total) / req.PageSize
	if int(total)%req.PageSize > 0 {
		totalPages++
	}

	return &ListPermissionGroupsResponse{
		PermissionGroups: responses,
		Total:            total,
		Page:             req.Page,
		PageSize:         req.PageSize,
		TotalPages:       totalPages,
	}, nil
}

// ============================================================================
// 权限组状态管理
// ============================================================================

// ActivatePermissionGroup 激活权限组
func (s *PermissionGroupServiceImpl) ActivatePermissionGroup(ctx context.Context, groupID string) error {
	id, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, id)
	if err != nil {
		return fmt.Errorf("permission group not found: %w", err)
	}

	group.Activate()

	if err := s.permissionGroupRepo.SavePermissionGroup(ctx, group); err != nil {
		return fmt.Errorf("failed to save permission group: %w", err)
	}

	// 使相关缓存失效
	if err := s.InvalidatePermissionGroupCache(ctx, groupID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_permission_group_cache", groupID, false, err.Error())
	}

	return nil
}

// DeactivatePermissionGroup 停用权限组
func (s *PermissionGroupServiceImpl) DeactivatePermissionGroup(ctx context.Context, groupID string) error {
	id, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, id)
	if err != nil {
		return fmt.Errorf("permission group not found: %w", err)
	}

	group.Deactivate()

	if err := s.permissionGroupRepo.SavePermissionGroup(ctx, group); err != nil {
		return fmt.Errorf("failed to save permission group: %w", err)
	}

	// 使相关缓存失效
	if err := s.InvalidatePermissionGroupCache(ctx, groupID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_permission_group_cache", groupID, false, err.Error())
	}

	return nil
}

// ============================================================================
// 私有辅助方法
// ============================================================================

// convertToPermissionGroupResponse 转换为权限组响应对象
func (s *PermissionGroupServiceImpl) convertToPermissionGroupResponse(ctx context.Context, group *domain.PermissionGroup) (*PermissionGroupResponse, error) {
	response := &PermissionGroupResponse{
		ID:          group.PermissionGroupID().Value(),
		Name:        group.Name(),
		Description: group.Description(),
		IsActive:    group.IsActive(),
		CreatedAt:   group.CreatedAt(),
		UpdatedAt:   group.UpdatedAt(),
	}

	// 设置父权限组ID
	if group.ParentID() != nil {
		parentID := group.ParentID().Value()
		response.ParentID = &parentID
	}

	// 获取角色信息
	roles := make([]*RoleResponse, 0, len(group.Roles()))
	for _, roleID := range group.Roles() {
		role, err := s.roleRepo.FindRoleByID(ctx, roleID)
		if err != nil {
			continue // 跳过不存在的角色
		}

		roleResponse := &RoleResponse{
			ID:          role.RoleID().Value(),
			Name:        role.Name(),
			Description: role.Description(),
			IsActive:    role.IsActive(),
		}
		roles = append(roles, roleResponse)
	}
	response.Roles = roles

	// 获取用户数量
	userCount, err := s.permissionGroupRepo.CountUsersWithPermissionGroup(ctx, group.PermissionGroupID())
	if err == nil {
		response.UserCount = userCount
	}

	return response, nil
}

// InvalidatePermissionGroupCache 使权限组缓存失效
func (s *PermissionGroupServiceImpl) InvalidatePermissionGroupCache(ctx context.Context, groupID string) error {
	// 这里可以实现权限组相关的缓存失效逻辑
	// 暂时使用通用的权限缓存失效
	if err := s.cacheRepo.ClearAllPermissionCache(ctx); err != nil {
		return fmt.Errorf("failed to invalidate permission group cache: %w", err)
	}
	return nil
}

// InvalidateUserPermissionGroupCache 使用户权限组缓存失效
func (s *PermissionGroupServiceImpl) InvalidateUserPermissionGroupCache(ctx context.Context, userID string) error {
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, userID); err != nil {
		return fmt.Errorf("failed to invalidate user permission group cache: %w", err)
	}
	return nil
}

// ============================================================================
// 用户权限组分配
// ============================================================================

// AssignUserToGroup 分配用户到权限组
func (s *PermissionGroupServiceImpl) AssignUserToGroup(ctx context.Context, req *AssignUserToGroupRequest) error {
	// 验证用户ID和权限组ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	assignedBy, err := domain.NewUserIDFromString(req.AssignedBy)
	if err != nil {
		return fmt.Errorf("invalid assigned by user ID: %w", err)
	}

	// 检查权限组是否存在且激活
	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, groupID)
	if err != nil {
		return fmt.Errorf("permission group not found: %w", err)
	}
	if !group.IsActive() {
		return fmt.Errorf("permission group is not active")
	}

	// 检查是否已经分配
	existing, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
	if err == nil && existing != nil && existing.IsActive() {
		return fmt.Errorf("user is already assigned to this permission group")
	}

	// 创建用户权限组分配
	userGroup, err := domain.NewUserPermissionGroup(userID, groupID, assignedBy, req.ExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to create user permission group assignment: %w", err)
	}

	// 保存分配
	if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
		return fmt.Errorf("failed to save user permission group assignment: %w", err)
	}

	// 使用户权限缓存失效
	if err := s.InvalidateUserPermissionGroupCache(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_group_cache", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupAssignment(ctx, req.UserID, req.PermissionGroupID, req.AssignedBy, "user assigned to permission group successfully")

	return nil
}

// RemoveUserFromGroup 从权限组移除用户
func (s *PermissionGroupServiceImpl) RemoveUserFromGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error {
	// 验证用户ID和权限组ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	removedBy, err := domain.NewUserIDFromString(req.RemovedBy)
	if err != nil {
		return fmt.Errorf("invalid removed by user ID: %w", err)
	}

	// 查找用户权限组分配
	userGroup, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
	if err != nil {
		return fmt.Errorf("user permission group assignment not found: %w", err)
	}

	// 移除分配
	if err := userGroup.Remove(removedBy); err != nil {
		return fmt.Errorf("failed to remove user from permission group: %w", err)
	}

	// 保存更新
	if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
		return fmt.Errorf("failed to save user permission group removal: %w", err)
	}

	// 使用户权限缓存失效
	if err := s.InvalidateUserPermissionGroupCache(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_group_cache", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupRemoval(ctx, req.UserID, req.PermissionGroupID, req.RemovedBy, "user removed from permission group successfully")

	return nil
}

// BatchAssignUsersToGroup 批量分配用户到权限组
func (s *PermissionGroupServiceImpl) BatchAssignUsersToGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error {
	// 验证权限组ID
	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	assignedBy, err := domain.NewUserIDFromString(req.AssignedBy)
	if err != nil {
		return fmt.Errorf("invalid assigned by user ID: %w", err)
	}

	// 检查权限组是否存在且激活
	group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, groupID)
	if err != nil {
		return fmt.Errorf("permission group not found: %w", err)
	}
	if !group.IsActive() {
		return fmt.Errorf("permission group is not active")
	}

	// 批量创建用户权限组分配
	userGroups := make([]*domain.UserPermissionGroup, 0, len(req.UserIDs))
	for _, userIDStr := range req.UserIDs {
		userID, err := domain.NewUserIDFromString(userIDStr)
		if err != nil {
			return fmt.Errorf("invalid user ID %s: %w", userIDStr, err)
		}

		// 检查是否已经分配
		existing, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
		if err == nil && existing != nil && existing.IsActive() {
			continue // 跳过已分配的用户
		}

		userGroup, err := domain.NewUserPermissionGroup(userID, groupID, assignedBy, req.ExpiresAt)
		if err != nil {
			return fmt.Errorf("failed to create user permission group assignment for user %s: %w", userIDStr, err)
		}

		userGroups = append(userGroups, userGroup)
	}

	// 批量保存
	if len(userGroups) > 0 {
		if err := s.userPermissionGroupRepo.SaveUserPermissionGroups(ctx, userGroups); err != nil {
			return fmt.Errorf("failed to save user permission group assignments: %w", err)
		}

		// 使用户权限缓存失效
		for _, userIDStr := range req.UserIDs {
			if err := s.InvalidateUserPermissionGroupCache(ctx, userIDStr); err != nil {
				s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permission_group_cache", userIDStr, false, err.Error())
			}
		}

		// 记录审计日志
		s.auditLogger.LogBatchUserPermissionGroupAssignment(ctx, req.UserIDs, req.PermissionGroupID, req.AssignedBy, fmt.Sprintf("batch assigned %d users to permission group", len(userGroups)))
	}

	return nil
}

// ============================================================================
// 用户权限组查询
// ============================================================================

// GetUserPermissionGroups 获取用户权限组
func (s *PermissionGroupServiceImpl) GetUserPermissionGroups(ctx context.Context, userID string) (*GetUserPermissionGroupsResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户的权限组分配
	userGroups, err := s.userPermissionGroupRepo.FindActiveUserPermissionGroups(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user permission groups: %w", err)
	}

	// 转换为响应对象
	responses := make([]*UserPermissionGroupResponse, len(userGroups))
	for i, userGroup := range userGroups {
		// 获取权限组信息
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue // 跳过不存在的权限组
		}

		groupResponse, err := s.convertToPermissionGroupResponse(ctx, group)
		if err != nil {
			continue // 跳过转换失败的权限组
		}

		assignment := &UserPermissionGroupAssignment{
			ID:         userGroup.UserPermissionGroupID().Value(),
			UserID:     userGroup.UserID().Value(),
			AssignedBy: userGroup.AssignedBy().Value(),
			AssignedAt: userGroup.AssignedAt(),
			ExpiresAt:  userGroup.ExpiresAt(),
			IsActive:   userGroup.IsActive(),
			IsExpired:  userGroup.IsExpired(),
		}

		responses[i] = &UserPermissionGroupResponse{
			ID:              assignment,
			PermissionGroup: groupResponse,
		}
	}

	return &GetUserPermissionGroupsResponse{
		UserID:           userID,
		PermissionGroups: responses,
		Total:            len(responses),
	}, nil
}

// GetPermissionGroupUsers 获取权限组用户
func (s *PermissionGroupServiceImpl) GetPermissionGroupUsers(ctx context.Context, groupID string) (*GetPermissionGroupUsersResponse, error) {
	groupIDObj, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission group ID: %w", err)
	}

	// 获取权限组的用户分配
	userGroups, err := s.userPermissionGroupRepo.FindPermissionGroupUsers(ctx, groupIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find permission group users: %w", err)
	}

	// 转换为响应对象
	users := make([]*PermissionGroupUserAssignment, len(userGroups))
	for i, userGroup := range userGroups {
		users[i] = &PermissionGroupUserAssignment{
			UserID:     userGroup.UserID().Value(),
			AssignedBy: userGroup.AssignedBy().Value(),
			AssignedAt: userGroup.AssignedAt(),
			ExpiresAt:  userGroup.ExpiresAt(),
			IsActive:   userGroup.IsActive(),
			IsExpired:  userGroup.IsExpired(),
		}
	}

	return &GetPermissionGroupUsersResponse{
		PermissionGroupID: groupID,
		Users:             users,
		Total:             len(users),
	}, nil
}

// ============================================================================
// 权限继承计算
// ============================================================================

// GetUserEffectiveRoles 获取用户有效角色
func (s *PermissionGroupServiceImpl) GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户直接分配的角色
	directUserRoles, err := s.rbacQueryService.GetUserActiveRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to get user direct roles: %w", err)
	}

	// 获取用户通过权限组继承的角色
	inheritedRoles, err := s.getUserInheritedRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to get user inherited roles: %w", err)
	}

	// 合并所有角色（去重）
	allRolesMap := make(map[string]*domain.Role)

	// 添加直接角色
	directRoleInfos := make([]*RoleAssignmentInfo, len(directUserRoles))
	for i, role := range directUserRoles {
		allRolesMap[role.RoleID().Value()] = role
		directRoleInfos[i] = &RoleAssignmentInfo{
			Role: &RoleResponse{
				ID:          role.RoleID().Value(),
				Name:        role.Name(),
				Description: role.Description(),
				IsActive:    role.IsActive(),
			},
			IsActive: role.IsActive(),
		}
	}

	// 添加继承角色
	for _, inheritedRole := range inheritedRoles {
		if _, exists := allRolesMap[inheritedRole.Role.ID]; !exists {
			// 这里需要从角色ID获取完整的角色对象
			roleID, _ := domain.NewRoleIDFromString(inheritedRole.Role.ID)
			role, err := s.roleRepo.FindRoleByID(ctx, roleID)
			if err == nil {
				allRolesMap[role.RoleID().Value()] = role
			}
		}
	}

	// 转换所有角色为响应对象
	allRoles := make([]*RoleResponse, 0, len(allRolesMap))
	for _, role := range allRolesMap {
		allRoles = append(allRoles, &RoleResponse{
			ID:          role.RoleID().Value(),
			Name:        role.Name(),
			Description: role.Description(),
			IsActive:    role.IsActive(),
		})
	}

	return &GetUserEffectiveRolesResponse{
		UserID:         userID,
		DirectRoles:    directRoleInfos,
		InheritedRoles: inheritedRoles,
		AllRoles:       allRoles,
		Total:          len(allRoles),
	}, nil
}

// GetUserEffectivePermissions 获取用户有效权限
func (s *PermissionGroupServiceImpl) GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 使用RBAC查询服务获取用户的所有权限（包括继承的）
	permissions, err := s.rbacQueryService.GetUserPermissionCodes(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to get user effective permissions: %w", err)
	}

	return permissions, nil
}

// getUserInheritedRoles 获取用户通过权限组继承的角色
func (s *PermissionGroupServiceImpl) getUserInheritedRoles(ctx context.Context, userID *domain.UserID) ([]*InheritedRoleInfo, error) {
	// 获取用户的权限组
	userGroups, err := s.userPermissionGroupRepo.FindActiveUserPermissionGroups(ctx, userID)
	if err != nil {
		return nil, err
	}

	var inheritedRoles []*InheritedRoleInfo
	for _, userGroup := range userGroups {
		// 获取权限组信息
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue
		}

		groupResponse, err := s.convertToPermissionGroupResponse(ctx, group)
		if err != nil {
			continue
		}

		// 获取权限组中的角色
		for _, roleID := range group.Roles() {
			role, err := s.roleRepo.FindRoleByID(ctx, roleID)
			if err != nil {
				continue
			}

			inheritedRole := &InheritedRoleInfo{
				Role: &RoleResponse{
					ID:          role.RoleID().Value(),
					Name:        role.Name(),
					Description: role.Description(),
					IsActive:    role.IsActive(),
				},
				PermissionGroup: groupResponse,
				AssignedBy:      userGroup.AssignedBy().Value(),
				AssignedAt:      userGroup.AssignedAt(),
				ExpiresAt:       userGroup.ExpiresAt(),
				IsActive:        userGroup.IsActive(),
				IsExpired:       userGroup.IsExpired(),
			}

			inheritedRoles = append(inheritedRoles, inheritedRole)
		}
	}

	return inheritedRoles, nil
}

// ============================================================================
// 权限组层级管理
// ============================================================================

// GetPermissionGroupHierarchy 获取权限组层级
func (s *PermissionGroupServiceImpl) GetPermissionGroupHierarchy(ctx context.Context, groupID string) (*PermissionGroupHierarchyResponse, error) {
	id, err := domain.NewPermissionGroupIDFromString(groupID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission group ID: %w", err)
	}

	// 获取权限组层级
	hierarchy, err := s.permissionGroupRepo.FindPermissionGroupHierarchy(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get permission group hierarchy: %w", err)
	}

	if len(hierarchy) == 0 {
		return nil, fmt.Errorf("permission group not found")
	}

	// 构建层级响应
	root, err := s.convertToPermissionGroupResponse(ctx, hierarchy[0])
	if err != nil {
		return nil, fmt.Errorf("failed to convert root permission group: %w", err)
	}

	return &PermissionGroupHierarchyResponse{
		Root:     root,
		MaxDepth: len(hierarchy),
	}, nil
}

// ValidatePermissionGroupHierarchy 验证权限组层级
func (s *PermissionGroupServiceImpl) ValidatePermissionGroupHierarchy(ctx context.Context, req *ValidatePermissionGroupHierarchyRequest) (*ValidatePermissionGroupHierarchyResponse, error) {
	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return &ValidatePermissionGroupHierarchyResponse{
			IsValid:      false,
			ErrorMessage: "invalid permission group ID",
		}, nil
	}

	var parentID *domain.PermissionGroupID
	if req.ParentID != nil {
		parentID, err = domain.NewPermissionGroupIDFromString(*req.ParentID)
		if err != nil {
			return &ValidatePermissionGroupHierarchyResponse{
				IsValid:      false,
				ErrorMessage: "invalid parent ID",
			}, nil
		}
	}

	// 检查循环引用
	hasCircular, err := s.permissionGroupRepo.CheckCircularReference(ctx, groupID, parentID)
	if err != nil {
		return &ValidatePermissionGroupHierarchyResponse{
			IsValid:      false,
			ErrorMessage: "failed to check circular reference",
		}, nil
	}

	if hasCircular {
		return &ValidatePermissionGroupHierarchyResponse{
			IsValid:        false,
			HasCircularRef: true,
			ErrorMessage:   "setting parent would create circular reference",
		}, nil
	}

	return &ValidatePermissionGroupHierarchyResponse{
		IsValid: true,
	}, nil
}

// ============================================================================
// 权限组模板
// ============================================================================

// GetPermissionGroupTemplates 获取权限组模板
func (s *PermissionGroupServiceImpl) GetPermissionGroupTemplates(ctx context.Context) (*GetPermissionGroupTemplatesResponse, error) {
	// 预定义的权限组模板
	templates := []*PermissionGroupTemplate{
		{
			Name:        "普通用户组",
			Description: "包含基础用户权限的权限组",
			RoleNames:   []string{"user", "basic_user"},
		},
		{
			Name:        "管理员组",
			Description: "包含管理员权限的权限组",
			RoleNames:   []string{"admin", "user_manager", "content_manager"},
		},
		{
			Name:        "审核员组",
			Description: "包含审核权限的权限组",
			RoleNames:   []string{"moderator", "content_reviewer"},
		},
		{
			Name:        "超级管理员组",
			Description: "包含所有权限的权限组",
			RoleNames:   []string{"super_admin", "admin", "user_manager", "content_manager"},
		},
	}

	return &GetPermissionGroupTemplatesResponse{
		Templates: templates,
	}, nil
}

// CreatePermissionGroupFromTemplate 从模板创建权限组
func (s *PermissionGroupServiceImpl) CreatePermissionGroupFromTemplate(ctx context.Context, req *CreatePermissionGroupFromTemplateRequest) (*PermissionGroupResponse, error) {
	// 获取模板
	templates, err := s.GetPermissionGroupTemplates(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get templates: %w", err)
	}

	var template *PermissionGroupTemplate
	for _, t := range templates.Templates {
		if t.Name == req.TemplateName {
			template = t
			break
		}
	}

	if template == nil {
		return nil, fmt.Errorf("template '%s' not found", req.TemplateName)
	}

	// 查找角色ID
	var roleIDs []string
	for _, roleName := range template.RoleNames {
		role, err := s.roleRepo.FindRoleByName(ctx, roleName)
		if err != nil {
			continue // 跳过不存在的角色
		}
		roleIDs = append(roleIDs, role.RoleID().Value())
	}

	// 创建权限组请求
	createReq := &CreatePermissionGroupRequest{
		Name:        req.Name,
		Description: req.Description,
		ParentID:    req.ParentID,
		RoleIDs:     roleIDs,
		CreatedBy:   req.CreatedBy,
	}

	return s.CreatePermissionGroup(ctx, createReq)
}
