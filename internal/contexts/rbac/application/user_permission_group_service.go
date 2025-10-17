package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/rbac/domain"
)

// UserPermissionGroupService 用户权限组服务接口
type UserPermissionGroupService interface {
	// AssignUserToGroup 用户权限组分配
	AssignUserToGroup(ctx context.Context, req *AssignUserToGroupRequest) error
	RemoveUserFromGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error
	BatchAssignUsersToGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error
	BatchRemoveUsersFromGroup(ctx context.Context, req *BatchRemoveUsersFromGroupRequest) error

	// GetUserPermissionGroups 用户权限组查询
	GetUserPermissionGroups(ctx context.Context, userID string) (*GetUserPermissionGroupsResponse, error)
	GetPermissionGroupUsers(ctx context.Context, groupID string) (*GetPermissionGroupUsersResponse, error)
	GetUserPermissionGroupHistory(ctx context.Context, userID string) (*GetUserPermissionGroupHistoryResponse, error)

	// ExtendUserPermissionGroupExpiration 权限组分配管理
	ExtendUserPermissionGroupExpiration(ctx context.Context, req *ExtendUserPermissionGroupExpirationRequest) error
	DeactivateUserPermissionGroup(ctx context.Context, req *DeactivateUserPermissionGroupRequest) error
	ActivateUserPermissionGroup(ctx context.Context, req *ActivateUserPermissionGroupRequest) error

	// ProcessExpiredUserPermissionGroups 过期管理
	ProcessExpiredUserPermissionGroups(ctx context.Context) (*ProcessExpiredUserPermissionGroupsResponse, error)
	GetExpiringUserPermissionGroups(ctx context.Context, within time.Duration) (*GetExpiringUserPermissionGroupsResponse, error)

	// GetUserPermissionGroupStats 统计查询
	GetUserPermissionGroupStats(ctx context.Context) (*UserPermissionGroupStatsResponse, error)
	GetPermissionGroupUsageStats(ctx context.Context) (*PermissionGroupUsageStatsResponse, error)
}

// UserPermissionGroupServiceImpl 用户权限组服务实现
type UserPermissionGroupServiceImpl struct {
	userPermissionGroupRepo domain.UserPermissionGroupRepository
	permissionGroupRepo     domain.PermissionGroupRepository
	cacheRepo               PermissionCacheRepository
	auditLogger             AuditLogger
}

// NewUserPermissionGroupService 创建用户权限组服务实例
func NewUserPermissionGroupService(
	userPermissionGroupRepo domain.UserPermissionGroupRepository,
	permissionGroupRepo domain.PermissionGroupRepository,
	cacheRepo PermissionCacheRepository,
	auditLogger AuditLogger,
) UserPermissionGroupService {
	return &UserPermissionGroupServiceImpl{
		userPermissionGroupRepo: userPermissionGroupRepo,
		permissionGroupRepo:     permissionGroupRepo,
		cacheRepo:               cacheRepo,
		auditLogger:             auditLogger,
	}
}

// ============================================================================
// 用户权限组分配
// ============================================================================

// AssignUserToGroup 分配用户到权限组
func (s *UserPermissionGroupServiceImpl) AssignUserToGroup(ctx context.Context, req *AssignUserToGroupRequest) error {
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

	// 如果存在但已停用，则重新激活
	if existing != nil && !existing.IsActive() {
		existing.Activate()
		if req.ExpiresAt != nil {
			if err := existing.ExtendExpiration(req.ExpiresAt); err != nil {
				return fmt.Errorf("failed to extend expiration: %w", err)
			}
		}

		if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, existing); err != nil {
			return fmt.Errorf("failed to reactivate user permission group assignment: %w", err)
		}
	} else {
		// 创建新的用户权限组分配
		userGroup, err := domain.NewUserPermissionGroup(userID, groupID, assignedBy, req.ExpiresAt)
		if err != nil {
			return fmt.Errorf("failed to create user permission group assignment: %w", err)
		}

		// 保存分配
		if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
			return fmt.Errorf("failed to save user permission group assignment: %w", err)
		}
	}

	// 使用户权限缓存失效
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupAssignment(ctx, req.UserID, req.PermissionGroupID, req.AssignedBy, "user assigned to permission group successfully")

	return nil
}

