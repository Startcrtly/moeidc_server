package infrastructure

import (
	"fmt"
	"time"

	"moeserver/internal/contexts/rbac/domain"
)

// roleToModel 将角色领域对象转换为数据模型
func (r *RBACRepository) roleToModel(role *domain.Role) *RoleModel {
	return &RoleModel{
		ID:          role.RoleID().Value(),
		Name:        role.Name(),
		Description: role.Description(),
		IsActive:    role.IsActive(),
		CreatedAt:   role.CreatedAt(),
		UpdatedAt:   role.UpdatedAt(),
		Version:     role.Version(),
	}
}

// modelToRole 将数据模型转换为角色领域对象
func (r *RBACRepository) modelToRole(model *RoleModel) (*domain.Role, error) {
	// 获取角色的权限列表
	var rolePermissions []RolePermissionModel
	err := r.db.Where("role_id = ?", model.ID).Find(&rolePermissions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load role permissions: %w", err)
	}

	// 转换权限ID列表
	permissions := make([]string, len(rolePermissions))
	for i, rp := range rolePermissions {
		permissions[i] = rp.PermissionID
	}

	return domain.NewRoleFromRepository(
		model.ID,
		model.Name,
		model.Description,
		permissions,
		model.IsActive,
		model.CreatedAt,
		model.UpdatedAt,
	)
}

// modelsToRoles 将数据模型列表转换为角色领域对象列表
func (r *RBACRepository) modelsToRoles(models []RoleModel) ([]*domain.Role, error) {
	roles := make([]*domain.Role, len(models))
	for i, model := range models {
		role, err := r.modelToRole(&model)
		if err != nil {
			return nil, err
		}
		roles[i] = role
	}
	return roles, nil
}

// permissionToModel 将权限领域对象转换为数据模型
func (r *RBACRepository) permissionToModel(permission *domain.Permission) *PermissionModel {
	return &PermissionModel{
		ID:          permission.PermissionID().Value(),
		Code:        permission.Code().Value(),
		Name:        permission.Name(),
		Description: permission.Description(),
		Resource:    string(permission.Resource()),
		Action:      string(permission.Action()),
		CreatedAt:   permission.CreatedAt(),
	}
}

// modelToPermission 将数据模型转换为权限领域对象
func (r *RBACRepository) modelToPermission(model *PermissionModel) (*domain.Permission, error) {
	return domain.NewPermissionFromRepository(
		model.ID,
		model.Code,
		model.Name,
		model.Description,
		model.Resource,
		model.Action,
		model.CreatedAt,
	)
}

// modelsToPermissions 将数据模型列表转换为权限领域对象列表
func (r *RBACRepository) modelsToPermissions(models []PermissionModel) ([]*domain.Permission, error) {
	permissions := make([]*domain.Permission, len(models))
	for i, model := range models {
		permission, err := r.modelToPermission(&model)
		if err != nil {
			return nil, err
		}
		permissions[i] = permission
	}
	return permissions, nil
}

// userRoleToModel 将用户角色领域对象转换为数据模型
func (r *RBACRepository) userRoleToModel(userRole *domain.UserRole) *UserRoleModel {
	model := &UserRoleModel{
		ID:         userRole.UserRoleID().Value(),
		UserID:     userRole.UserID().Value(),
		RoleID:     userRole.RoleID().Value(),
		AssignedBy: userRole.AssignedBy().Value(),
		AssignedAt: userRole.AssignedAt().UnixMilli(),
		IsActive:   userRole.IsActive(),
		CreatedAt:  userRole.CreatedAt().UnixMilli(),
	}

	// 设置过期时间
	if expiresAt := userRole.ExpiresAt(); expiresAt != nil {
		timestamp := expiresAt.UnixMilli()
		model.ExpiresAt = &timestamp
	}

	return model
}

// modelToUserRole 将数据模型转换为用户角色领域对象
func (r *RBACRepository) modelToUserRole(model *UserRoleModel) (*domain.UserRole, error) {
	var expiresAt *time.Time
	if model.ExpiresAt != nil {
		t := time.UnixMilli(*model.ExpiresAt)
		expiresAt = &t
	}

	assignedAt := time.UnixMilli(model.AssignedAt)

	return domain.NewUserRoleFromRepository(
		model.ID,
		model.UserID,
		model.RoleID,
		model.AssignedBy,
		assignedAt,
		expiresAt,
	)
}

// modelsToUserRoles 将数据模型列表转换为用户角色领域对象列表
func (r *RBACRepository) modelsToUserRoles(models []UserRoleModel) ([]*domain.UserRole, error) {
	userRoles := make([]*domain.UserRole, len(models))
	for i, model := range models {
		userRole, err := r.modelToUserRole(&model)
		if err != nil {
			return nil, err
		}
		userRoles[i] = userRole
	}
	return userRoles, nil
}
