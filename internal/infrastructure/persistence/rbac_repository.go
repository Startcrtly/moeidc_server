package persistence

import (
	"context"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/domain"

	"gorm.io/gorm"
)

// RBACRepository RBAC仓储实现
type RBACRepository struct {
	db *gorm.DB
}

// 确保RBACRepository实现了domain.RBACRepository接口
var _ domain.RBACRepository = (*RBACRepository)(nil)

// NewRBACRepository 创建RBAC仓储
func NewRBACRepository(db *gorm.DB) *RBACRepository {
	return &RBACRepository{
		db: db,
	}
}

// ============================================================================
// 角色仓储实现
// ============================================================================

// SaveRole 保存角色
func (r *RBACRepository) SaveRole(ctx context.Context, role *domain.Role) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		model := r.roleToModel(role)

		// 检查是否存在
		var existing RoleModel
		err := tx.Where("id = ?", model.ID).First(&existing).Error

		if err == gorm.ErrRecordNotFound {
			// 创建新记录
			if createErr := tx.Create(model).Error; createErr != nil {
				return fmt.Errorf("failed to create role: %w", createErr)
			}
		} else if err != nil {
			return fmt.Errorf("failed to check existing role: %w", err)
		} else {
			// 更新现有记录
			if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
				return fmt.Errorf("failed to update role: %w", updateErr)
			}
		}

		// 保存角色权限关联
		// 先删除现有的权限关联
		if err := tx.Where("role_id = ?", model.ID).Delete(&RolePermissionModel{}).Error; err != nil {
			return fmt.Errorf("failed to delete existing role permissions: %w", err)
		}

		// 添加新的权限关联
		permissions := role.Permissions()
		for _, permissionID := range permissions {
			rolePermission := &RolePermissionModel{
				RoleID:       model.ID,
				PermissionID: permissionID.Value(),
				AssignedAt:   time.Now().UnixMilli(),
			}
			if err := tx.Create(rolePermission).Error; err != nil {
				return fmt.Errorf("failed to create role permission: %w", err)
			}
		}

		return nil
	})
}

// FindRoleByID 根据ID查找角色
func (r *RBACRepository) FindRoleByID(ctx context.Context, id *domain.RoleID) (*domain.Role, error) {
	var model RoleModel
	err := r.db.WithContext(ctx).Where("id = ?", id.Value()).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("role")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find role by ID: %w", err)
	}

	return r.modelToRole(&model)
}

// FindRoleByName 根据名称查找角色
func (r *RBACRepository) FindRoleByName(ctx context.Context, name string) (*domain.Role, error) {
	var model RoleModel
	err := r.db.WithContext(ctx).Where("name = ?", name).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("role")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find role by name: %w", err)
	}

	return r.modelToRole(&model)
}

// FindAllRoles 查找所有角色
func (r *RBACRepository) FindAllRoles(ctx context.Context) ([]*domain.Role, error) {
	var models []RoleModel
	err := r.db.WithContext(ctx).Order("created_at DESC").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find all roles: %w", err)
	}

	return r.modelsToRoles(models)
}

// FindActiveRoles 查找活跃角色
func (r *RBACRepository) FindActiveRoles(ctx context.Context) ([]*domain.Role, error) {
	var models []RoleModel
	err := r.db.WithContext(ctx).Where("is_active = ?", true).Order("created_at DESC").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find active roles: %w", err)
	}

	return r.modelsToRoles(models)
}

// DeleteRole 删除角色
func (r *RBACRepository) DeleteRole(ctx context.Context, id *domain.RoleID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先删除角色权限关联
		if err := tx.Where("role_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
			return fmt.Errorf("failed to delete role permissions: %w", err)
		}

		// 删除角色
		result := tx.Delete(&RoleModel{}, "id = ?", id.Value())
		if result.Error != nil {
			return fmt.Errorf("failed to delete role: %w", result.Error)
		}

		if result.RowsAffected == 0 {
			return domain.NewNotFoundError("role")
		}

		return nil
	})
}

// AssignPermissionToRole 为角色分配权限
func (r *RBACRepository) AssignPermissionToRole(ctx context.Context, roleID *domain.RoleID, permissionID *domain.PermissionID) error {
	rolePermission := &RolePermissionModel{
		RoleID:       roleID.Value(),
		PermissionID: permissionID.Value(),
		AssignedAt:   time.Now().UnixMilli(),
	}

	if err := r.db.WithContext(ctx).Create(rolePermission).Error; err != nil {
		if strings.Contains(err.Error(), "Duplicate entry") || strings.Contains(err.Error(), "UNIQUE constraint") {
			return domain.NewBusinessRuleError("permission already assigned to role")
		}
		return fmt.Errorf("failed to assign permission to role: %w", err)
	}

	return nil
}

// RemovePermissionFromRole 从角色移除权限
func (r *RBACRepository) RemovePermissionFromRole(ctx context.Context, roleID *domain.RoleID, permissionID *domain.PermissionID) error {
	result := r.db.WithContext(ctx).Where("role_id = ? AND permission_id = ?", roleID.Value(), permissionID.Value()).Delete(&RolePermissionModel{})

	if result.Error != nil {
		return fmt.Errorf("failed to remove permission from role: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return domain.NewNotFoundError("role permission")
	}

	return nil
}

// FindRolePermissions 查找角色权限
func (r *RBACRepository) FindRolePermissions(ctx context.Context, roleID *domain.RoleID) ([]*domain.Permission, error) {
	var permissions []PermissionModel
	err := r.db.WithContext(ctx).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Where("role_permissions.role_id = ?", roleID.Value()).
		Find(&permissions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find role permissions: %w", err)
	}

	return r.modelsToPermissions(permissions)
}

// SaveRoles 批量保存角色
func (r *RBACRepository) SaveRoles(ctx context.Context, roles []*domain.Role) error {
	if len(roles) == 0 {
		return nil
	}

	models := make([]*RoleModel, len(roles))
	for i, role := range roles {
		models[i] = r.roleToModel(role)
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, model := range models {
			var existing RoleModel
			err := tx.Where("id = ?", model.ID).First(&existing).Error

			if err == gorm.ErrRecordNotFound {
				if createErr := tx.Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create role %s: %w", model.ID, createErr)
				}
			} else if err != nil {
				return fmt.Errorf("failed to check existing role %s: %w", model.ID, err)
			} else {
				if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update role %s: %w", model.ID, updateErr)
				}
			}
		}
		return nil
	})
}

