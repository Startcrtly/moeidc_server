package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/rbac/domain"
)

// PermissionInheritanceService 权限继承服务接口
type PermissionInheritanceService interface {
	// GetUserEffectiveRoles 获取用户有效角色（包括继承的）
	GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error)
	
	// GetUserEffectivePermissions 获取用户有效权限（包括继承的）
	GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error)
	
	// GetUserPermissionSources 获取用户权限来源
	GetUserPermissionSources(ctx context.Context, userID string, permission string) (*UserPermissionSourcesResponse, error)
	
	// RefreshUserPermissionCache 刷新用户权限缓存
	RefreshUserPermissionCache(ctx context.Context, userID string) error
	
	// ValidateUserPermissionInheritance 验证用户权限继承
	ValidateUserPermissionInheritance(ctx context.Context, userID string) (*UserPermissionInheritanceValidationResponse, error)
}

// PermissionInheritanceServiceImpl 权限继承服务实现
type PermissionInheritanceServiceImpl struct {
	userRoleRepo            domain.UserRoleRepository
	userPermissionGroupRepo domain.UserPermissionGroupRepository
	permissionGroupRepo     domain.PermissionGroupRepository
	roleRepo                domain.RoleRepository
	rbacQueryService        domain.RBACQueryService
	cacheRepo               PermissionCacheRepository
	auditLogger             AuditLogger
}

// NewPermissionInheritanceService 创建权限继承服务实例
func NewPermissionInheritanceService(
	userRoleRepo domain.UserRoleRepository,
	userPermissionGroupRepo domain.UserPermissionGroupRepository,
	permissionGroupRepo domain.PermissionGroupRepository,
	roleRepo domain.RoleRepository,
	rbacQueryService domain.RBACQueryService,
	cacheRepo PermissionCacheRepository,
	auditLogger AuditLogger,
) PermissionInheritanceService {
	return &PermissionInheritanceServiceImpl{
		userRoleRepo:            userRoleRepo,
		userPermissionGroupRepo: userPermissionGroupRepo,
		permissionGroupRepo:     permissionGroupRepo,
		roleRepo:                roleRepo,
		rbacQueryService:        rbacQueryService,
		cacheRepo:               cacheRepo,
		auditLogger:             auditLogger,
	}
}

// ============================================================================
// 权限继承计算
// ============================================================================

// GetUserEffectiveRoles 获取用户有效角色（包括继承的）
func (s *PermissionInheritanceServiceImpl) GetUserEffectiveRoles(ctx context.Context, userID string) (*GetUserEffectiveRolesResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户直接分配的角色
	directRoles, err := s.getUserDirectRoles(ctx, userIDObj)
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
	for _, roleInfo := range directRoles {
		allRolesMap[roleInfo.Role.ID] = nil // 这里需要从角色ID获取完整的角色对象
	}

	// 添加继承角色
	for _, inheritedRole := range inheritedRoles {
		if _, exists := allRolesMap[inheritedRole.Role.ID]; !exists {
			allRolesMap[inheritedRole.Role.ID] = nil
		}
	}

	// 获取完整的角色对象
	allRoles := make([]*RoleResponse, 0, len(allRolesMap))
	for roleIDStr := range allRolesMap {
		roleID, err := domain.NewRoleIDFromString(roleIDStr)
		if err != nil {
			continue
		}
		
		role, err := s.roleRepo.FindRoleByID(ctx, roleID)
		if err != nil {
			continue
		}

		allRoles = append(allRoles, &RoleResponse{
			ID:          role.RoleID().Value(),
			Name:        role.Name(),
			Description: role.Description(),
			IsActive:    role.IsActive(),
		})
	}

	return &GetUserEffectiveRolesResponse{
		UserID:         userID,
		DirectRoles:    directRoles,
		InheritedRoles: inheritedRoles,
		AllRoles:       allRoles,
		Total:          len(allRoles),
	}, nil
}

