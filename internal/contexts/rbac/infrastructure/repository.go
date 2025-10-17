package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/contexts/auth/application"
	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure/persistence"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RBACRepository RBAC仓储实现
type RBACRepository struct {
	db                *gorm.DB
	queryOptimizer    *persistence.PostgreSQL18QueryOptimizer
	returningExecutor *persistence.PostgreSQL18ReturningExecutor
	auditLogger       *persistence.AuditLogger
	tracker           *persistence.DataModificationTracker
}

// 确保RBACRepository实现了domain.RBACRepository接口
var _ domain.RBACRepository = (*RBACRepository)(nil)

// NewRBACRepository 创建RBAC仓储
func NewRBACRepository(db *gorm.DB) *RBACRepository {
	return NewRBACRepositoryWithConfig(db, persistence.GetDefaultPostgreSQL18Config())
}

// NewRBACRepositoryWithConfig 创建带配置的RBAC仓储
func NewRBACRepositoryWithConfig(db *gorm.DB, config *persistence.PostgreSQL18Config) *RBACRepository {
	// Create PostgreSQL 18 components
	queryOptimizer, err := persistence.NewPostgreSQL18QueryOptimizer(db, config)
	if err != nil {
		// Log error but continue with basic functionality
		fmt.Printf("Warning: failed to create query optimizer: %v\n", err)
	}

	returningExecutor, err := persistence.NewPostgreSQL18ReturningExecutor(db, config)
	if err != nil {
		// Log error but continue with basic functionality
		fmt.Printf("Warning: failed to create returning executor: %v\n", err)
	}

	var auditLogger *persistence.AuditLogger
	var tracker *persistence.DataModificationTracker

	if returningExecutor != nil {
		auditLogger = persistence.NewAuditLogger(returningExecutor, db)
		tracker = persistence.NewDataModificationTracker(returningExecutor, auditLogger)
	}

	return &RBACRepository{
		db:                db,
		queryOptimizer:    queryOptimizer,
		returningExecutor: returningExecutor,
		auditLogger:       auditLogger,
		tracker:           tracker,
	}
}

// SaveRole 保存角色
func (r *RBACRepository) SaveRole(ctx context.Context, role *domain.Role) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		model := r.roleToModel(role)

		// 检查是否存在
		var existing RoleModel
		err := tx.Where("id = ?", model.ID).First(&existing).Error

		// 提取用户上下文信息用于审计
		userContext := r.extractUserContext(ctx)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 创建新记录 - Use RETURNING NEW for INSERT
			if r.tracker != nil {
				data := map[string]interface{}{
					"id":          model.ID,
					"name":        model.Name,
					"description": model.Description,
					"is_active":   model.IsActive,
					"created_at":  model.CreatedAt,
					"updated_at":  model.UpdatedAt,
					"version":     model.Version,
				}

				result, trackErr := r.tracker.TrackInsert(ctx, "roles", data, userContext)
				if trackErr != nil {
					// Fall back to standard GORM create
					if createErr := tx.Create(model).Error; createErr != nil {
						return fmt.Errorf("failed to create role: %w", createErr)
					}
				} else {
					// Log the audit result
					fmt.Printf("Role created with audit: %d rows affected\n", result.RowsAffected)
				}
			} else {
				// Standard GORM create
				if createErr := tx.Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create role: %w", createErr)
				}
			}
		} else if err != nil {
			return fmt.Errorf("failed to check existing role: %w", err)
		} else {
			// 更新现有记录 - Use RETURNING OLD, NEW for UPDATE
			if r.tracker != nil {
				updates := map[string]interface{}{
					"name":        model.Name,
					"description": model.Description,
					"is_active":   model.IsActive,
					"updated_at":  model.UpdatedAt,
					"version":     model.Version,
				}

				result, trackErr := r.tracker.TrackUpdate(ctx, "roles", updates, "id = $1", []interface{}{model.ID}, userContext)
				if trackErr != nil {
					// Fall back to standard GORM update
					if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
						return fmt.Errorf("failed to update role: %w", updateErr)
					}
				} else {
					// Log the audit result
					fmt.Printf("Role updated with audit: %d rows affected\n", result.RowsAffected)
				}
			} else {
				// Standard GORM update
				if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update role: %w", updateErr)
				}
			}
		}

		// 保存角色权限关联
		// 先删除现有的权限关联 - Use RETURNING OLD for DELETE
		if r.tracker != nil {
			result, trackErr := r.tracker.TrackDelete(ctx, "role_permissions", "role_id = $1", []interface{}{model.ID}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM delete
				if err := tx.Where("role_id = ?", model.ID).Delete(&RolePermissionModel{}).Error; err != nil {
					return fmt.Errorf("failed to delete existing role permissions: %w", err)
				}
			} else {
				fmt.Printf("Role permissions deleted with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM delete
			if err := tx.Where("role_id = ?", model.ID).Delete(&RolePermissionModel{}).Error; err != nil {
				return fmt.Errorf("failed to delete existing role permissions: %w", err)
			}
		}

		// 添加新的权限关联 - Use RETURNING NEW for INSERT
		permissions := role.Permissions()
		for _, permissionID := range permissions {
			rolePermission := &RolePermissionModel{
				RoleID:       model.ID,
				PermissionID: permissionID.Value(),
				AssignedAt:   time.Now().UnixMilli(),
			}

			if r.tracker != nil {
				data := map[string]interface{}{
					"role_id":       rolePermission.RoleID,
					"permission_id": rolePermission.PermissionID,
					"assigned_at":   rolePermission.AssignedAt,
				}

				result, trackErr := r.tracker.TrackInsert(ctx, "role_permissions", data, userContext)
				if trackErr != nil {
					// Fall back to standard GORM create
					if err := tx.Create(rolePermission).Error; err != nil {
						return fmt.Errorf("failed to create role permission: %w", err)
					}
				} else {
					fmt.Printf("Role permission created with audit: %d rows affected\n", result.RowsAffected)
				}
			} else {
				// Standard GORM create
				if err := tx.Create(rolePermission).Error; err != nil {
					return fmt.Errorf("failed to create role permission: %w", err)
				}
			}
		}

		return nil
	})
}

