package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure"
)

// RoleServiceImpl 角色服务实现
type RoleServiceImpl struct {
	rbacRepo    domain.RBACRepository
	eventBus    infrastructure.EventBus
	auditLogger AuditLogger
	logger      infrastructure.Logger
}

// NewRoleService 创建角色服务
func NewRoleService(
	rbacRepo domain.RBACRepository,
	eventBus infrastructure.EventBus,
	auditLogger AuditLogger,
	logger infrastructure.Logger,
) *RoleServiceImpl {
	return &RoleServiceImpl{
		rbacRepo:    rbacRepo,
		eventBus:    eventBus,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// GetRoleByID 根据ID获取角色
func (s *RoleServiceImpl) GetRoleByID(ctx context.Context, roleID string) (*RoleInfo, error) {
	if roleID == "" {
		return nil, sharedDomain.NewValidationError("role ID cannot be empty")
	}

	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return nil, fmt.Errorf("invalid role ID: %w", err)
	}

	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find role: %w", err)
	}

	return &RoleInfo{
		ID:          role.RoleID().Value(),
		Name:        role.Name(),
		Description: role.Description(),
		IsActive:    role.IsActive(),
	}, nil
}

// AssignRoleToUser 为用户分配角色
func (s *RoleServiceImpl) AssignRoleToUser(ctx context.Context, request *AssignRoleRequest) error {
	if request == nil {
		return sharedDomain.NewValidationError("assign role request cannot be nil")
	}

	if err := s.validateAssignRoleRequest(request); err != nil {
		return err
	}

	// 转换ID
	userID, err := domain.NewUserIDFromString(request.UserID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	roleID, err := domain.NewRoleIDFromString(request.RoleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	assignedBy, err := domain.NewUserIDFromString(request.AssignedBy)
	if err != nil {
		return fmt.Errorf("invalid assigned by user ID: %w", err)
	}

	// 检查角色是否存在且有效
	role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		return fmt.Errorf("failed to find role: %w", err)
	}

	if !role.IsActive() {
		return sharedDomain.NewBusinessRuleError("cannot assign inactive role")
	}

	// 检查用户是否已经拥有该角色
	existingUserRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userID, roleID)
	if err == nil && existingUserRole != nil && existingUserRole.IsActive() {
		return sharedDomain.NewBusinessRuleError("user already has this role")
	}

	// 创建用户角色分配
	userRole, err := domain.NewUserRole(userID, roleID, assignedBy, request.ExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to create user role: %w", err)
	}

	// 保存用户角色分配
	if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role: %w", err)
	}

	// 发布领域事件
	events := userRole.DomainEvents()
	if len(events) > 0 {
		if err := s.eventBus.Publish(ctx, events...); err != nil {
			s.logger.Warn("Failed to publish domain events",
				infrastructure.NewField("user_id", request.UserID),
				infrastructure.NewField("role_id", request.RoleID),
				infrastructure.NewField("error", err.Error()),
			)
		}
	}

	// 记录审计日志
	s.auditLogger.LogRoleAssignment(ctx, request.UserID, request.RoleID, request.AssignedBy, "Role assigned to user")

	s.logger.Info("Role assigned to user successfully",
		infrastructure.NewField("user_id", request.UserID),
		infrastructure.NewField("role_id", request.RoleID),
		infrastructure.NewField("assigned_by", request.AssignedBy),
	)

	return nil
}