// FindRolesByIDs 根据ID列表查找角色
func (r *RBACRepository) FindRolesByIDs(ctx context.Context, ids []*domain.RoleID) ([]*domain.Role, error) {
	if len(ids) == 0 {
		return []*domain.Role{}, nil
	}

	idStrings := make([]string, len(ids))
	for i, id := range ids {
		idStrings[i] = id.Value()
	}

	var models []RoleModel
	err := r.db.WithContext(ctx).Where("id IN ?", idStrings).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find roles by IDs: %w", err)
	}

	return r.modelsToRoles(models)
}

// FindRolesByNamePattern 根据名称模式查找角色
func (r *RBACRepository) FindRolesByNamePattern(ctx context.Context, pattern string) ([]*domain.Role, error) {
	var models []RoleModel
	err := r.db.WithContext(ctx).Where("name LIKE ?", "%"+pattern+"%").Order("name").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find roles by name pattern: %w", err)
	}

	return r.modelsToRoles(models)
}

// CountRoles 统计角色数量
func (r *RBACRepository) CountRoles(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&RoleModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count roles: %w", err)
	}
	return count, nil
}

// CountActiveRoles 统计活跃角色数量
func (r *RBACRepository) CountActiveRoles(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&RoleModel{}).Where("is_active = ?", true).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count active roles: %w", err)
	}
	return count, nil
}

// IsRoleInUse 检查角色是否被使用
func (r *RBACRepository) IsRoleInUse(ctx context.Context, roleID *domain.RoleID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).Where("role_id = ?", roleID.Value()).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("failed to check role usage: %w", err)
	}
	return count > 0, nil
}

// CountUsersWithRole 统计拥有角色的用户数量
func (r *RBACRepository) CountUsersWithRole(ctx context.Context, roleID *domain.RoleID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).Where("role_id = ?", roleID.Value()).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count users with role: %w", err)
	}
	return count, nil
}

// =========================================================================
// 权限仓储实现
// ============================================================================

// SavePermission 保存权限
func (r *RBACRepository) SavePermission(ctx context.Context, permission *domain.Permission) error {
	model := r.permissionToModel(permission)

	// 检查是否存在
	var existing PermissionModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if err == gorm.ErrRecordNotFound {
		// 创建新记录
		if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
			return fmt.Errorf("failed to create permission: %w", createErr)
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing permission: %w", err)
	} else {
		// 更新现有记录
		if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
			return fmt.Errorf("failed to update permission: %w", updateErr)
		}
	}

	return nil
}

// FindPermissionByID 根据ID查找权限
func (r *RBACRepository) FindPermissionByID(ctx context.Context, id *domain.PermissionID) (*domain.Permission, error) {
	var model PermissionModel
	err := r.db.WithContext(ctx).Where("id = ?", id.Value()).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("permission")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find permission by ID: %w", err)
	}

	return r.modelToPermission(&model)
}

// FindPermissionByCode 根据代码查找权限
func (r *RBACRepository) FindPermissionByCode(ctx context.Context, code *domain.PermissionCode) (*domain.Permission, error) {
	var model PermissionModel
	err := r.db.WithContext(ctx).Where("code = ?", code.Value()).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("permission")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find permission by code: %w", err)
	}

	return r.modelToPermission(&model)
}

// FindAllPermissions 查找所有权限
func (r *RBACRepository) FindAllPermissions(ctx context.Context) ([]*domain.Permission, error) {
	var models []PermissionModel
	err := r.db.WithContext(ctx).Order("resource, action").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find all permissions: %w", err)
	}

	return r.modelsToPermissions(models)
}

// DeletePermission 删除权限
func (r *RBACRepository) DeletePermission(ctx context.Context, id *domain.PermissionID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先删除角色权限关联
		if err := tx.Where("permission_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
			return fmt.Errorf("failed to delete role permissions: %w", err)
		}

		// 删除权限
		result := tx.Delete(&PermissionModel{}, "id = ?", id.Value())
		if result.Error != nil {
			return fmt.Errorf("failed to delete permission: %w", result.Error)
		}

		if result.RowsAffected == 0 {
			return domain.NewNotFoundError("permission")
		}

		return nil
	})
}

// FindPermissionsByResource 根据资源查找权限
func (r *RBACRepository) FindPermissionsByResource(ctx context.Context, resource domain.ResourceType) ([]*domain.Permission, error) {
	var models []PermissionModel
	err := r.db.WithContext(ctx).Where("resource = ?", string(resource)).Order("action").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find permissions by resource: %w", err)
	}

	return r.modelsToPermissions(models)
}

// FindPermissionsByAction 根据操作查找权限
func (r *RBACRepository) FindPermissionsByAction(ctx context.Context, action domain.ActionType) ([]*domain.Permission, error) {
	var models []PermissionModel
	err := r.db.WithContext(ctx).Where("action = ?", string(action)).Order("resource").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find permissions by action: %w", err)
	}

	return r.modelsToPermissions(models)
}

