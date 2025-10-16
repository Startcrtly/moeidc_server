package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"

	"gorm.io/gorm"
)

// ============================================================================
// 用户角色仓储实现
// ============================================================================

// SaveUserRole 保存用户角色
func (r *RBACRepository) SaveUserRole(ctx context.Context, userRole *domain.UserRole) error {
	model := r.userRoleToModel(userRole)

	// 检查是否存在
	var existing UserRoleModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 创建新记录
		if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
			if strings.Contains(createErr.Error(), "Duplicate entry") || strings.Contains(createErr.Error(), "UNIQUE constraint") {
				return sharedDomain.NewBusinessRuleError("user role assignment already exists")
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

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("user role")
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
		return sharedDomain.NewNotFoundError("user role")
	}

	return nil
}

// FindUserRoleByUserAndRole 根据用户和角色查找用户角色
func (r *RBACRepository) FindUserRoleByUserAndRole(ctx context.Context, userID *domain.UserID, roleID *domain.RoleID) (*domain.UserRole, error) {
	var model UserRoleModel
	err := r.db.WithContext(ctx).Where("user_id = ? AND role_id = ?", userID.Value(), roleID.Value()).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("user role")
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
		return sharedDomain.NewNotFoundError("user role")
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

			if errors.Is(err, gorm.ErrRecordNotFound) {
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
