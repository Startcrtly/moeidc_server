package application

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// UserRoleService 用户角色服务接口
type UserRoleService interface {
	AssignRole(ctx context.Context, req *AssignRoleRequest) error
	RemoveRole(ctx context.Context, req *RemoveRoleRequest) error
	GetUserRoles(ctx context.Context, userID string) (*UserRolesResponse, error)
	GetRoleUsers(ctx context.Context, roleID string) (*RoleUsersResponse, error)
	AssignRoles(ctx context.Context, req *AssignRolesRequest) error
	RemoveRoles(ctx context.Context, req *RemoveRolesRequest) error
	ExtendRoleExpiration(ctx context.Context, req *ExtendRoleExpirationRequest) error
	GetUserActiveRoles(ctx context.Context, userID string) (*UserRolesResponse, error)
	ProcessExpiredRoles(ctx context.Context) error
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
}

// UserRoleServiceImpl 用户角色服务实现
type UserRoleServiceImpl struct {
	rbacRepo domain.RBACRepository
}

// NewUserRoleService 创建用户角色服务实例
func NewUserRoleService(rbacRepo domain.RBACRepository) UserRoleService {
	return &UserRoleServiceImpl{
		rbacRepo: rbacRepo,
	}
}

// AssignRole 分配角色给用户
func (s *UserRoleServiceImpl) AssignRole(ctx context.Context, req *AssignRoleRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取用户ID和角色ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	roleID, err := domain.NewRoleIDFromString(req.RoleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	assignedByID, err := domain.NewUserIDFromString(req.AssignedBy)
	if err != nil {
		return fmt.Errorf("invalid assigned by user ID: %w", err)
	}

	// 验证角色是否存在且激活
	role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	if !role.IsActive() {
		return sharedDomain.NewBusinessRuleError("cannot assign inactive role")
	}

	// 检查用户是否已拥有该角色
	existingUserRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userID, roleID)
	if err != nil && !sharedDomain.IsNotFoundError(err) {
		return fmt.Errorf("failed to check existing user role: %w", err)
	}

	if existingUserRole != nil && existingUserRole.IsActive() {
		return sharedDomain.NewBusinessRuleError("user already has this role")
	}

	// 创建用户角色分配
	userRole, err := domain.NewUserRole(userID, roleID, assignedByID, req.ExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to create user role: %w", err)
	}

	// 保存用户角色
	if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role: %w", err)
	}

	return nil
}

// RemoveRole 从用户移除角色
func (s *UserRoleServiceImpl) RemoveRole(ctx context.Context, req *RemoveRoleRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取用户ID和角色ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	roleID, err := domain.NewRoleIDFromString(req.RoleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	removedByID, err := domain.NewUserIDFromString(req.RemovedBy)
	if err != nil {
		return fmt.Errorf("invalid removed by user ID: %w", err)
	}

	// 查找用户角色
	userRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userID, roleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("user role not found")
		}
		return fmt.Errorf("failed to find user role: %w", err)
	}

	// 移除角色
	if err := userRole.Remove(removedByID); err != nil {
		return fmt.Errorf("failed to remove user role: %w", err)
	}

	// 保存用户角色
	if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role: %w", err)
	}

	return nil
}

// GetUserRoles 获取用户角色
func (s *UserRoleServiceImpl) GetUserRoles(ctx context.Context, userID string) (*UserRolesResponse, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 查找用户角色
	userRoles, err := s.rbacRepo.FindUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find user roles: %w", err)
	}

	// 转换为响应格式
	roleAssignments := make([]*UserRoleAssignment, 0, len(userRoles))
	for _, userRole := range userRoles {
		// 获取角色信息
		role, err := s.rbacRepo.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			return nil, fmt.Errorf("failed to find role: %w", err)
		}

		assignment := &UserRoleAssignment{
			UserRoleID:  userRole.UserRoleID().Value(),
			UserID:      userRole.UserID().Value(),
			RoleID:      userRole.RoleID().Value(),
			RoleName:    role.Name(),
			AssignedBy:  userRole.AssignedBy().Value(),
			AssignedAt:  userRole.AssignedAt(),
			ExpiresAt:   userRole.ExpiresAt(),
			IsActive:    userRole.IsActive(),
			IsExpired:   userRole.IsExpired(),
			IsTemporary: userRole.IsTemporary(),
		}
		roleAssignments = append(roleAssignments, assignment)
	}

	return &UserRolesResponse{
		UserID:          userID,
		RoleAssignments: roleAssignments,
		Total:           len(roleAssignments),
	}, nil
}