// FindPermissionsByResourceAndAction 根据资源和操作查找权限
func (r *RBACRepository) FindPermissionsByResourceAndAction(ctx context.Context, resource domain.ResourceType, action domain.ActionType) (*domain.Permission, error) {
	var model PermissionModel
	err := r.db.WithContext(ctx).Where("resource = ? AND action = ?", string(resource), string(action)).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("permission")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find permission by resource and action: %w", err)
	}

	return r.modelToPermission(&model)
}

// SavePermissions 批量保存权限
func (r *RBACRepository) SavePermissions(ctx context.Context, permissions []*domain.Permission) error {
	if len(permissions) == 0 {
		return nil
	}

	models := make([]*PermissionModel, len(permissions))
	for i, permission := range permissions {
		models[i] = r.permissionToModel(permission)
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, model := range models {
			var existing PermissionModel
			err := tx.Where("id = ?", model.ID).First(&existing).Error

			if err == gorm.ErrRecordNotFound {
				if createErr := tx.Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create permission %s: %w", model.ID, createErr)
				}
			} else if err != nil {
				return fmt.Errorf("failed to check existing permission %s: %w", model.ID, err)
			} else {
				if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update permission %s: %w", model.ID, updateErr)
				}
			}
		}
		return nil
	})
}

// FindPermissionsByIDs 根据ID列表查找权限
func (r *RBACRepository) FindPermissionsByIDs(ctx context.Context, ids []*domain.PermissionID) ([]*domain.Permission, error) {
	if len(ids) == 0 {
		return []*domain.Permission{}, nil
	}

	idStrings := make([]string, len(ids))
	for i, id := range ids {
		idStrings[i] = id.Value()
	}

	var models []PermissionModel
	err := r.db.WithContext(ctx).Where("id IN ?", idStrings).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find permissions by IDs: %w", err)
	}

	return r.modelsToPermissions(models)
}

// FindPermissionsByCodes 根据代码列表查找权限
func (r *RBACRepository) FindPermissionsByCodes(ctx context.Context, codes []*domain.PermissionCode) ([]*domain.Permission, error) {
	if len(codes) == 0 {
		return []*domain.Permission{}, nil
	}

	codeStrings := make([]string, len(codes))
	for i, code := range codes {
		codeStrings[i] = code.Value()
	}

	var models []PermissionModel
	err := r.db.WithContext(ctx).Where("code IN ?", codeStrings).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find permissions by codes: %w", err)
	}

	return r.modelsToPermissions(models)
}

// FindPermissionsByNamePattern 根据名称模式查找权限
func (r *RBACRepository) FindPermissionsByNamePattern(ctx context.Context, pattern string) ([]*domain.Permission, error) {
	var models []PermissionModel
	err := r.db.WithContext(ctx).Where("name LIKE ?", "%"+pattern+"%").Order("name").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find permissions by name pattern: %w", err)
	}

	return r.modelsToPermissions(models)
}

// CountPermissions 统计权限数量
func (r *RBACRepository) CountPermissions(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&PermissionModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count permissions: %w", err)
	}
	return count, nil
}

// CountPermissionsByResource 根据资源统计权限数量
func (r *RBACRepository) CountPermissionsByResource(ctx context.Context, resource domain.ResourceType) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&PermissionModel{}).Where("resource = ?", string(resource)).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count permissions by resource: %w", err)
	}
	return count, nil
}

// IsPermissionInUse 检查权限是否被使用
func (r *RBACRepository) IsPermissionInUse(ctx context.Context, permissionID *domain.PermissionID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&RolePermissionModel{}).Where("permission_id = ?", permissionID.Value()).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("failed to check permission usage: %w", err)
	}
	return count > 0, nil
}

// CountRolesWithPermission 统计拥有权限的角色数量
func (r *RBACRepository) CountRolesWithPermission(ctx context.Context, permissionID *domain.PermissionID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&RolePermissionModel{}).Where("permission_id = ?", permissionID.Value()).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count roles with permission: %w", err)
	}
	return count, nil
}

// ============================================================================
// 用户角色仓储实现
// ============================================================================

// SaveUserRole 保存用户角色
func (r *RBACRepository) SaveUserRole(ctx context.Context, userRole *domain.UserRole) error {
	model := r.userRoleToModel(userRole)

	// 检查是否存在
	var existing UserRoleModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if err == gorm.ErrRecordNotFound {
		// 创建新记录
		if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
			if strings.Contains(createErr.Error(), "Duplicate entry") || strings.Contains(createErr.Error(), "UNIQUE constraint") {
				return domain.NewBusinessRuleError("user role assignment already exists")
			}
			return fmt.Errorf("failed to create user role: %w", createErr)
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing user role: %w", err)
	} else {
		// 更新现有记录
		if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
			return fmt.Errorf("failed to update user role: %w", updateErr)
		}
	}

	return nil
}

// FindUserRoleByID 根据ID查找用户角色
func (r *RBACRepository) FindUserRoleByID(ctx context.Context, id *domain.UserRoleID) (*domain.UserRole, error) {
	var model UserRoleModel
	err := r.db.WithContext(ctx).Where("id = ?", id.Value()).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("user role")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user role by ID: %w", err)
	}

	return r.modelToUserRole(&model)
}