// RemoveRoleFromUser 从用户移除角色
func (s *RoleServiceImpl) RemoveRoleFromUser(ctx context.Context, userID, roleID, removedBy string) error {
	if userID == "" || roleID == "" || removedBy == "" {
		return sharedDomain.NewValidationError("user ID, role ID, and removed by cannot be empty")
	}

	// 转换ID
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	roleIDObj, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	removedByObj, err := domain.NewUserIDFromString(removedBy)
	if err != nil {
		return fmt.Errorf("invalid removed by user ID: %w", err)
	}

	// 查找用户角色分配
	userRole, err := s.rbacRepo.FindUserRoleByUserAndRole(ctx, userIDObj, roleIDObj)
	if err != nil {
		return fmt.Errorf("failed to find user role: %w", err)
	}

	if userRole == nil || !userRole.IsActive() {
		return sharedDomain.NewNotFoundError("user does not have this role")
	}

	// 移除角色
	if err := userRole.Remove(removedByObj); err != nil {
		return fmt.Errorf("failed to remove role: %w", err)
	}

	// 保存更改
	if err := s.rbacRepo.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role: %w", err)
	}

	// 发布领域事件
	events := userRole.DomainEvents()
	if len(events) > 0 {
		if err := s.eventBus.Publish(ctx, events...); err != nil {
			s.logger.Warn("Failed to publish domain events",
				infrastructure.NewField("user_id", userID),
				infrastructure.NewField("role_id", roleID),
				infrastructure.NewField("error", err.Error()),
			)
		}
	}

	// 记录审计日志
	s.auditLogger.LogRoleRemoval(ctx, userID, roleID, removedBy, "Role removed from user")

	s.logger.Info("Role removed from user successfully",
		infrastructure.NewField("user_id", userID),
		infrastructure.NewField("role_id", roleID),
		infrastructure.NewField("removed_by", removedBy),
	)

	return nil
}

// GetUserRoles 获取用户角色列表
func (s *RoleServiceImpl) GetUserRoles(ctx context.Context, userID string) ([]*RoleInfo, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户的活跃角色分配
	userRoles, err := s.rbacRepo.FindActiveUserRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user roles: %w", err)
	}

	// 获取角色详细信息
	var roleInfos []*RoleInfo
	for _, userRole := range userRoles {
		role, err := s.rbacRepo.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			s.logger.Warn("Failed to find role details",
				infrastructure.NewField("role_id", userRole.RoleID().Value()),
				infrastructure.NewField("error", err.Error()),
			)
			continue
		}

		roleInfos = append(roleInfos, &RoleInfo{
			ID:          role.RoleID().Value(),
			Name:        role.Name(),
			Description: role.Description(),
			IsActive:    role.IsActive(),
		})
	}

	return roleInfos, nil
}

// GetDefaultRoles 获取默认角色列表
func (s *RoleServiceImpl) GetDefaultRoles(ctx context.Context) ([]*RoleInfo, error) {
	// 这里可以从配置或数据库获取默认角色
	// 暂时返回硬编码的默认角色
	defaultRoleNames := []string{"User", "Member"}

	var roleInfos []*RoleInfo
	for _, roleName := range defaultRoleNames {
		role, err := s.rbacRepo.FindRoleByName(ctx, roleName)
		if err != nil {
			s.logger.Warn("Default role not found",
				infrastructure.NewField("role_name", roleName),
				infrastructure.NewField("error", err.Error()),
			)
			continue
		}

		if role.IsActive() {
			roleInfos = append(roleInfos, &RoleInfo{
				ID:          role.RoleID().Value(),
				Name:        role.Name(),
				Description: role.Description(),
				IsActive:    role.IsActive(),
			})
		}
	}

	return roleInfos, nil
}

// validateAssignRoleRequest 验证分配角色请求
func (s *RoleServiceImpl) validateAssignRoleRequest(request *AssignRoleRequest) error {
	if request.UserID == "" {
		return sharedDomain.NewValidationError("user ID cannot be empty")
	}

	if request.RoleID == "" {
		return sharedDomain.NewValidationError("role ID cannot be empty")
	}

	if request.AssignedBy == "" {
		return sharedDomain.NewValidationError("assigned by cannot be empty")
	}

	// 验证过期时间
	if request.ExpiresAt != nil && request.ExpiresAt.Before(time.Now()) {
		return sharedDomain.NewValidationError("expiration time cannot be in the past")
	}

	return nil
}