// GetUserActiveRoles 获取用户激活的角色
func (s *UserRoleServiceImpl) GetUserActiveRoles(ctx context.Context, userID string) (*UserRolesResponse, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 查找用户激活的角色
	userRoles, err := s.rbacRepo.FindActiveUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find active user roles: %w", err)
	}

	// 转换为响应格式
	roleAssignments := make([]*UserRoleAssignment, 0, len(userRoles))
	for _, userRole := range userRoles {
		// 获取角色信息
		role, err := s.rbacRepo.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			return nil, fmt.Errorf("failed to find role: %w", err)
		}

		assignment := &UserRoleAssignment{
			UserRoleID:  userRole.UserRoleID().Value(),
			UserID:      userRole.UserID().Value(),
			RoleID:      userRole.RoleID().Value(),
			RoleName:    role.Name(),
			AssignedBy:  userRole.AssignedBy().Value(),
			AssignedAt:  userRole.AssignedAt(),
			ExpiresAt:   userRole.ExpiresAt(),
			IsActive:    userRole.IsActive(),
			IsExpired:   userRole.IsExpired(),
			IsTemporary: userRole.IsTemporary(),
		}
		roleAssignments = append(roleAssignments, assignment)
	}

	return &UserRolesResponse{
		UserID:          userID,
		RoleAssignments: roleAssignments,
		Total:           len(roleAssignments),
	}, nil
}

// GetRoleUsers 获取角色用户
func (s *UserRoleServiceImpl) GetRoleUsers(ctx context.Context, roleID string) (*RoleUsersResponse, error) {
	// 获取角色ID
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return nil, fmt.Errorf("invalid role ID: %w", err)
	}

	// 验证角色是否存在
	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("role not found")
		}
		return nil, fmt.Errorf("failed to find role: %w", err)
	}

	// 查找角色用户
	userRoles, err := s.rbacRepo.FindRoleUsers(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find role users: %w", err)
	}

	// 转换为响应格式
	userAssignments := make([]*UserRoleAssignment, 0, len(userRoles))
	for _, userRole := range userRoles {
		assignment := &UserRoleAssignment{
			UserRoleID:  userRole.UserRoleID().Value(),
			UserID:      userRole.UserID().Value(),
			RoleID:      userRole.RoleID().Value(),
			RoleName:    role.Name(),
			AssignedBy:  userRole.AssignedBy().Value(),
			AssignedAt:  userRole.AssignedAt(),
			ExpiresAt:   userRole.ExpiresAt(),
			IsActive:    userRole.IsActive(),
			IsExpired:   userRole.IsExpired(),
			IsTemporary: userRole.IsTemporary(),
		}
		userAssignments = append(userAssignments, assignment)
	}

	return &RoleUsersResponse{
		RoleID:          roleID,
		RoleName:        role.Name(),
		UserAssignments: userAssignments,
		Total:           len(userAssignments),
	}, nil
}

// AssignRoles 批量分配角色给用户
func (s *UserRoleServiceImpl) AssignRoles(ctx context.Context, req *AssignRolesRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取用户ID和分配者ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	assignedByID, err := domain.NewUserIDFromString(req.AssignedBy)
	if err != nil {
		return fmt.Errorf("invalid assigned by user ID: %w", err)
	}

	// 批量分配角色
	for _, roleIDStr := range req.RoleIDs {
		roleID, err := domain.NewRoleIDFromString(roleIDStr)
		if err != nil {
			return fmt.Errorf("invalid role ID %s: %w", roleIDStr, err)
		}

		// 验证角色是否存在且激活
		role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
		if err != nil {
			if sharedDomain.IsNotFoundError(err) {
				return fmt.Errorf("role %s not found", roleIDStr)
			}
			return fmt.Errorf("failed to find role %s: %w", roleIDStr, err)
		}

		if !role.IsActive() {
			return fmt.Errorf("cannot assign inactive role %s", roleIDStr)
		}

		// 检查用户是否已拥有该角色
		existingUserRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userID, roleID)
		if err != nil && !sharedDomain.IsNotFoundError(err) {
			return fmt.Errorf("failed to check existing user role for %s: %w", roleIDStr, err)
		}

		if existingUserRole != nil && existingUserRole.IsActive() {
			continue // 跳过已存在的角色
		}

		// 创建用户角色分配
		userRole, err := domain.NewUserRole(userID, roleID, assignedByID, req.ExpiresAt)
		if err != nil {
			return fmt.Errorf("failed to create user role for %s: %w", roleIDStr, err)
		}

		// 保存用户角色
		if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
			return fmt.Errorf("failed to save user role for %s: %w", roleIDStr, err)
		}
	}

	return nil
}