// FindUserRoles 查找用户角色
func (r *RBACRepository) FindUserRoles(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	err := r.db.WithContext(ctx).Where("user_id = ?", userID.Value()).Order("assigned_at DESC").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user roles: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// FindActiveUserRoles 查找活跃用户角色
func (r *RBACRepository) FindActiveUserRoles(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).
		Where("user_id = ? AND (expires_at IS NULL OR expires_at > ?)", userID.Value(), now).
		Order("assigned_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find active user roles: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// FindRoleUsers 查找角色用户
func (r *RBACRepository) FindRoleUsers(ctx context.Context, roleID *domain.RoleID) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	err := r.db.WithContext(ctx).Where("role_id = ?", roleID.Value()).Order("assigned_at DESC").Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find role users: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// DeleteUserRole 删除用户角色
func (r *RBACRepository) DeleteUserRole(ctx context.Context, id *domain.UserRoleID) error {
	result := r.db.WithContext(ctx).Delete(&UserRoleModel{}, "id = ?", id.Value())

	if result.Error != nil {
		return fmt.Errorf("failed to delete user role: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return domain.NewNotFoundError("user role")
	}

	return nil
}

// FindUserRoleByUserAndRole 根据用户和角色查找用户角色
func (r *RBACRepository) FindUserRoleByUserAndRole(ctx context.Context, userID *domain.UserID, roleID *domain.RoleID) (*domain.UserRole, error) {
	var model UserRoleModel
	err := r.db.WithContext(ctx).Where("user_id = ? AND role_id = ?", userID.Value(), roleID.Value()).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("user role")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user role by user and role: %w", err)
	}

	return r.modelToUserRole(&model)
}

// RemoveUserRole 移除用户角色
func (r *RBACRepository) RemoveUserRole(ctx context.Context, userID *domain.UserID, roleID *domain.RoleID) error {
	result := r.db.WithContext(ctx).Where("user_id = ? AND role_id = ?", userID.Value(), roleID.Value()).Delete(&UserRoleModel{})

	if result.Error != nil {
		return fmt.Errorf("failed to remove user role: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return domain.NewNotFoundError("user role")
	}

	return nil
}

// SaveUserRoles 批量保存用户角色
func (r *RBACRepository) SaveUserRoles(ctx context.Context, userRoles []*domain.UserRole) error {
	if len(userRoles) == 0 {
		return nil
	}

	models := make([]*UserRoleModel, len(userRoles))
	for i, userRole := range userRoles {
		models[i] = r.userRoleToModel(userRole)
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, model := range models {
			var existing UserRoleModel
			err := tx.Where("id = ?", model.ID).First(&existing).Error

			if err == gorm.ErrRecordNotFound {
				if createErr := tx.Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create user role %s: %w", model.ID, createErr)
				}
			} else if err != nil {
				return fmt.Errorf("failed to check existing user role %s: %w", model.ID, err)
			} else {
				if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update user role %s: %w", model.ID, updateErr)
				}
			}
		}
		return nil
	})
}

// FindUserRolesByIDs 根据ID列表查找用户角色
func (r *RBACRepository) FindUserRolesByIDs(ctx context.Context, ids []*domain.UserRoleID) ([]*domain.UserRole, error) {
	if len(ids) == 0 {
		return []*domain.UserRole{}, nil
	}

	idStrings := make([]string, len(ids))
	for i, id := range ids {
		idStrings[i] = id.Value()
	}

	var models []UserRoleModel
	err := r.db.WithContext(ctx).Where("id IN ?", idStrings).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find user roles by IDs: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// RemoveUserRoles 批量移除用户角色
func (r *RBACRepository) RemoveUserRoles(ctx context.Context, userID *domain.UserID, roleIDs []*domain.RoleID) error {
	if len(roleIDs) == 0 {
		return nil
	}

	roleIDStrings := make([]string, len(roleIDs))
	for i, roleID := range roleIDs {
		roleIDStrings[i] = roleID.Value()
	}

	result := r.db.WithContext(ctx).Where("user_id = ? AND role_id IN ?", userID.Value(), roleIDStrings).Delete(&UserRoleModel{})

	if result.Error != nil {
		return fmt.Errorf("failed to remove user roles: %w", result.Error)
	}

	return nil
}

// FindExpiredUserRoles 查找过期用户角色
func (r *RBACRepository) FindExpiredUserRoles(ctx context.Context) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).
		Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Order("expires_at").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find expired user roles: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// FindExpiringUserRoles 查找即将过期的用户角色
func (r *RBACRepository) FindExpiringUserRoles(ctx context.Context, within time.Duration) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	expiryTime := time.Now().Add(within).UnixMilli()

	err := r.db.WithContext(ctx).
		Where("expires_at IS NOT NULL AND expires_at <= ?", expiryTime).
		Order("expires_at").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find expiring user roles: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// MarkUserRolesAsExpired 标记用户角色为过期
func (r *RBACRepository) MarkUserRolesAsExpired(ctx context.Context, ids []*domain.UserRoleID) error {
	if len(ids) == 0 {
		return nil
	}

	idStrings := make([]string, len(ids))
	for i, id := range ids {
		idStrings[i] = id.Value()
	}

	now := time.Now().UnixMilli()
	result := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("id IN ?", idStrings).
		Update("expires_at", now)

	if result.Error != nil {
		return fmt.Errorf("failed to mark user roles as expired: %w", result.Error)
	}

	return nil
}

// CountUserRoles 统计用户角色数量
func (r *RBACRepository) CountUserRoles(ctx context.Context, userID *domain.UserID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).Where("user_id = ?", userID.Value()).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count user roles: %w", err)
	}
	return count, nil
}

// CountRoleUsers 统计角色用户数量
func (r *RBACRepository) CountRoleUsers(ctx context.Context, roleID *domain.RoleID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).Where("role_id = ?", roleID.Value()).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count role users: %w", err)
	}
	return count, nil
}

// FindUsersByRole 查找拥有角色的用户
func (r *RBACRepository) FindUsersByRole(ctx context.Context, roleID *domain.RoleID) ([]*domain.UserID, error) {
	var userIDs []string
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("role_id = ?", roleID.Value()).
		Pluck("user_id", &userIDs).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find users by role: %w", err)
	}

	result := make([]*domain.UserID, len(userIDs))
	for i, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %s: %w", userID, err)
		}
		result[i] = id
	}

	return result, nil
}