// RemoveUserFromGroup 从权限组移除用户
func (s *UserPermissionGroupServiceImpl) RemoveUserFromGroup(ctx context.Context, req *RemoveUserFromGroupRequest) error {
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
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupRemoval(ctx, req.UserID, req.PermissionGroupID, req.RemovedBy, "user removed from permission group successfully")

	return nil
}

// BatchAssignUsersToGroup 批量分配用户到权限组
func (s *UserPermissionGroupServiceImpl) BatchAssignUsersToGroup(ctx context.Context, req *BatchAssignUsersToGroupRequest) error {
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
	successfulUserIDs := make([]string, 0, len(req.UserIDs))

	for _, userIDStr := range req.UserIDs {
		userID, err := domain.NewUserIDFromString(userIDStr)
		if err != nil {
			s.auditLogger.LogUserPermissionGroupAssignment(ctx, userIDStr, req.PermissionGroupID, req.AssignedBy, fmt.Sprintf("failed to assign user: invalid user ID: %v", err))
			continue
		}

		// 检查是否已经分配
		existing, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
		if err == nil && existing != nil && existing.IsActive() {
			s.auditLogger.LogUserPermissionGroupAssignment(ctx, userIDStr, req.PermissionGroupID, req.AssignedBy, "user already assigned to permission group")
			continue
		}

		// 如果存在但已停用，则重新激活
		if existing != nil && !existing.IsActive() {
			existing.Activate()
			if req.ExpiresAt != nil {
				if err := existing.ExtendExpiration(req.ExpiresAt); err != nil {
					s.auditLogger.LogUserPermissionGroupAssignment(ctx, userIDStr, req.PermissionGroupID, req.AssignedBy, fmt.Sprintf("failed to extend expiration: %v", err))
					continue
				}
			}
			userGroups = append(userGroups, existing)
		} else {
			userGroup, err := domain.NewUserPermissionGroup(userID, groupID, assignedBy, req.ExpiresAt)
			if err != nil {
				s.auditLogger.LogUserPermissionGroupAssignment(ctx, userIDStr, req.PermissionGroupID, req.AssignedBy, fmt.Sprintf("failed to create assignment: %v", err))
				continue
			}
			userGroups = append(userGroups, userGroup)
		}

		successfulUserIDs = append(successfulUserIDs, userIDStr)
	}

	// 批量保存
	if len(userGroups) > 0 {
		if err := s.userPermissionGroupRepo.SaveUserPermissionGroups(ctx, userGroups); err != nil {
			return fmt.Errorf("failed to save user permission group assignments: %w", err)
		}

		// 使用户权限缓存失效
		for _, userIDStr := range successfulUserIDs {
			if err := s.cacheRepo.InvalidateUserPermissions(ctx, userIDStr); err != nil {
				s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userIDStr, false, err.Error())
			}
		}

		// 记录审计日志
		s.auditLogger.LogBatchUserPermissionGroupAssignment(ctx, successfulUserIDs, req.PermissionGroupID, req.AssignedBy, fmt.Sprintf("batch assigned %d users to permission group", len(userGroups)))
	}

	return nil
}