// FindRoleByID 根据ID查找角色
func (r *RBACRepository) FindRoleByID(ctx context.Context, id *domain.RoleID) (*domain.Role, error) {
	var model RoleModel
	err := r.db.WithContext(ctx).Where("id = ?", id.Value()).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("role")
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

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("role")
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
		// 提取用户上下文信息用于审计
		userContext := r.extractUserContext(ctx)

		// 先删除角色权限关联 - Use RETURNING OLD for DELETE
		if r.tracker != nil {
			result, trackErr := r.tracker.TrackDelete(ctx, "role_permissions", "role_id = $1", []interface{}{id.Value()}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM delete
				if err := tx.Where("role_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
					return fmt.Errorf("failed to delete role permissions: %w", err)
				}
			} else {
				fmt.Printf("Role permissions deleted with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM delete
			if err := tx.Where("role_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
				return fmt.Errorf("failed to delete role permissions: %w", err)
			}
		}

		// 删除角色 - Use RETURNING OLD for DELETE
		if r.tracker != nil {
			result, trackErr := r.tracker.TrackDelete(ctx, "roles", "id = $1", []interface{}{id.Value()}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM delete
				result := tx.Delete(&RoleModel{}, "id = ?", id.Value())
				if result.Error != nil {
					return fmt.Errorf("failed to delete role: %w", result.Error)
				}
				if result.RowsAffected == 0 {
					return sharedDomain.NewNotFoundError("role")
				}
			} else {
				fmt.Printf("Role deleted with audit: %d rows affected\n", result.RowsAffected)
				if result.RowsAffected == 0 {
					return sharedDomain.NewNotFoundError("role")
				}
			}
		} else {
			// Standard GORM delete
			result := tx.Delete(&RoleModel{}, "id = ?", id.Value())
			if result.Error != nil {
				return fmt.Errorf("failed to delete role: %w", result.Error)
			}
			if result.RowsAffected == 0 {
				return sharedDomain.NewNotFoundError("role")
			}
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
			return sharedDomain.NewBusinessRuleError("permission already assigned to role")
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
		return sharedDomain.NewNotFoundError("role permission")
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

			if errors.Is(err, gorm.ErrRecordNotFound) {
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

// GetActiveUsers 获取活跃用户（预热相关查询）
func (r *RBACRepository) GetActiveUsers(ctx context.Context, limit int) ([]*domain.UserRole, error) {
	var models []UserRoleModel
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order("assigned_at DESC").
		Limit(limit).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get active users: %w", err)
	}

	return r.modelsToUserRoles(models)
}

// GetCommonRoles 获取常用角色（预热相关查询）
func (r *RBACRepository) GetCommonRoles(ctx context.Context, limit int) ([]*domain.Role, error) {
	var models []RoleModel
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("created_at DESC").
		Limit(limit).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get common roles: %w", err)
	}

	return r.modelsToRoles(models)
}

// ============================================================================
// 权限仓储实现
// ============================================================================

// SavePermission 保存权限
func (r *RBACRepository) SavePermission(ctx context.Context, permission *domain.Permission) error {
	model := r.permissionToModel(permission)

	// 提取用户上下文信息用于审计
	userContext := r.extractUserContext(ctx)

	// 检查是否存在
	var existing PermissionModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 创建新记录 - Use RETURNING NEW for INSERT
		if r.tracker != nil {
			data := map[string]interface{}{
				"id":          model.ID,
				"code":        model.Code,
				"name":        model.Name,
				"description": model.Description,
				"resource":    model.Resource,
				"action":      model.Action,
				"created_at":  model.CreatedAt,
			}

			result, trackErr := r.tracker.TrackInsert(ctx, "permissions", data, userContext)
			if trackErr != nil {
				// Fall back to standard GORM create
				if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create permission: %w", createErr)
				}
			} else {
				// Log the audit result
				fmt.Printf("Permission created with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM create
			if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
				return fmt.Errorf("failed to create permission: %w", createErr)
			}
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing permission: %w", err)
	} else {
		// 更新现有记录 - Use RETURNING OLD, NEW for UPDATE
		if r.tracker != nil {
			updates := map[string]interface{}{
				"code":        model.Code,
				"name":        model.Name,
				"description": model.Description,
				"resource":    model.Resource,
				"action":      model.Action,
			}

			result, trackErr := r.tracker.TrackUpdate(ctx, "permissions", updates, "id = $1", []interface{}{model.ID}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM update
				if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update permission: %w", updateErr)
				}
			} else {
				// Log the audit result
				fmt.Printf("Permission updated with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM update
			if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
				return fmt.Errorf("failed to update permission: %w", updateErr)
			}
		}
	}

	return nil
}

// FindPermissionByID 根据ID查找权限
func (r *RBACRepository) FindPermissionByID(ctx context.Context, id *domain.PermissionID) (*domain.Permission, error) {
	var model PermissionModel
	err := r.db.WithContext(ctx).Where("id = ?", id.Value()).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("permission")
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

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("permission")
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
		// 提取用户上下文信息用于审计
		userContext := r.extractUserContext(ctx)

		// 先删除角色权限关联 - Use RETURNING OLD for DELETE
		if r.tracker != nil {
			result, trackErr := r.tracker.TrackDelete(ctx, "role_permissions", "permission_id = $1", []interface{}{id.Value()}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM delete
				if err := tx.Where("permission_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
					return fmt.Errorf("failed to delete role permissions: %w", err)
				}
			} else {
				fmt.Printf("Role permissions deleted with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM delete
			if err := tx.Where("permission_id = ?", id.Value()).Delete(&RolePermissionModel{}).Error; err != nil {
				return fmt.Errorf("failed to delete role permissions: %w", err)
			}
		}

		// 删除权限 - Use RETURNING OLD for DELETE
		if r.tracker != nil {
			result, trackErr := r.tracker.TrackDelete(ctx, "permissions", "id = $1", []interface{}{id.Value()}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM delete
				result := tx.Delete(&PermissionModel{}, "id = ?", id.Value())
				if result.Error != nil {
					return fmt.Errorf("failed to delete permission: %w", result.Error)
				}
				if result.RowsAffected == 0 {
					return sharedDomain.NewNotFoundError("permission")
				}
			} else {
				fmt.Printf("Permission deleted with audit: %d rows affected\n", result.RowsAffected)
				if result.RowsAffected == 0 {
					return sharedDomain.NewNotFoundError("permission")
				}
			}
		} else {
			// Standard GORM delete
			result := tx.Delete(&PermissionModel{}, "id = ?", id.Value())
			if result.Error != nil {
				return fmt.Errorf("failed to delete permission: %w", result.Error)
			}
			if result.RowsAffected == 0 {
				return sharedDomain.NewNotFoundError("permission")
			}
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

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("permission")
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

			if errors.Is(err, gorm.ErrRecordNotFound) {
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
// 权限查询仓储实现
// ============================================================================

// FindUserPermissions 查找用户权限 (使用 PostgreSQL 18 跳跃扫描优化)
func (r *RBACRepository) FindUserPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 使用优化后的索引结构，PostgreSQL 18跳跃扫描会自动优化这些JOIN查询
	var permissions []PermissionModel
	err := r.db.WithContext(ctx).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), time.Now().UnixMilli()).
		Distinct().
		Find(&permissions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user permissions: %w", err)
	}

	return r.modelsToPermissions(permissions)
}

// FindUserPermissionCodes 查找用户权限代码
func (r *RBACRepository) FindUserPermissionCodes(ctx context.Context, userID *domain.UserID) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), time.Now().UnixMilli()).
		Distinct().
		Pluck("code", &codes).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user permission codes: %w", err)
	}

	return codes, nil
}

// HasPermission 检查用户是否拥有指定权限 (使用 PostgreSQL 18 跳跃扫描优化)
func (r *RBACRepository) HasPermission(ctx context.Context, userID *domain.UserID, permissionCode string) (bool, error) {
	// 使用优化后的索引结构，PostgreSQL 18跳跃扫描会自动优化权限检查查询
	var count int64
	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.code = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), permissionCode, time.Now().UnixMilli()).
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check user permission: %w", err)
	}

	return count > 0, nil
}