// GetUserEffectivePermissions 获取用户有效权限（包括继承的）
func (s *PermissionInheritanceServiceImpl) GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 先尝试从缓存获取
	cachedPermissions, err := s.cacheRepo.GetUserPermissions(ctx, userID)
	if err == nil && len(cachedPermissions) > 0 {
		return cachedPermissions, nil
	}

	// 获取用户直接角色的权限
	directPermissions, err := s.getUserDirectPermissions(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to get user direct permissions: %w", err)
	}

	// 获取用户通过权限组继承的权限
	inheritedPermissions, err := s.getUserInheritedPermissions(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to get user inherited permissions: %w", err)
	}

	// 合并权限（去重）
	permissionSet := make(map[string]bool)
	for _, permission := range directPermissions {
		permissionSet[permission] = true
	}
	for _, permission := range inheritedPermissions {
		permissionSet[permission] = true
	}

	// 转换为切片
	allPermissions := make([]string, 0, len(permissionSet))
	for permission := range permissionSet {
		allPermissions = append(allPermissions, permission)
	}

	// 缓存结果
	if err := s.cacheRepo.SetUserPermissions(ctx, userID, allPermissions, 15*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "set_user_permissions", userID, false, err.Error())
	}

	return allPermissions, nil
}

// GetUserPermissionSources 获取用户权限来源
func (s *PermissionInheritanceServiceImpl) GetUserPermissionSources(ctx context.Context, userID string, permission string) (*UserPermissionSourcesResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	sources := &UserPermissionSourcesResponse{
		UserID:     userID,
		Permission: permission,
		Sources:    make([]*PermissionSource, 0),
	}

	// 检查直接角色中的权限
	directRoles, err := s.userRoleRepo.FindActiveUserRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user direct roles: %w", err)
	}

	for _, userRole := range directRoles {
		role, err := s.roleRepo.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			continue
		}

		// 检查角色是否包含该权限
		rolePermissions, err := s.roleRepo.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			continue
		}

		for _, perm := range rolePermissions {
			if perm.Code().Value() == permission {
				sources.Sources = append(sources.Sources, &PermissionSource{
					Type:        "direct_role",
					SourceID:    role.RoleID().Value(),
					SourceName:  role.Name(),
					AssignedBy:  userRole.AssignedBy().Value(),
					AssignedAt:  userRole.AssignedAt(),
					ExpiresAt:   userRole.ExpiresAt(),
					IsActive:    userRole.IsActive(),
				})
				break
			}
		}
	}

	// 检查权限组中的权限
	userGroups, err := s.userPermissionGroupRepo.FindActiveUserPermissionGroups(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user permission groups: %w", err)
	}

	for _, userGroup := range userGroups {
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue
		}

		// 检查权限组中的角色是否包含该权限
		for _, roleID := range group.Roles() {
			role, err := s.roleRepo.FindRoleByID(ctx, roleID)
			if err != nil {
				continue
			}

			rolePermissions, err := s.roleRepo.FindRolePermissions(ctx, role.RoleID())
			if err != nil {
				continue
			}

			for _, perm := range rolePermissions {
				if perm.Code().Value() == permission {
					sources.Sources = append(sources.Sources, &PermissionSource{
						Type:              "permission_group",
						SourceID:          group.PermissionGroupID().Value(),
						SourceName:        group.Name(),
						RoleID:            role.RoleID().Value(),
						RoleName:          role.Name(),
						AssignedBy:        userGroup.AssignedBy().Value(),
						AssignedAt:        userGroup.AssignedAt(),
						ExpiresAt:         userGroup.ExpiresAt(),
						IsActive:          userGroup.IsActive(),
					})
					break
				}
			}
		}
	}

	sources.Total = len(sources.Sources)
	sources.HasPermission = len(sources.Sources) > 0

	return sources, nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (s *PermissionInheritanceServiceImpl) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	// 使现有缓存失效
	if err := s.cacheRepo.InvalidateUserPermissions(ctx, userID); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "invalidate_user_permissions", userID, false, err.Error())
	}

	// 重新计算权限
	permissions, err := s.GetUserEffectivePermissions(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to refresh user permission cache: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "refresh_user_permissions", userID, true, fmt.Sprintf("refreshed %d permissions", len(permissions)))

	return nil
}