// BatchRemoveUsersFromGroup 批量从权限组移除用户
func (s *UserPermissionGroupServiceImpl) BatchRemoveUsersFromGroup(ctx context.Context, req *BatchRemoveUsersFromGroupRequest) error {
	// 验证权限组ID
	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	removedBy, err := domain.NewUserIDFromString(req.RemovedBy)
	if err != nil {
		return fmt.Errorf("invalid removed by user ID: %w", err)
	}

	successfulUserIDs := make([]string, 0, len(req.UserIDs))

	for _, userIDStr := range req.UserIDs {
		userID, err := domain.NewUserIDFromString(userIDStr)
		if err != nil {
			s.auditLogger.LogUserPermissionGroupRemoval(ctx, userIDStr, req.PermissionGroupID, req.RemovedBy, fmt.Sprintf("failed to remove user: invalid user ID: %v", err))
			continue
		}

		// 查找用户权限组分配
		userGroup, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
		if err != nil {
			s.auditLogger.LogUserPermissionGroupRemoval(ctx, userIDStr, req.PermissionGroupID, req.RemovedBy, "user permission group assignment not found")
			continue
		}

		// 移除分配
		if err := userGroup.Remove(removedBy); err != nil {
			s.auditLogger.LogUserPermissionGroupRemoval(ctx, userIDStr, req.PermissionGroupID, req.RemovedBy, fmt.Sprintf("failed to remove user: %v", err))
			continue
		}

		// 保存更新
		if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
			s.auditLogger.LogUserPermissionGroupRemoval(ctx, userIDStr, req.PermissionGroupID, req.RemovedBy, fmt.Sprintf("failed to save removal: %v", err))
			continue
		}

		successfulUserIDs = append(successfulUserIDs, userIDStr)
	}

	// 使用户权限缓存失效
	for _, userIDStr := range successfulUserIDs {
		if err := s.cacheRepo.InvalidateUserPermissions(ctx, userIDStr); err != nil {
			s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userIDStr, false, err.Error())
		}
	}

	// 记录审计日志
	if len(successfulUserIDs) > 0 {
		s.auditLogger.LogBatchUserPermissionGroupAssignment(ctx, successfulUserIDs, req.PermissionGroupID, req.RemovedBy, fmt.Sprintf("batch removed %d users from permission group", len(successfulUserIDs)))
	}

	return nil
}

// ============================================================================
// 用户权限组查询
// ============================================================================

// GetUserPermissionGroups 获取用户权限组
func (s *UserPermissionGroupServiceImpl) GetUserPermissionGroups(ctx context.Context, userID string) (*GetUserPermissionGroupsResponse, error) {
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

		groupResponse := &PermissionGroupResponse{
			ID:          group.PermissionGroupID().Value(),
			Name:        group.Name(),
			Description: group.Description(),
			IsActive:    group.IsActive(),
			CreatedAt:   group.CreatedAt(),
			UpdatedAt:   group.UpdatedAt(),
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
func (s *UserPermissionGroupServiceImpl) GetPermissionGroupUsers(ctx context.Context, groupID string) (*GetPermissionGroupUsersResponse, error) {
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

// GetUserPermissionGroupHistory 获取用户权限组历史
func (s *UserPermissionGroupServiceImpl) GetUserPermissionGroupHistory(ctx context.Context, userID string) (*GetUserPermissionGroupHistoryResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户权限组历史
	history, err := s.userPermissionGroupRepo.FindUserPermissionGroupHistory(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user permission group history: %w", err)
	}

	// 转换为响应对象
	historyItems := make([]*UserPermissionGroupHistoryItem, len(history))
	for i, userGroup := range history {
		// 获取权限组信息
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue // 跳过不存在的权限组
		}

		historyItems[i] = &UserPermissionGroupHistoryItem{
			ID:                  userGroup.UserPermissionGroupID().Value(),
			PermissionGroupID:   userGroup.PermissionGroupID().Value(),
			PermissionGroupName: group.Name(),
			AssignedBy:          userGroup.AssignedBy().Value(),
			AssignedAt:          userGroup.AssignedAt(),
			ExpiresAt:           userGroup.ExpiresAt(),
			IsActive:            userGroup.IsActive(),
			IsExpired:           userGroup.IsExpired(),
			IsDeleted:           userGroup.IsDeleted(),
		}
	}

	return &GetUserPermissionGroupHistoryResponse{
		UserID:  userID,
		History: historyItems,
		Total:   len(historyItems),
	}, nil
}

// ============================================================================
// 权限组分配管理
// ============================================================================

// ExtendUserPermissionGroupExpiration 延长用户权限组过期时间
func (s *UserPermissionGroupServiceImpl) ExtendUserPermissionGroupExpiration(ctx context.Context, req *ExtendUserPermissionGroupExpirationRequest) error {
	// 验证用户ID和权限组ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	// 查找用户权限组分配
	userGroup, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
	if err != nil {
		return fmt.Errorf("user permission group assignment not found: %w", err)
	}

	// 延长过期时间
	if err := userGroup.ExtendExpiration(req.NewExpiresAt); err != nil {
		return fmt.Errorf("failed to extend expiration: %w", err)
	}

	// 保存更新
	if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
		return fmt.Errorf("failed to save expiration extension: %w", err)
	}

	// 使用户权限缓存失效
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupAssignment(ctx, req.UserID, req.PermissionGroupID, req.ExtendedBy, "user permission group expiration extended")

	return nil
}

// DeactivateUserPermissionGroup 停用用户权限组
func (s *UserPermissionGroupServiceImpl) DeactivateUserPermissionGroup(ctx context.Context, req *DeactivateUserPermissionGroupRequest) error {
	// 验证用户ID和权限组ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	// 查找用户权限组分配
	userGroup, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
	if err != nil {
		return fmt.Errorf("user permission group assignment not found: %w", err)
	}

	// 停用分配
	userGroup.Deactivate()

	// 保存更新
	if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
		return fmt.Errorf("failed to save deactivation: %w", err)
	}

	// 使用户权限缓存失效
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupRemoval(ctx, req.UserID, req.PermissionGroupID, req.DeactivatedBy, "user permission group deactivated")

	return nil
}