// HasAnyPermission 检查用户是否拥有任意一个权限
func (r *RBACRepository) HasAnyPermission(ctx context.Context, userID *domain.UserID, permissionCodes []string) (bool, error) {
	if len(permissionCodes) == 0 {
		return false, nil
	}

	var count int64
	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), permissionCodes, time.Now().UnixMilli()).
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
	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), permissionCodes, time.Now().UnixMilli()).
		Distinct().
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check user all permissions: %w", err)
	}

	return count == int64(len(permissionCodes)), nil
}

// ValidateUserPermission 验证用户权限
func (r *RBACRepository) ValidateUserPermission(ctx context.Context, userID *domain.UserID, resource domain.ResourceType, action domain.ActionType) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND permissions.resource = ? AND permissions.action = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), string(resource), string(action), time.Now().UnixMilli()).
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to validate user permission: %w", err)
	}

	return count > 0, nil
}

// ValidateUserPermissions 验证用户多个权限
func (r *RBACRepository) ValidateUserPermissions(ctx context.Context, userID *domain.UserID, requirements []domain.PermissionRequirement) (bool, error) {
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

// FindInheritedPermissions 查找继承的权限
func (r *RBACRepository) FindInheritedPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 对于当前实现，所有权限都是通过角色继承的
	return r.FindUserPermissions(ctx, userID)
}