// FindUserRoleHistory 查找用户角色历史
func (r *RBACRepository) FindUserRoleHistory(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID.Value()).
		Order("assigned_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user role history: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// ============================================================================
// 权限查询仓储实现
// ============================================================================

// FindUserPermissions 查找用户权限
func (r *RBACRepository) FindUserPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	var permissions []PermissionModel
	now := time.Now().UnixMilli()

	// 使用优化的查询，利用复合索引
	err := r.db.WithContext(ctx).Raw(`
		SELECT DISTINCT p.* 
		FROM permissions p
		INNER JOIN role_permissions rp ON p.id = rp.permission_id
		INNER JOIN user_roles ur ON rp.role_id = ur.role_id
		WHERE ur.user_id = ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		ORDER BY p.resource, p.action
	`, userID.Value(), now).Scan(&permissions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user permissions: %w", err)
	}

	return r.modelsToPermissions(permissions)
}

// FindUserPermissionCodes 查找用户权限代码 - 优化版本
func (r *RBACRepository) FindUserPermissionCodes(ctx context.Context, userID *domain.UserID) ([]string, error) {
	var codes []string
	now := time.Now().UnixMilli()

	// 使用物化视图进行快速查询
	err := r.db.WithContext(ctx).Raw(`
		SELECT UNNEST(permission_codes) as code
		FROM user_permission_summary 
		WHERE user_id = ?
		UNION
		SELECT DISTINCT p.code
		FROM permissions p
		INNER JOIN role_permissions rp ON p.id = rp.permission_id
		INNER JOIN user_roles ur ON rp.role_id = ur.role_id
		WHERE ur.user_id = ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		AND ur.assigned_at > COALESCE((
			SELECT last_role_assigned_at 
			FROM user_permission_summary 
			WHERE user_id = ?
		), 0)
	`, userID.Value(), userID.Value(), now, userID.Value()).Scan(&codes).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user permission codes: %w", err)
	}

	return codes, nil
}

// HasPermission 检查用户是否拥有权限 - 优化版本
func (r *RBACRepository) HasPermission(ctx context.Context, userID *domain.UserID, permissionCode string) (bool, error) {
	var count int64
	now := time.Now().UnixMilli()

	// 使用覆盖索引优化查询
	err := r.db.WithContext(ctx).Raw(`
		SELECT COUNT(1)
		FROM user_roles ur
		INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
		INNER JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.user_id = ? 
		AND p.code = ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		LIMIT 1
	`, userID.Value(), permissionCode, now).Scan(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check user permission: %w", err)
	}

	return count > 0, nil
}

// HasAnyPermission 检查用户是否拥有任一权限
func (r *RBACRepository) HasAnyPermission(ctx context.Context, userID *domain.UserID, permissionCodes []string) (bool, error) {
	if len(permissionCodes) == 0 {
		return false, nil
	}

	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), permissionCodes, now).
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check user any permission: %w", err)
	}

	return count > 0, nil
}

// HasAllPermissions 检查用户是否拥有所有权限
func (r *RBACRepository) HasAllPermissions(ctx context.Context, userID *domain.UserID, permissionCodes []string) (bool, error) {
	if len(permissionCodes) == 0 {
		return true, nil
	}

	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), permissionCodes, now).
		Distinct().
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check user all permissions: %w", err)
	}

	return int(count) == len(permissionCodes), nil
}

// ValidateUserPermission 验证用户权限
func (r *RBACRepository) ValidateUserPermission(ctx context.Context, userID *domain.UserID, resource domain.ResourceType, action domain.ActionType) (bool, error) {
	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.resource = ? AND permissions.action = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), string(resource), string(action), now).
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to validate user permission: %w", err)
	}

	return count > 0, nil
}

// ValidateUserPermissions 验证用户权限要求
func (r *RBACRepository) ValidateUserPermissions(ctx context.Context, userID *domain.UserID, requirements []domain.PermissionRequirement) (bool, error) {
	if len(requirements) == 0 {
		return true, nil
	}

	for _, req := range requirements {
		hasPermission, err := r.ValidateUserPermission(ctx, userID, req.Resource, req.Action)
		if err != nil {
			return false, err
		}

		if req.Required && !hasPermission {
			return false, nil
		}
	}

	return true, nil
}

// FindInheritedPermissions 查找继承权限（通过角色）
func (r *RBACRepository) FindInheritedPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 在当前实现中，所有权限都是通过角色继承的
	return r.FindUserPermissions(ctx, userID)
}

// FindDirectPermissions 查找直接权限
func (r *RBACRepository) FindDirectPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 在当前RBAC模型中，用户没有直接权限，所有权限都通过角色获得
	return []*domain.Permission{}, nil
}

// FindUsersWithPermission 查找拥有权限的用户
func (r *RBACRepository) FindUsersWithPermission(ctx context.Context, permissionCode string) ([]*domain.UserID, error) {
	var userIDs []string
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", permissionCode, now).
		Distinct().
		Pluck("user_roles.user_id", &userIDs).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find users with permission: %w", err)
	}

	result := make([]*domain.UserID, len(userIDs))
	for i, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %s: %w", userID, err)
		}
		result[i] = id
	}

	return result, nil
}

// FindUsersWithAnyPermission 查找拥有任一权限的用户
func (r *RBACRepository) FindUsersWithAnyPermission(ctx context.Context, permissionCodes []string) ([]*domain.UserID, error) {
	if len(permissionCodes) == 0 {
		return []*domain.UserID{}, nil
	}

	var userIDs []string
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", permissionCodes, now).
		Distinct().
		Pluck("user_roles.user_id", &userIDs).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find users with any permission: %w", err)
	}

	result := make([]*domain.UserID, len(userIDs))
	for i, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %s: %w", userID, err)
		}
		result[i] = id
	}

	return result, nil
}