// ActivateUserPermissionGroup 激活用户权限组
func (s *UserPermissionGroupServiceImpl) ActivateUserPermissionGroup(ctx context.Context, req *ActivateUserPermissionGroupRequest) error {
	// 验证用户ID和权限组ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	groupID, err := domain.NewPermissionGroupIDFromString(req.PermissionGroupID)
	if err != nil {
		return fmt.Errorf("invalid permission group ID: %w", err)
	}

	// 查找用户权限组分配
	userGroup, err := s.userPermissionGroupRepo.FindUserPermissionGroupByUserAndGroup(ctx, userID, groupID)
	if err != nil {
		return fmt.Errorf("user permission group assignment not found: %w", err)
	}

	// 激活分配
	userGroup.Activate()

	// 保存更新
	if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
		return fmt.Errorf("failed to save activation: %w", err)
	}

	// 使用户权限缓存失效
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, req.UserID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", req.UserID, false, err.Error())
	}

	// 记录审计日志
	s.auditLogger.LogUserPermissionGroupAssignment(ctx, req.UserID, req.PermissionGroupID, req.ActivatedBy, "user permission group activated")

	return nil
}

// ============================================================================
// 过期管理
// ============================================================================

// ProcessExpiredUserPermissionGroups 处理过期用户权限组
func (s *UserPermissionGroupServiceImpl) ProcessExpiredUserPermissionGroups(ctx context.Context) (*ProcessExpiredUserPermissionGroupsResponse, error) {
	// 查找过期的用户权限组分配
	expiredGroups, err := s.userPermissionGroupRepo.FindExpiredUserPermissionGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to find expired user permission groups: %w", err)
	}

	processedGroups := make([]*ExpiredUserPermissionGroupInfo, 0, len(expiredGroups))
	processedIDs := make([]*domain.UserPermissionGroupID, 0, len(expiredGroups))

	for _, userGroup := range expiredGroups {
		// 标记为过期
		userGroup.MarkAsExpired()

		// 保存更新
		if err := s.userPermissionGroupRepo.SaveUserPermissionGroup(ctx, userGroup); err != nil {
			s.auditLogger.LogUserPermissionGroupRemoval(ctx, userGroup.UserID().Value(), userGroup.PermissionGroupID().Value(), "system", fmt.Sprintf("failed to mark as expired: %v", err))
			continue
		}

		processedGroups = append(processedGroups, &ExpiredUserPermissionGroupInfo{
			UserID:            userGroup.UserID().Value(),
			PermissionGroupID: userGroup.PermissionGroupID().Value(),
			ExpiredAt:         *userGroup.ExpiresAt(),
		})

		processedIDs = append(processedIDs, userGroup.UserPermissionGroupID())

		// 使用户权限缓存失效
		if err := s.cacheRepo.InvalidateUserPermissions(ctx, userGroup.UserID().Value()); err != nil {
			s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userGroup.UserID().Value(), false, err.Error())
		}
	}

	// 批量标记为过期（如果仓储支持）
	if len(processedIDs) > 0 {
		if err := s.userPermissionGroupRepo.MarkUserPermissionGroupsAsExpired(ctx, processedIDs); err != nil {
			s.auditLogger.LogSecurityEvent(ctx, "batch_expire_user_permission_groups", "system", fmt.Sprintf("failed to batch mark as expired: %v", err), "warning")
		}
	}

	return &ProcessExpiredUserPermissionGroupsResponse{
		ProcessedCount: len(processedGroups),
		ExpiredGroups:  processedGroups,
		ProcessedAt:    time.Now(),
	}, nil
}