// FindDirectPermissions 查找直接权限
func (r *RBACRepository) FindDirectPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 当前实现不支持直接权限分配，返回空列表
	return []*domain.Permission{}, nil
}

// FindUsersWithPermission 查找拥有指定权限的用户
func (r *RBACRepository) FindUsersWithPermission(ctx context.Context, permissionCode string) ([]*domain.UserID, error) {
	var userIDs []string
	err := r.db.WithContext(ctx).
		Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			permissionCode, time.Now().UnixMilli()).
		Distinct().
		Pluck("user_id", &userIDs).Error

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

// FindUsersWithAnyPermission 查找拥有任意权限的用户
func (r *RBACRepository) FindUsersWithAnyPermission(ctx context.Context, permissionCodes []string) ([]*domain.UserID, error) {
	if len(permissionCodes) == 0 {
		return []*domain.UserID{}, nil
	}

	var userIDs []string
	err := r.db.WithContext(ctx).
		Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code IN ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			permissionCodes, time.Now().UnixMilli()).
		Distinct().
		Pluck("user_id", &userIDs).Error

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

	// 这个查询比较复杂，需要确保用户拥有所有指定的权限
	var userIDs []string
	err := r.db.WithContext(ctx).Raw(`
		SELECT user_id 
		FROM user_roles ur
		JOIN role_permissions rp ON ur.role_id = rp.role_id
		JOIN permissions p ON rp.permission_id = p.id
		WHERE p.code IN ? 
		AND (ur.expires_at IS NULL OR ur.expires_at > ?)
		GROUP BY user_id
		HAVING COUNT(DISTINCT p.code) = ?
	`, permissionCodes, time.Now().UnixMilli(), len(permissionCodes)).Pluck("user_id", &userIDs).Error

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
	err := r.db.WithContext(ctx).
		Model(&UserRoleModel{}).
		Joins("JOIN role_permissions ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN permissions ON role_permissions.permission_id = permissions.id").
		Where("permissions.code = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			permissionCode, time.Now().UnixMilli()).
		Distinct("user_id").
		Count(&count).Error

	if err != nil {
		return 0, fmt.Errorf("failed to count users with permission: %w", err)
	}

	return count, nil
}