// FindUsersWithAllPermissions 查找拥有所有权限的用户
func (r *RBACRepository) FindUsersWithAllPermissions(ctx context.Context, permissionCodes []string) ([]*domain.UserID, error) {
	if len(permissionCodes) == 0 {
		return []*domain.UserID{}, nil
	}

	// 使用子查询找到拥有所有权限的用户
	var userIDs []string
	now := time.Now().UnixMilli()

	subQuery := r.db.Model(&UserRoleModel{}).
		Select("user_roles.user_id").
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", permissionCodes, now).
		Group("user_roles.user_id").
		Having("COUNT(DISTINCT permissions.code) = ?", len(permissionCodes))

	err := r.db.WithContext(ctx).Table("(?) as sub", subQuery).Pluck("user_id", &userIDs).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find users with all permissions: %w", err)
	}

	result := make([]*domain.UserID, len(userIDs))
	for i, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %s: %w", userID, err)
		}
		result[i] = id
	}

	return result, nil
}

// CountUsersWithPermission 统计拥有权限的用户数量
func (r *RBACRepository) CountUsersWithPermission(ctx context.Context, permissionCode string) (int64, error) {
	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", permissionCode, now).
		Distinct("user_roles.user_id").
		Count(&count).Error

	if err != nil {
		return 0, fmt.Errorf("failed to count users with permission: %w", err)
	}

	return count, nil
}

// GetPermissionUsageStats 获取权限使用统计
func (r *RBACRepository) GetPermissionUsageStats(ctx context.Context) (map[string]int64, error) {
	type PermissionStat struct {
		Code  string `json:"code"`
		Count int64  `json:"count"`
	}

	var stats []PermissionStat
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&PermissionModel{}).
		Select("permissions.code, COUNT(DISTINCT user_roles.user_id) as count").
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.expires_at IS NULL OR user_roles.expires_at > ?", now).
		Group("permissions.code").
		Find(&stats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get permission usage stats: %w", err)
	}

	result := make(map[string]int64)
	for _, stat := range stats {
		result[stat.Code] = stat.Count
	}

	return result, nil
}

// GetUserPermissionSummary 获取用户权限摘要
func (r *RBACRepository) GetUserPermissionSummary(ctx context.Context, userID *domain.UserID) (*domain.UserPermissionSummary, error) {
	now := time.Now().UnixMilli()

	// 统计角色数量
	var totalRoles, activeRoles, expiredRoles int64

	// 总角色数
	err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("user_id = ?", userID.Value()).
		Count(&totalRoles).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count total roles: %w", err)
	}

	// 活跃角色数
	err = r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("user_id = ? AND (expires_at IS NULL OR expires_at > ?)", userID.Value(), now).
		Count(&activeRoles).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count active roles: %w", err)
	}

	// 过期角色数
	expiredRoles = totalRoles - activeRoles

	// 统计权限数量
	var totalPermissions int64
	err = r.db.WithContext(ctx).Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", userID.Value(), now).
		Distinct("permissions.id").
		Count(&totalPermissions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count total permissions: %w", err)
	}

	// 按资源统计权限
	type ResourceStat struct {
		Resource string `json:"resource"`
		Count    int64  `json:"count"`
	}

	var resourceStats []ResourceStat
	err = r.db.WithContext(ctx).Model(&PermissionModel{}).
		Select("permissions.resource, COUNT(DISTINCT permissions.id) as count").
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", userID.Value(), now).
		Group("permissions.resource").
		Find(&resourceStats).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get permissions by resource: %w", err)
	}

	permissionsByResource := make(map[string]int)
	for _, stat := range resourceStats {
		permissionsByResource[stat.Resource] = int(stat.Count)
	}

	return &domain.UserPermissionSummary{
		UserID:                userID,
		TotalRoles:            int(totalRoles),
		ActiveRoles:           int(activeRoles),
		ExpiredRoles:          int(expiredRoles),
		TotalPermissions:      int(totalPermissions),
		DirectPermissions:     0, // 在RBAC模型中没有直接权限
		InheritedPermissions:  int(totalPermissions),
		PermissionsByResource: permissionsByResource,
		LastUpdated:           time.Now(),
	}, nil
}

// ============================================================================
// 批量操作和优化查询方法
// ============================================================================

// BatchHasPermissions 批量检查用户权限
func (r *RBACRepository) BatchHasPermissions(ctx context.Context, userID *domain.UserID, permissionCodes []string) (map[string]bool, error) {
	if len(permissionCodes) == 0 {
		return make(map[string]bool), nil
	}

	result := make(map[string]bool)
	now := time.Now().UnixMilli()

	// 使用数组聚合查询优化批量权限检查
	var foundCodes []string
	err := r.db.WithContext(ctx).Raw(`
		SELECT DISTINCT p.code
		FROM user_roles ur
		INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
		INNER JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.user_id = ? 
		AND p.code = ANY(?)
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
	`, userID.Value(), permissionCodes, now).Scan(&foundCodes).Error

	if err != nil {
		return nil, fmt.Errorf("failed to batch check user permissions: %w", err)
	}

	// 初始化所有权限为false
	for _, code := range permissionCodes {
		result[code] = false
	}

	// 设置找到的权限为true
	for _, code := range foundCodes {
		result[code] = true
	}

	return result, nil
}