// RemoveRoles 批量从用户移除角色
func (s *UserRoleServiceImpl) RemoveRoles(ctx context.Context, req *RemoveRolesRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取用户ID和移除者ID
	userID, err := domain.NewUserIDFromString(req.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	removedByID, err := domain.NewUserIDFromString(req.RemovedBy)
	if err != nil {
		return fmt.Errorf("invalid removed by user ID: %w", err)
	}

	// 批量移除角色
	for _, roleIDStr := range req.RoleIDs {
		roleID, err := domain.NewRoleIDFromString(roleIDStr)
		if err != nil {
			return fmt.Errorf("invalid role ID %s: %w", roleIDStr, err)
		}

		// 查找用户角色
		userRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userID, roleID)
		if err != nil {
			if sharedDomain.IsNotFoundError(err) {
				continue // 跳过不存在的角色
			}
			return fmt.Errorf("failed to find user role for %s: %w", roleIDStr, err)
		}

		// 移除角色
		if err := userRole.Remove(removedByID); err != nil {
			return fmt.Errorf("failed to remove user role for %s: %w", roleIDStr, err)
		}

		// 保存用户角色
		if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
			return fmt.Errorf("failed to save user role for %s: %w", roleIDStr, err)
		}
	}

	return nil
}

// ExtendRoleExpiration 延长角色过期时间
func (s *UserRoleServiceImpl) ExtendRoleExpiration(ctx context.Context, req *ExtendRoleExpirationRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取用户角色ID
	userRoleID, err := domain.NewUserRoleIDFromString(req.UserRoleID)
	if err != nil {
		return fmt.Errorf("invalid user role ID: %w", err)
	}

	// 查找用户角色
	userRole, err := s.rbacRepo.FindUserRoleByID(ctx, userRoleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("user role not found")
		}
		return fmt.Errorf("failed to find user role: %w", err)
	}

	// 延长过期时间
	if err := userRole.ExtendExpiration(req.NewExpiresAt); err != nil {
		return fmt.Errorf("failed to extend expiration: %w", err)
	}

	// 保存用户角色
	if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role: %w", err)
	}

	return nil
}

// ProcessExpiredRoles 处理过期角色
func (s *UserRoleServiceImpl) ProcessExpiredRoles(ctx context.Context) error {
	// 查找过期的用户角色
	expiredUserRoles, err := s.rbacRepo.FindExpiredUserRoles(ctx)
	if err != nil {
		return fmt.Errorf("failed to find expired user roles: %w", err)
	}

	// 标记过期角色
	expiredIDs := make([]*domain.UserRoleID, 0, len(expiredUserRoles))
	for _, userRole := range expiredUserRoles {
		userRole.MarkAsExpired()
		expiredIDs = append(expiredIDs, userRole.UserRoleID())
	}

	// 批量更新过期状态
	if len(expiredIDs) > 0 {
		if err := s.rbacRepo.MarkUserRolesAsExpired(ctx, expiredIDs); err != nil {
			return fmt.Errorf("failed to mark user roles as expired: %w", err)
		}
	}

	return nil
}

// GetUserPermissions 获取用户权限列表
func (s *UserRoleServiceImpl) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 从RBAC仓库获取用户权限代码
	permissions, err := s.rbacRepo.FindUserPermissionCodes(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find user permissions: %w", err)
	}

	return permissions, nil
}