// GetPermissionUsageStats 获取权限使用统计
func (r *RBACRepository) GetPermissionUsageStats(ctx context.Context) (map[string]int64, error) {
	var stats []struct {
		Code  string `json:"code"`
		Count int64  `json:"count"`
	}

	err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Select("permissions.code, COUNT(DISTINCT user_roles.user_id) as count").
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.expires_at IS NULL OR user_roles.expires_at > ?", time.Now().UnixMilli()).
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
	summary := &domain.UserPermissionSummary{
		UserID:                userID,
		PermissionsByResource: make(map[string]int),
		LastUpdated:           time.Now(),
	}

	// 统计角色数量
	var totalRoles, activeRoles, expiredRoles int64
	now := time.Now().UnixMilli()

	// 总角色数
	if err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("user_id = ?", userID.Value()).
		Count(&totalRoles).Error; err != nil {
		return nil, fmt.Errorf("failed to count total roles: %w", err)
	}

	// 活跃角色数
	if err := r.db.WithContext(ctx).Model(&UserRoleModel{}).
		Where("user_id = ? AND (expires_at IS NULL OR expires_at > ?)", userID.Value(), now).
		Count(&activeRoles).Error; err != nil {
		return nil, fmt.Errorf("failed to count active roles: %w", err)
	}

	expiredRoles = totalRoles - activeRoles

	// 统计权限数量
	var totalPermissions int64
	if err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), now).
		Distinct().
		Count(&totalPermissions).Error; err != nil {
		return nil, fmt.Errorf("failed to count total permissions: %w", err)
	}

	// 按资源统计权限
	var resourceStats []struct {
		Resource string `json:"resource"`
		Count    int64  `json:"count"`
	}

	if err := r.db.WithContext(ctx).
		Model(&PermissionModel{}).
		Select("permissions.resource, COUNT(DISTINCT permissions.id) as count").
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Joins("JOIN user_roles ON role_permissions.role_id = user_roles.role_id").
		Where("user_roles.user_id = ? AND (user_roles.expires_at IS NULL OR user_roles.expires_at > ?)",
			userID.Value(), now).
		Group("permissions.resource").
		Find(&resourceStats).Error; err != nil {
		return nil, fmt.Errorf("failed to get resource stats: %w", err)
	}

	for _, stat := range resourceStats {
		summary.PermissionsByResource[stat.Resource] = int(stat.Count)
	}

	summary.TotalRoles = int(totalRoles)
	summary.ActiveRoles = int(activeRoles)
	summary.ExpiredRoles = int(expiredRoles)
	summary.TotalPermissions = int(totalPermissions)
	summary.InheritedPermissions = int(totalPermissions) // 所有权限都是继承的
	summary.DirectPermissions = 0                        // 不支持直接权限

	return summary, nil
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

	return &gormTransaction{tx: tx}, nil
}