// FindUsersByPermissions 根据权限查找用户 - 优化版本
func (r *RBACRepository) FindUsersByPermissions(ctx context.Context, permissionCodes []string, requireAll bool) ([]*domain.UserID, error) {
	if len(permissionCodes) == 0 {
		return []*domain.UserID{}, nil
	}

	var userIDs []string
	now := time.Now().UnixMilli()

	var query string
	if requireAll {
		// 需要拥有所有权限
		query = `
			SELECT ur.user_id
			FROM user_roles ur
			INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
			INNER JOIN permissions p ON rp.permission_id = p.id
			WHERE p.code = ANY(?)
			AND (ur.expires_at IS NULL OR ur.expires_at > ?)
			GROUP BY ur.user_id
			HAVING COUNT(DISTINCT p.code) = ?
		`
		err := r.db.WithContext(ctx).Raw(query, permissionCodes, now, len(permissionCodes)).Scan(&userIDs).Error
		if err != nil {
			return nil, fmt.Errorf("failed to find users with all permissions: %w", err)
		}
	} else {
		// 需要拥有任一权限
		query = `
			SELECT DISTINCT ur.user_id
			FROM user_roles ur
			INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
			INNER JOIN permissions p ON rp.permission_id = p.id
			WHERE p.code = ANY(?)
			AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		`
		err := r.db.WithContext(ctx).Raw(query, permissionCodes, now).Scan(&userIDs).Error
		if err != nil {
			return nil, fmt.Errorf("failed to find users with any permissions: %w", err)
		}
	}

	result := make([]*domain.UserID, len(userIDs))
	for i, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %s: %w", userID, err)
		}
		result[i] = id
	}

	return result, nil
}

// GetUserPermissionSummaryOptimized 获取用户权限汇总 - 使用物化视图优化
func (r *RBACRepository) GetUserPermissionSummaryOptimized(ctx context.Context, userID *domain.UserID) (*domain.UserPermissionSummary, error) {
	type SummaryResult struct {
		TotalRoles           int                `json:"total_roles"`
		ActiveRoles          int                `json:"active_roles"`
		ExpiredRoles         int                `json:"expired_roles"`
		TotalPermissions     int                `json:"total_permissions"`
		DirectPermissions    int                `json:"direct_permissions"`
		InheritedPermissions int                `json:"inherited_permissions"`
		PermissionsByResource map[string]int    `json:"permissions_by_resource"`
	}

	var result SummaryResult
	now := time.Now().UnixMilli()

	// 查询用户角色统计
	err := r.db.WithContext(ctx).Raw(`
		SELECT 
			COUNT(*) as total_roles,
			COUNT(CASE WHEN expires_at IS NULL OR expires_at > ? THEN 1 END) as active_roles,
			COUNT(CASE WHEN expires_at IS NOT NULL AND expires_at <= ? THEN 1 END) as expired_roles
		FROM user_roles 
		WHERE user_id = ?
	`, now, now, userID.Value()).Scan(&result).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get user role summary: %w", err)
	}

	// 查询权限统计
	var permissionStats struct {
		TotalPermissions     int `json:"total_permissions"`
		InheritedPermissions int `json:"inherited_permissions"`
	}

	err = r.db.WithContext(ctx).Raw(`
		SELECT 
			COUNT(DISTINCT p.id) as total_permissions,
			COUNT(DISTINCT p.id) as inherited_permissions
		FROM user_roles ur
		INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
		INNER JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.user_id = ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
	`, userID.Value(), now).Scan(&permissionStats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get user permission stats: %w", err)
	}

	result.TotalPermissions = permissionStats.TotalPermissions
	result.InheritedPermissions = permissionStats.InheritedPermissions
	result.DirectPermissions = 0 // 当前系统不支持直接权限分配

	// 查询按资源分组的权限统计
	type ResourcePermission struct {
		Resource string `json:"resource"`
		Count    int    `json:"count"`
	}

	var resourcePermissions []ResourcePermission
	err = r.db.WithContext(ctx).Raw(`
		SELECT 
			p.resource,
			COUNT(DISTINCT p.id) as count
		FROM user_roles ur
		INNER JOIN role_permissions rp ON ur.role_id = rp.role_id
		INNER JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.user_id = ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		GROUP BY p.resource
	`, userID.Value(), now).Scan(&resourcePermissions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get resource permission stats: %w", err)
	}

	result.PermissionsByResource = make(map[string]int)
	for _, rp := range resourcePermissions {
		result.PermissionsByResource[rp.Resource] = rp.Count
	}

	return &domain.UserPermissionSummary{
		UserID:                userID,
		TotalRoles:           result.TotalRoles,
		ActiveRoles:          result.ActiveRoles,
		ExpiredRoles:         result.ExpiredRoles,
		TotalPermissions:     result.TotalPermissions,
		DirectPermissions:    result.DirectPermissions,
		InheritedPermissions: result.InheritedPermissions,
		PermissionsByResource: result.PermissionsByResource,
		LastUpdated:          time.Now(),
	}, nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (r *RBACRepository) RefreshUserPermissionCache(ctx context.Context) error {
	err := r.db.WithContext(ctx).Exec("SELECT refresh_user_permission_summary()").Error
	if err != nil {
		return fmt.Errorf("failed to refresh user permission cache: %w", err)
	}
	return nil
}

// GetPermissionUsageStatsOptimized 获取权限使用统计 - 优化版本
func (r *RBACRepository) GetPermissionUsageStatsOptimized(ctx context.Context) (map[string]int64, error) {
	type UsageStats struct {
		PermissionCode string `json:"permission_code"`
		UserCount      int64  `json:"user_count"`
	}

	var stats []UsageStats
	err := r.db.WithContext(ctx).Raw(`
		SELECT 
			p.code as permission_code,
			COUNT(DISTINCT ur.user_id) as user_count
		FROM permissions p
		LEFT JOIN role_permissions rp ON p.id = rp.permission_id
		LEFT JOIN user_roles ur ON rp.role_id = ur.role_id 
			AND (ur.expires_at IS NULL OR ur.expires_at > EXTRACT(EPOCH FROM NOW()) * 1000)
		GROUP BY p.code
		ORDER BY user_count DESC
	`).Scan(&stats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get permission usage stats: %w", err)
	}

	result := make(map[string]int64)
	for _, stat := range stats {
		result[stat.PermissionCode] = stat.UserCount
	}

	return result, nil
}