// GetExpiringUserPermissionGroups 获取即将过期的用户权限组
func (s *UserPermissionGroupServiceImpl) GetExpiringUserPermissionGroups(ctx context.Context, within time.Duration) (*GetExpiringUserPermissionGroupsResponse, error) {
	// 查找即将过期的用户权限组分配
	expiringGroups, err := s.userPermissionGroupRepo.FindExpiringUserPermissionGroups(ctx, within)
	if err != nil {
		return nil, fmt.Errorf("failed to find expiring user permission groups: %w", err)
	}

	// 转换为响应对象
	expiringInfos := make([]*ExpiringUserPermissionGroupInfo, len(expiringGroups))
	for i, userGroup := range expiringGroups {
		// 获取权限组信息
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue
		}

		remainingTime := userGroup.GetRemainingTime()
		if remainingTime == nil {
			continue
		}

		expiringInfos[i] = &ExpiringUserPermissionGroupInfo{
			UserID:              userGroup.UserID().Value(),
			PermissionGroupID:   userGroup.PermissionGroupID().Value(),
			PermissionGroupName: group.Name(),
			ExpiresAt:           *userGroup.ExpiresAt(),
			RemainingTime:       *remainingTime,
		}
	}

	return &GetExpiringUserPermissionGroupsResponse{
		ExpiringGroups: expiringInfos,
		Total:          len(expiringInfos),
		Within:         within.String(),
	}, nil
}

// ============================================================================
// 统计查询
// ============================================================================

// GetUserPermissionGroupStats 获取用户权限组统计
func (s *UserPermissionGroupServiceImpl) GetUserPermissionGroupStats(ctx context.Context) (*UserPermissionGroupStatsResponse, error) {
	// 获取所有权限组
	allGroups, err := s.permissionGroupRepo.FindAllPermissionGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to find all permission groups: %w", err)
	}

	totalAssignments := int64(0)
	activeAssignments := int64(0)
	expiredAssignments := int64(0)
	assignmentsByGroup := make(map[string]int64)
	assignmentsByUser := make(map[string]int64)

	expiringIn24Hours := int64(0)
	expiringIn7Days := int64(0)
	expiringIn30Days := int64(0)
	neverExpires := int64(0)

	// 统计每个权限组的分配情况
	for _, group := range allGroups {
		userGroups, err := s.userPermissionGroupRepo.FindPermissionGroupUsers(ctx, group.PermissionGroupID())
		if err != nil {
			continue
		}

		groupAssignments := int64(0)
		for _, userGroup := range userGroups {
			totalAssignments++
			groupAssignments++

			if userGroup.IsActive() {
				activeAssignments++
			}

			if userGroup.IsExpired() {
				expiredAssignments++
			}

			// 统计用户分配数
			userID := userGroup.UserID().Value()
			assignmentsByUser[userID]++

			// 统计过期情况
			if userGroup.ExpiresAt() == nil {
				neverExpires++
			} else {
				remaining := time.Until(*userGroup.ExpiresAt())
				if remaining <= 24*time.Hour {
					expiringIn24Hours++
				} else if remaining <= 7*24*time.Hour {
					expiringIn7Days++
				} else if remaining <= 30*24*time.Hour {
					expiringIn30Days++
				}
			}
		}

		assignmentsByGroup[group.PermissionGroupID().Value()] = groupAssignments
	}

	return &UserPermissionGroupStatsResponse{
		TotalAssignments:   totalAssignments,
		ActiveAssignments:  activeAssignments,
		ExpiredAssignments: expiredAssignments,
		AssignmentsByGroup: assignmentsByGroup,
		AssignmentsByUser:  assignmentsByUser,
		ExpirationStats: &ExpirationStatsInfo{
			ExpiringIn24Hours: expiringIn24Hours,
			ExpiringIn7Days:   expiringIn7Days,
			ExpiringIn30Days:  expiringIn30Days,
			NeverExpires:      neverExpires,
		},
		LastUpdated: time.Now(),
	}, nil
}