// ValidateUserPermissionInheritance 验证用户权限继承
func (s *PermissionInheritanceServiceImpl) ValidateUserPermissionInheritance(ctx context.Context, userID string) (*UserPermissionInheritanceValidationResponse, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	validation := &UserPermissionInheritanceValidationResponse{
		UserID:    userID,
		IsValid:   true,
		Issues:    make([]*PermissionInheritanceIssue, 0),
		Summary:   &PermissionInheritanceSummary{},
	}

	// 验证直接角色分配
	directRoles, err := s.userRoleRepo.FindUserRoles(ctx, userIDObj)
	if err != nil {
		validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
			Type:        "error",
			Description: fmt.Sprintf("Failed to load direct roles: %v", err),
			Severity:    "high",
		})
		validation.IsValid = false
	} else {
		activeDirectRoles := 0
		expiredDirectRoles := 0
		
		for _, userRole := range directRoles {
			if userRole.IsActive() {
				activeDirectRoles++
			} else if userRole.IsExpired() {
				expiredDirectRoles++
				validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
					Type:        "warning",
					Description: fmt.Sprintf("Direct role assignment expired: %s", userRole.RoleID().Value()),
					Severity:    "medium",
				})
			}
		}
		
		validation.Summary.DirectRoles = activeDirectRoles
		validation.Summary.ExpiredDirectRoles = expiredDirectRoles
	}

	// 验证权限组分配
	userGroups, err := s.userPermissionGroupRepo.FindUserPermissionGroups(ctx, userIDObj)
	if err != nil {
		validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
			Type:        "error",
			Description: fmt.Sprintf("Failed to load permission groups: %v", err),
			Severity:    "high",
		})
		validation.IsValid = false
	} else {
		activeGroups := 0
		expiredGroups := 0
		inheritedRoles := 0
		
		for _, userGroup := range userGroups {
			if userGroup.IsActive() {
				activeGroups++
				
				// 计算继承的角色数量
				group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
				if err != nil {
					validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
						Type:        "warning",
						Description: fmt.Sprintf("Permission group not found: %s", userGroup.PermissionGroupID().Value()),
						Severity:    "medium",
					})
				} else {
					inheritedRoles += len(group.Roles())
				}
			} else if userGroup.IsExpired() {
				expiredGroups++
				validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
					Type:        "warning",
					Description: fmt.Sprintf("Permission group assignment expired: %s", userGroup.PermissionGroupID().Value()),
					Severity:    "medium",
				})
			}
		}
		
		validation.Summary.PermissionGroups = activeGroups
		validation.Summary.ExpiredPermissionGroups = expiredGroups
		validation.Summary.InheritedRoles = inheritedRoles
	}

	// 计算总权限数
	totalPermissions, err := s.GetUserEffectivePermissions(ctx, userID)
	if err != nil {
		validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
			Type:        "error",
			Description: fmt.Sprintf("Failed to calculate effective permissions: %v", err),
			Severity:    "high",
		})
		validation.IsValid = false
	} else {
		validation.Summary.TotalPermissions = len(totalPermissions)
	}

	// 检查是否有权限冲突或重复
	if validation.Summary.DirectRoles > 0 && validation.Summary.InheritedRoles > 0 {
		validation.Issues = append(validation.Issues, &PermissionInheritanceIssue{
			Type:        "info",
			Description: "User has both direct role assignments and inherited roles from permission groups",
			Severity:    "low",
		})
	}

	validation.ValidatedAt = time.Now()
	validation.IsValid = validation.IsValid && len(validation.Issues) == 0

	return validation, nil
}

// ============================================================================
// 私有辅助方法
// ============================================================================