// GetActiveUsers 获取活跃用户列表（基于用户角色）
func (r *RBACRepository) GetActiveUsers(ctx context.Context, limit int) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Group("user_id").
		Order("assigned_at DESC").
		Limit(limit).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get active users: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// GetCommonRoles 获取常用角色列表（基于使用频率）
func (r *RBACRepository) GetCommonRoles(ctx context.Context, limit int) ([]*domain.Role, error) {
	var models []RoleModel
	now := time.Now().UnixMilli()

	// 根据角色的用户数量排序，获取最常用的角色
	err := r.db.WithContext(ctx).
		Select("roles.*, COUNT(user_roles.user_id) as user_count").
		Joins("LEFT JOIN user_roles ON roles.id = user_roles.role_id AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)", now).
		Where("roles.is_active = ?", true).
		Group("roles.id").
		Order("user_count DESC").
		Limit(limit).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get common roles: %w", err)
	}

	return r.modelsToRoles(models)
}

// ============================================================================
// 事务仓储实现
// ============================================================================

// BeginTransaction 开始事务
func (r *RBACRepository) BeginTransaction(ctx context.Context) (domain.Transaction, error) {
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", tx.Error)
	}

	return &GormTransaction{
		tx:  tx,
		ctx: ctx,
	}, nil
}

// WithTransaction 在事务中执行操作
func (r *RBACRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx domain.Transaction) error) error {
	tx, err := r.BeginTransaction(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(ctx, tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("transaction error: %w, rollback error: %v", err, rbErr)
		}
		return err
	}

	return tx.Commit()
}

// GormTransaction GORM事务实现
type GormTransaction struct {
	tx  *gorm.DB
	ctx context.Context
}

// Commit 提交事务
func (t *GormTransaction) Commit() error {
	return t.tx.Commit().Error
}

// Rollback 回滚事务
func (t *GormTransaction) Rollback() error {
	return t.tx.Rollback().Error
}

// Context 获取上下文
func (t *GormTransaction) Context() context.Context {
	return t.ctx
}

// ==========================================================================
// 转换函数
// ============================================================================

// roleToModel 将角色领域对象转换为数据模型
func (r *RBACRepository) roleToModel(role *domain.Role) *RoleModel {
	return &RoleModel{
		ID:          role.RoleID().Value(),
		Name:        role.Name(),
		Description: role.Description(),
		IsActive:    role.IsActive(),
		CreatedAt:   role.CreatedAt().UnixMilli(),
		UpdatedAt:   role.UpdatedAt().UnixMilli(),
	}
}

// modelToRole 将数据模型转换为角色领域对象
func (r *RBACRepository) modelToRole(model *RoleModel) (*domain.Role, error) {
	// 查询角色权限
	var permissionIDs []string
	err := r.db.Model(&RolePermissionModel{}).
		Where("role_id = ?", model.ID).
		Pluck("permission_id", &permissionIDs).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load role permissions: %w", err)
	}

	createdAt := time.UnixMilli(model.CreatedAt)
	updatedAt := time.UnixMilli(model.UpdatedAt)

	return domain.NewRoleFromRepository(
		model.ID,
		model.Name,
		model.Description,
		permissionIDs,
		model.IsActive,
		createdAt,
		updatedAt,
	)
}

// modelsToRoles 批量转换角色模型
func (r *RBACRepository) modelsToRoles(models []RoleModel) ([]*domain.Role, error) {
	roles := make([]*domain.Role, len(models))
	for i, model := range models {
		role, err := r.modelToRole(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert role model %s: %w", model.ID, err)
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
		Resource:    string(permission.Resource()),
		Action:      string(permission.Action()),
		Description: permission.Description(),
		CreatedAt:   permission.CreatedAt().UnixMilli(),
	}
}

// modelToPermission 将数据模型转换为权限领域对象
func (r *RBACRepository) modelToPermission(model *PermissionModel) (*domain.Permission, error) {
	createdAt := time.UnixMilli(model.CreatedAt)

	return domain.NewPermissionFromRepository(
		model.ID,
		model.Code,
		model.Name,
		model.Description,
		model.Resource,
		model.Action,
		createdAt,
	)
}

// modelsToPermissions 批量转换权限模型
func (r *RBACRepository) modelsToPermissions(models []PermissionModel) ([]*domain.Permission, error) {
	permissions := make([]*domain.Permission, len(models))
	for i, model := range models {
		permission, err := r.modelToPermission(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert permission model %s: %w", model.ID, err)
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
	}

	if expiresAt := userRole.ExpiresAt(); expiresAt != nil {
		timestamp := expiresAt.UnixMilli()
		model.ExpiresAt = &timestamp
	}

	return model
}

// modelToUserRole 将数据模型转换为用户角色领域对象
func (r *RBACRepository) modelToUserRole(model *UserRoleModel) (*domain.UserRole, error) {
	assignedAt := time.UnixMilli(model.AssignedAt)

	var expiresAt *time.Time
	if model.ExpiresAt != nil {
		t := time.UnixMilli(*model.ExpiresAt)
		expiresAt = &t
	}

	return domain.NewUserRoleFromRepository(
		model.ID,
		model.UserID,
		model.RoleID,
		model.AssignedBy,
		assignedAt,
		expiresAt,
	)
}

// modelsToUserRoles 批量转换用户角色模型
func (r *RBACRepository) modelsToUserRoles(models []UserRoleModel) ([]*domain.UserRole, error) {
	userRoles := make([]*domain.UserRole, len(models))
	for i, model := range models {
		userRole, err := r.modelToUserRole(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert user role model %s: %w", model.ID, err)
		}
		userRoles[i] = userRole
	}
	return userRoles, nil
}