// WithTransaction 在事务中执行操作
func (r *RBACRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx domain.Transaction) error) error {
	tx, err := r.BeginTransaction(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if r := recover(); r != nil {
			err := tx.Rollback()
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	if err := fn(ctx, tx); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return fmt.Errorf("transaction failed: %w, rollback failed: %v", err, rollbackErr)
		}
		return err
	}

	return tx.Commit()
}

// gormTransaction GORM事务实现
type gormTransaction struct {
	tx *gorm.DB
}

// Commit 提交事务
func (t *gormTransaction) Commit() error {
	if err := t.tx.Commit().Error; err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// Rollback 回滚事务
func (t *gormTransaction) Rollback() error {
	if err := t.tx.Rollback().Error; err != nil {
		return fmt.Errorf("failed to rollback transaction: %w", err)
	}
	return nil
}

// Context 获取事务上下文
func (t *gormTransaction) Context() context.Context {
	return t.tx.Statement.Context
}

// FindUserRoleNames 获取用户角色名称列表
func (r *RBACRepository) FindUserRoleNames(ctx context.Context, userID *domain.UserID) ([]string, error) {
	var roleNames []string
	err := r.db.WithContext(ctx).
		Table("roles r").
		Select("r.name").
		Joins("JOIN user_roles ur ON r.id = ur.role_id").
		Where("ur.user_id = ? AND r.is_active = ? AND (ur.expires_at IS NULL OR ur.expires_at > ?)",
			userID.Value(), true, time.Now().UnixMilli()).
		Pluck("name", &roleNames).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find user role names: %w", err)
	}

	return roleNames, nil
}

// FindRolesGrantingPermission 查找授予指定权限的角色列表
func (r *RBACRepository) FindRolesGrantingPermission(ctx context.Context, userID *domain.UserID, permission string) ([]string, error) {
	var roleNames []string
	err := r.db.WithContext(ctx).
		Table("roles r").
		Select("r.name").
		Joins("JOIN user_roles ur ON r.id = ur.role_id").
		Joins("JOIN role_permissions rp ON r.id = rp.role_id").
		Joins("JOIN permissions p ON rp.permission_id = p.id").
		Where("ur.user_id = ? AND p.code = ? AND r.is_active = ? AND (ur.expires_at IS NULL OR ur.expires_at > ?)",
			userID.Value(), permission, true, time.Now().UnixMilli()).
		Pluck("name", &roleNames).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find roles granting permission: %w", err)
	}

	return roleNames, nil
}

// ============================================================================
// 辅助方法
// ============================================================================

// extractUserContext 从上下文中提取用户信息用于审计
func (r *RBACRepository) extractUserContext(ctx context.Context) map[string]string {
	userContext := map[string]string{
		"user_id":    "system",
		"ip_address": "127.0.0.1",
		"user_agent": "system",
	}

	// 尝试从上下文中提取Gin上下文
	if ginCtx, ok := ctx.Value("gin_context").(*gin.Context); ok {
		// 提取用户ID
		if userID := application.GetCurrentUserID(ginCtx); userID != "" {
			userContext["user_id"] = userID
		}

		// 提取客户端信息
		clientInfo := application.ExtractClientInfo(ginCtx)
		if clientInfo.IPAddress != "" {
			userContext["ip_address"] = clientInfo.IPAddress
		}
		if clientInfo.UserAgent != "" {
			userContext["user_agent"] = clientInfo.UserAgent
		}
	}

	// 尝试从标准上下文值中提取
	if userID := ctx.Value("user_id"); userID != nil {
		if userIDStr, ok := userID.(string); ok && userIDStr != "" {
			userContext["user_id"] = userIDStr
		}
	}

	if clientIP := ctx.Value("client_ip"); clientIP != nil {
		if clientIPStr, ok := clientIP.(string); ok && clientIPStr != "" {
			userContext["ip_address"] = clientIPStr
		}
	}

	if userAgent := ctx.Value("user_agent"); userAgent != nil {
		if userAgentStr, ok := userAgent.(string); ok && userAgentStr != "" {
			userContext["user_agent"] = userAgentStr
		}
	}

	return userContext
}
