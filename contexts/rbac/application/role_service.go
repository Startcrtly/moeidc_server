package application

import (
	"context"
	"fmt"

	"moeserver/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// RoleService 角色服务接口
type RoleService interface {
	CreateRole(ctx context.Context, req *CreateRoleRequest) (*RoleResponse, error)
	UpdateRole(ctx context.Context, req *UpdateRoleRequest) (*RoleResponse, error)
	DeleteRole(ctx context.Context, roleID string) error
	GetRole(ctx context.Context, roleID string) (*RoleResponse, error)
	ListRoles(ctx context.Context, req *ListRolesRequest) (*ListRolesResponse, error)
	AssignPermissions(ctx context.Context, req *AssignPermissionsRequest) error
	RemovePermissions(ctx context.Context, req *RemovePermissionsRequest) error
	ActivateRole(ctx context.Context, roleID string) error
	DeactivateRole(ctx context.Context, roleID string) error
}

// RoleServiceImpl 角色服务实现
type RoleServiceImpl struct {
	rbacRepo domain.RBACRepository
}

// NewRoleService 创建角色服务实例
func NewRoleService(rbacRepo domain.RBACRepository) RoleService {
	return &RoleServiceImpl{
		rbacRepo: rbacRepo,
	}
}

// CreateRole 创建角色
func (s *RoleServiceImpl) CreateRole(ctx context.Context, req *CreateRoleRequest) (*RoleResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	// 检查角色名称是否已存在
	existingRole, err := s.rbacRepo.FindRoleByName(ctx, req.Name)
	if err != nil && !sharedDomain.IsNotFoundError(err) {
		return nil, fmt.Errorf("failed to check role existence: %w", err)
	}
	if existingRole != nil {
		return nil, sharedDomain.NewBusinessRuleError("role name already exists")
	}

	// 创建角色聚合根
	role, err := domain.NewRole(req.Name, req.Description)
	if err != nil {
		return nil, fmt.Errorf("failed to create role: %w", err)
	}

	// 如果指定了权限，则分配权限
	if len(req.Permissions) > 0 {
		for _, permissionID := range req.Permissions {
			permID, err := domain.NewPermissionIDFromString(permissionID)
			if err != nil {
				return nil, fmt.Errorf("invalid permission ID %s: %w", permissionID, err)
			}

			// 验证权限是否存在
			_, err = s.rbacRepo.FindPermissionByID(ctx, permID)
			if err != nil {
				if sharedDomain.IsNotFoundError(err) {
					return nil, fmt.Errorf("permission %s not found", permissionID)
				}
				return nil, fmt.Errorf("failed to verify permission %s: %w", permissionID, err)
			}

			// 添加权限到角色
			if err := role.AddPermission(permID); err != nil {
				return nil, fmt.Errorf("failed to add permission %s to role: %w", permissionID, err)
			}
		}
	}

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return nil, fmt.Errorf("failed to save role: %w", err)
	}

	// 返回响应
	return s.mapRoleToResponse(ctx, role)
}

// UpdateRole 更新角色
func (s *RoleServiceImpl) UpdateRole(ctx context.Context, req *UpdateRoleRequest) (*RoleResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	// 获取角色ID
	roleID, err := domain.NewRoleIDFromString(req.ID)
	if err != nil {
		return nil, fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("role not found")
		}
		return nil, fmt.Errorf("failed to find role: %w", err)
	}

	// 更新角色名称
	if req.Name != nil && *req.Name != role.Name() {
		// 检查新名称是否已存在
		existingRole, err := s.rbacRepo.FindRoleByName(ctx, *req.Name)
		if err != nil && !sharedDomain.IsNotFoundError(err) {
			return nil, fmt.Errorf("failed to check role name existence: %w", err)
		}
		if existingRole != nil && !existingRole.RoleID().Equals(roleID) {
			return nil, sharedDomain.NewBusinessRuleError("role name already exists")
		}

		if err := role.UpdateName(*req.Name); err != nil {
			return nil, fmt.Errorf("failed to update role name: %w", err)
		}
	}

	// 更新角色描述
	if req.Description != nil {
		role.UpdateDescription(*req.Description)
	}

	// 更新激活状态
	if req.IsActive != nil {
		if *req.IsActive && !role.IsActive() {
			role.Activate()
		} else if !*req.IsActive && role.IsActive() {
			role.Deactivate()
		}
	}

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return nil, fmt.Errorf("failed to save role: %w", err)
	}

	// 返回响应
	return s.mapRoleToResponse(ctx, role)
}

// DeleteRole 删除角色
func (s *RoleServiceImpl) DeleteRole(ctx context.Context, roleID string) error {
	// 获取角色ID
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	// 检查角色是否可以删除
	if !role.CanBeDeleted() {
		return sharedDomain.NewBusinessRuleError("cannot delete active role, please deactivate it first")
	}

	// 检查角色是否被用户使用
	inUse, err := s.rbacRepo.IsRoleInUse(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to check role usage: %w", err)
	}
	if inUse {
		return sharedDomain.NewBusinessRuleError("cannot delete role that is assigned to users")
	}

	// 删除角色
	if err := s.rbacRepo.DeleteRole(ctx, id); err != nil {
		return fmt.Errorf("failed to delete role: %w", err)
	}

	return nil
}