// getUserDirectRoles 获取用户直接分配的角色
func (s *PermissionInheritanceServiceImpl) getUserDirectRoles(ctx context.Context, userID *domain.UserID) ([]*RoleAssignmentInfo, error) {
	userRoles, err := s.userRoleRepo.FindActiveUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}

	directRoles := make([]*RoleAssignmentInfo, len(userRoles))
	for i, userRole := range userRoles {
		role, err := s.roleRepo.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			continue
		}

		directRoles[i] = &RoleAssignmentInfo{
			Role: &RoleResponse{
				ID:          role.RoleID().Value(),
				Name:        role.Name(),
				Description: role.Description(),
				IsActive:    role.IsActive(),
			},
			AssignedBy: userRole.AssignedBy().Value(),
			AssignedAt: userRole.AssignedAt(),
			ExpiresAt:  userRole.ExpiresAt(),
			IsActive:   userRole.IsActive(),
			IsExpired:  userRole.IsExpired(),
		}
	}

	return directRoles, nil
}

// getUserInheritedRoles 获取用户通过权限组继承的角色
func (s *PermissionInheritanceServiceImpl) getUserInheritedRoles(ctx context.Context, userID *domain.UserID) ([]*InheritedRoleInfo, error) {
	userGroups, err := s.userPermissionGroupRepo.FindActiveUserPermissionGroups(ctx, userID)
	if err != nil {
		return nil, err
	}

	var inheritedRoles []*InheritedRoleInfo
	for _, userGroup := range userGroups {
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue
		}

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
				PermissionGroup: &PermissionGroupResponse{
					ID:          group.PermissionGroupID().Value(),
					Name:        group.Name(),
					Description: group.Description(),
					IsActive:    group.IsActive(),
				},
				AssignedBy: userGroup.AssignedBy().Value(),
				AssignedAt: userGroup.AssignedAt(),
				ExpiresAt:  userGroup.ExpiresAt(),
				IsActive:   userGroup.IsActive(),
				IsExpired:  userGroup.IsExpired(),
			}

			inheritedRoles = append(inheritedRoles, inheritedRole)
		}
	}

	return inheritedRoles, nil
}

// getUserDirectPermissions 获取用户直接角色的权限
func (s *PermissionInheritanceServiceImpl) getUserDirectPermissions(ctx context.Context, userID *domain.UserID) ([]string, error) {
	userRoles, err := s.userRoleRepo.FindActiveUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}

	permissionSet := make(map[string]bool)
	for _, userRole := range userRoles {
		rolePermissions, err := s.roleRepo.FindRolePermissions(ctx, userRole.RoleID())
		if err != nil {
			continue
		}

		for _, permission := range rolePermissions {
			permissionSet[permission.Code().Value()] = true
		}
	}

	permissions := make([]string, 0, len(permissionSet))
	for permission := range permissionSet {
		permissions = append(permissions, permission)
	}

	return permissions, nil
}

// getUserInheritedPermissions 获取用户通过权限组继承的权限
func (s *PermissionInheritanceServiceImpl) getUserInheritedPermissions(ctx context.Context, userID *domain.UserID) ([]string, error) {
	userGroups, err := s.userPermissionGroupRepo.FindActiveUserPermissionGroups(ctx, userID)
	if err != nil {
		return nil, err
	}

	permissionSet := make(map[string]bool)
	for _, userGroup := range userGroups {
		group, err := s.permissionGroupRepo.FindPermissionGroupByID(ctx, userGroup.PermissionGroupID())
		if err != nil {
			continue
		}

		for _, roleID := range group.Roles() {
			rolePermissions, err := s.roleRepo.FindRolePermissions(ctx, roleID)
			if err != nil {
				continue
			}

			for _, permission := range rolePermissions {
				permissionSet[permission.Code().Value()] = true
			}
		}
	}

	permissions := make([]string, 0, len(permissionSet))
	for permission := range permissionSet {
		permissions = append(permissions, permission)
	}

	return permissions, nil
}