// GetPermissionGroupUsageStats 获取权限组使用统计
func (s *UserPermissionGroupServiceImpl) GetPermissionGroupUsageStats(ctx context.Context) (*PermissionGroupUsageStatsResponse, error) {
	// 获取所有权限组
	allGroups, err := s.permissionGroupRepo.FindAllPermissionGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to find all permission groups: %w", err)
	}

	activeGroups := int64(0)
	groupUsageStats := make([]*PermissionGroupUsageInfo, 0, len(allGroups))
	totalUsers := int64(0)

	// 统计每个权限组的使用情况
	for _, group := range allGroups {
		if group.IsActive() {
			activeGroups++
		}

		userCount, err := s.permissionGroupRepo.CountUsersWithPermissionGroup(ctx, group.PermissionGroupID())
		if err != nil {
			userCount = 0
		}

		// 获取活跃用户数
		userGroups, err := s.userPermissionGroupRepo.FindPermissionGroupUsers(ctx, group.PermissionGroupID())
		if err != nil {
			continue
		}

		activeUserCount := int64(0)
		for _, userGroup := range userGroups {
			if userGroup.IsActive() {
				activeUserCount++
			}
		}

		totalUsers += userCount

		usageInfo := &PermissionGroupUsageInfo{
			PermissionGroupID:   group.PermissionGroupID().Value(),
			PermissionGroupName: group.Name(),
			UserCount:           userCount,
			ActiveUserCount:     activeUserCount,
		}

		groupUsageStats = append(groupUsageStats, usageInfo)
	}

	// 计算使用百分比
	for _, usage := range groupUsageStats {
		if totalUsers > 0 {
			usage.UsagePercentage = float64(usage.UserCount) / float64(totalUsers) * 100
		}
	}

	// 排序获取最多使用和最少使用的权限组
	mostUsedGroups := make([]*PermissionGroupUsageInfo, len(groupUsageStats))
	copy(mostUsedGroups, groupUsageStats)

	leastUsedGroups := make([]*PermissionGroupUsageInfo, len(groupUsageStats))
	copy(leastUsedGroups, groupUsageStats)

	// 简单排序（实际应用中可以使用更高效的排序算法）
	for i := 0; i < len(mostUsedGroups)-1; i++ {
		for j := i + 1; j < len(mostUsedGroups); j++ {
			if mostUsedGroups[i].UserCount < mostUsedGroups[j].UserCount {
				mostUsedGroups[i], mostUsedGroups[j] = mostUsedGroups[j], mostUsedGroups[i]
			}
			if leastUsedGroups[i].UserCount > leastUsedGroups[j].UserCount {
				leastUsedGroups[i], leastUsedGroups[j] = leastUsedGroups[j], leastUsedGroups[i]
			}
		}
	}

	// 取前10个
	if len(mostUsedGroups) > 10 {
		mostUsedGroups = mostUsedGroups[:10]
	}
	if len(leastUsedGroups) > 10 {
		leastUsedGroups = leastUsedGroups[:10]
	}

	return &PermissionGroupUsageStatsResponse{
		TotalGroups:     int64(len(allGroups)),
		ActiveGroups:    activeGroups,
		GroupUsageStats: groupUsageStats,
		MostUsedGroups:  mostUsedGroups,
		LeastUsedGroups: leastUsedGroups,
		LastUpdated:     time.Now(),
	}, nil
}