// GetRole 获取角色
func (s *RoleServiceImpl) GetRole(ctx context.Context, roleID string) (*RoleResponse, error) {
	// 获取角色ID
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return nil, fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("role not found")
		}
		return nil, fmt.Errorf("failed to find role: %w", err)
	}

	// 返回响应
	return s.mapRoleToResponse(ctx, role)
}

// ListRoles 列出角色
func (s *RoleServiceImpl) ListRoles(ctx context.Context, req *ListRolesRequest) (*ListRolesResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	var roles []*domain.Role
	var err error

	// 根据请求参数查询角色
	if req.ActiveOnly {
		roles, err = s.rbacRepo.FindActiveRoles(ctx)
	} else {
		roles, err = s.rbacRepo.FindAllRoles(ctx)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}

	// 转换为响应格式
	roleResponses := make([]*RoleResponse, 0, len(roles))
	for _, role := range roles {
		roleResp, err := s.mapRoleToResponse(ctx, role)
		if err != nil {
			return nil, fmt.Errorf("failed to map role to response: %w", err)
		}
		roleResponses = append(roleResponses, roleResp)
	}

	return &ListRolesResponse{
		Roles: roleResponses,
		Total: len(roleResponses),
	}, nil
}

// AssignPermissions 分配权限给角色
func (s *RoleServiceImpl) AssignPermissions(ctx context.Context, req *AssignPermissionsRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取角色ID
	roleID, err := domain.NewRoleIDFromString(req.RoleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	// 分配权限
	for _, permissionID := range req.PermissionIDs {
		permID, err := domain.NewPermissionIDFromString(permissionID)
		if err != nil {
			return fmt.Errorf("invalid permission ID %s: %w", permissionID, err)
		}

		// 验证权限是否存在
		_, err = s.rbacRepo.FindPermissionByID(ctx, permID)
		if err != nil {
			if sharedDomain.IsNotFoundError(err) {
				return fmt.Errorf("permission %s not found", permissionID)
			}
			return fmt.Errorf("failed to verify permission %s: %w", permissionID, err)
		}

		// 添加权限到角色
		if err := role.AddPermission(permID); err != nil {
			// 如果权限已存在，跳过
			if sharedDomain.IsBusinessRuleError(err) && err.Error() == "permission already assigned to role" {
				continue
			}
			return fmt.Errorf("failed to add permission %s to role: %w", permissionID, err)
		}
	}

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return fmt.Errorf("failed to save role: %w", err)
	}

	return nil
}

// RemovePermissions 从角色移除权限
func (s *RoleServiceImpl) RemovePermissions(ctx context.Context, req *RemovePermissionsRequest) error {
	// 验证请求
	if err := req.Validate(); err != nil {
		return err
	}

	// 获取角色ID
	roleID, err := domain.NewRoleIDFromString(req.RoleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, roleID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	// 移除权限
	for _, permissionID := range req.PermissionIDs {
		permID, err := domain.NewPermissionIDFromString(permissionID)
		if err != nil {
			return fmt.Errorf("invalid permission ID %s: %w", permissionID, err)
		}

		// 从角色移除权限
		if err := role.RemovePermission(permID); err != nil {
			// 如果权限不存在，跳过
			if sharedDomain.IsBusinessRuleError(err) && err.Error() == "permission not found in role" {
				continue
			}
			return fmt.Errorf("failed to remove permission %s from role: %w", permissionID, err)
		}
	}

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return fmt.Errorf("failed to save role: %w", err)
	}

	return nil
}

// ActivateRole 激活角色
func (s *RoleServiceImpl) ActivateRole(ctx context.Context, roleID string) error {
	// 获取角色ID
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	// 激活角色
	role.Activate()

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return fmt.Errorf("failed to save role: %w", err)
	}

	return nil
}

// DeactivateRole 停用角色
func (s *RoleServiceImpl) DeactivateRole(ctx context.Context, roleID string) error {
	// 获取角色ID
	id, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 查找角色
	role, err := s.rbacRepo.FindRoleByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("role not found")
		}
		return fmt.Errorf("failed to find role: %w", err)
	}

	// 停用角色
	role.Deactivate()

	// 保存角色
	if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
		return fmt.Errorf("failed to save role: %w", err)
	}

	return nil
}

// mapRoleToResponse 将角色聚合根转换为响应DTO
func (s *RoleServiceImpl) mapRoleToResponse(ctx context.Context, role *domain.Role) (*RoleResponse, error) {
	// 获取角色权限
	permissions, err := s.rbacRepo.FindRolePermissions(ctx, role.RoleID())
	if err != nil {
		return nil, fmt.Errorf("failed to find role permissions: %w", err)
	}

	// 转换权限为响应格式
	permissionResponses := make([]*PermissionResponse, 0, len(permissions))
	for _, permission := range permissions {
		permResp := &PermissionResponse{
			ID:          permission.PermissionID().Value(),
			Code:        permission.Code().Value(),
			Name:        permission.Name(),
			Resource:    string(permission.Resource()),
			Action:      string(permission.Action()),
			Description: permission.Description(),
			CreatedAt:   permission.CreatedAt(),
		}
		permissionResponses = append(permissionResponses, permResp)
	}

	return &RoleResponse{
		ID:          role.RoleID().Value(),
		Name:        role.Name(),
		Description: role.Description(),
		IsActive:    role.IsActive(),
		Permissions: permissionResponses,
		CreatedAt:   role.CreatedAt(),
		UpdatedAt:   role.UpdatedAt(),
	}, nil
}
