package persistence

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// RBACSeeder RBAC数据初始化器
type RBACSeeder struct {
	rbacRepo domain.RBACRepository
	logger   logging.Logger
}

// NewRBACSeeder 创建RBAC数据初始化器
func NewRBACSeeder(rbacRepo domain.RBACRepository, logger logging.Logger) *RBACSeeder {
	return &RBACSeeder{
		rbacRepo: rbacRepo,
		logger:   logger,
	}
}

// SeedDefaultData 初始化默认数据
func (s *RBACSeeder) SeedDefaultData(ctx context.Context) error {
	s.logger.Info("Starting RBAC data seeding")

	// 创建默认权限
	permissions, err := s.createDefaultPermissions(ctx)
	if err != nil {
		return fmt.Errorf("failed to create default permissions: %w", err)
	}

	// 创建默认角色
	roles, err := s.createDefaultRoles(ctx)
	if err != nil {
		return fmt.Errorf("failed to create default roles: %w", err)
	}

	// 分配权限给角色
	if err := s.assignPermissionsToRoles(ctx, roles, permissions); err != nil {
		return fmt.Errorf("failed to assign permissions to roles: %w", err)
	}

	s.logger.Info("RBAC data seeding completed successfully")
	return nil
}

// createDefaultPermissions 创建默认权限
func (s *RBACSeeder) createDefaultPermissions(ctx context.Context) (map[string]*domain.Permission, error) {
	s.logger.Info("Creating default permissions")

	permissions := make(map[string]*domain.Permission)

	// 定义默认权限列表
	defaultPermissions := []struct {
		code        string
		name        string
		description string
		resource    domain.ResourceType
		action      domain.ActionType
	}{
		// RBAC权限管理
		{"rbac:role:create", "创建角色", "允许创建新角色", domain.ResourceTypeRole, domain.ActionTypeCreate},
		{"rbac:role:read", "查看角色", "允许查看角色信息", domain.ResourceTypeRole, domain.ActionTypeRead},
		{"rbac:role:update", "更新角色", "允许更新角色信息", domain.ResourceTypeRole, domain.ActionTypeUpdate},
		{"rbac:role:delete", "删除角色", "允许删除角色", domain.ResourceTypeRole, domain.ActionTypeDelete},
		{"rbac:role:manage", "管理角色权限", "允许为角色分配或移除权限", domain.ResourceTypeRole, domain.ActionTypeManage},

		{"rbac:permission:create", "创建权限", "允许创建新权限", domain.ResourceTypePermission, domain.ActionTypeCreate},
		{"rbac:permission:read", "查看权限", "允许查看权限信息", domain.ResourceTypePermission, domain.ActionTypeRead},
		{"rbac:permission:update", "更新权限", "允许更新权限信息", domain.ResourceTypePermission, domain.ActionTypeUpdate},
		{"rbac:permission:delete", "删除权限", "允许删除权限", domain.ResourceTypePermission, domain.ActionTypeDelete},

		{"rbac:user_role:assign", "分配用户角色", "允许为用户分配角色", domain.ResourceTypeUserRole, domain.ActionTypeAssign},
		{"rbac:user_role:remove", "移除用户角色", "允许移除用户角色", domain.ResourceTypeUserRole, domain.ActionTypeRemove},
		{"rbac:user_role:read", "查看用户角色", "允许查看用户角色信息", domain.ResourceTypeUserRole, domain.ActionTypeRead},
		{"rbac:user_role:manage", "管理用户角色", "允许管理用户角色（延长过期时间等）", domain.ResourceTypeUserRole, domain.ActionTypeManage},

		// 用户管理权限
		{"user:create", "创建用户", "允许创建新用户", domain.ResourceTypeUser, domain.ActionTypeCreate},
		{"user:read", "查看用户", "允许查看用户信息", domain.ResourceTypeUser, domain.ActionTypeRead},
		{"user:update", "更新用户", "允许更新用户信息", domain.ResourceTypeUser, domain.ActionTypeUpdate},
		{"user:delete", "删除用户", "允许删除用户", domain.ResourceTypeUser, domain.ActionTypeDelete},
	}

	for _, perm := range defaultPermissions {
		// 检查权限是否已存在
		permCode, err := domain.NewPermissionCode(perm.code)
		if err != nil {
			return nil, fmt.Errorf("failed to create permission code for '%s': %w", perm.code, err)
		}
		existing, err := s.rbacRepo.FindPermissionByCode(ctx, permCode)
		if err == nil && existing != nil {
			s.logger.Debug("Permission already exists, skipping",
				logging.NewField("code", perm.code))
			permissions[perm.code] = existing
			continue
		}

		// 创建权限
		permission, err := domain.NewPermission(perm.code, perm.name, perm.description, perm.resource, perm.action)
		if err != nil {
			return nil, fmt.Errorf("failed to create permission %s: %w", perm.code, err)
		}

		// 保存权限
		if err := s.rbacRepo.SavePermission(ctx, permission); err != nil {
			return nil, fmt.Errorf("failed to save permission %s: %w", perm.code, err)
		}

		permissions[perm.code] = permission
		s.logger.Info("Created permission", logging.NewField("code", perm.code))
	}

	return permissions, nil
}

// createDefaultRoles 创建默认角色
func (s *RBACSeeder) createDefaultRoles(ctx context.Context) (map[string]*domain.Role, error) {
	s.logger.Info("Creating default roles")

	roles := make(map[string]*domain.Role)

	// 定义默认角色列表
	defaultRoles := []struct {
		name        string
		description string
	}{
		{"Administrator (超级管理员)", "System administrator with all permissions"},
		{"Manager (管理员)", "System manager with most management permissions"},
		{"UserManager (用户管理员)", "User manager responsible for user and role management"},
		{"Auditor (审计员)", "Auditor with read-only permissions"},
		{"User (普通用户)", "Regular user with basic access permissions"},
	}

	for _, roleData := range defaultRoles {
		// 检查角色是否已存在
		existing, err := s.rbacRepo.FindRoleByName(ctx, roleData.name)
		if err == nil && existing != nil {
			s.logger.Debug("Role already exists, skipping",
				logging.NewField("name", roleData.name))
			roles[roleData.name] = existing
			continue
		}

		// 创建角色
		role, err := domain.NewRole(roleData.name, roleData.description)
		if err != nil {
			return nil, fmt.Errorf("failed to create role %s: %w", roleData.name, err)
		}

		// 保存角色
		if err := s.rbacRepo.SaveRole(ctx, role); err != nil {
			return nil, fmt.Errorf("failed to save role %s: %w", roleData.name, err)
		}

		roles[roleData.name] = role
		s.logger.Info("Created role", logging.NewField("name", roleData.name))
	}

	return roles, nil
}

// assignPermissionsToRoles 分配权限给角色
func (s *RBACSeeder) assignPermissionsToRoles(ctx context.Context, roles map[string]*domain.Role, permissions map[string]*domain.Permission) error {
	s.logger.Info("Assigning permissions to roles")

	// 超级管理员拥有所有权限
	if superAdmin, ok := roles["Administrator (超级管理员)"]; ok {
		for code, permission := range permissions {
			if err := superAdmin.AddPermission(permission.PermissionID()); err != nil {
				// 权限可能已存在，跳过
				if !domain.IsBusinessRuleError(err) {
					return fmt.Errorf("failed to add permission %s to super admin: %w", code, err)
				}
			}
		}
		if err := s.rbacRepo.SaveRole(ctx, superAdmin); err != nil {
			return fmt.Errorf("failed to save super admin role: %w", err)
		}
	}

	// 管理员拥有大部分管理权限（排除删除权限）
	if admin, ok := roles["Manager (管理员)"]; ok {
		adminPerms := []string{
			"rbac:role:create", "rbac:role:read", "rbac:role:update", "rbac:role:manage",
			"rbac:permission:create", "rbac:permission:read", "rbac:permission:update",
			"rbac:user_role:assign", "rbac:user_role:remove", "rbac:user_role:read", "rbac:user_role:manage",
			"user:create", "user:read", "user:update",
		}
		for _, code := range adminPerms {
			if perm, ok := permissions[code]; ok {
				if err := admin.AddPermission(perm.PermissionID()); err != nil && !domain.IsBusinessRuleError(err) {
					return fmt.Errorf("failed to add permission %s to admin: %w", code, err)
				}
			}
		}
		if err := s.rbacRepo.SaveRole(ctx, admin); err != nil {
			return fmt.Errorf("failed to save admin role: %w", err)
		}
	}

	// 用户管理员拥有用户和角色管理权限
	if userAdmin, ok := roles["UserManager (用户管理员)"]; ok {
		userAdminPerms := []string{
			"rbac:role:read",
			"rbac:user_role:assign", "rbac:user_role:remove", "rbac:user_role:read", "rbac:user_role:manage",
			"user:create", "user:read", "user:update",
		}
		for _, code := range userAdminPerms {
			if perm, ok := permissions[code]; ok {
				if err := userAdmin.AddPermission(perm.PermissionID()); err != nil && !domain.IsBusinessRuleError(err) {
					return fmt.Errorf("failed to add permission %s to user admin: %w", code, err)
				}
			}
		}
		if err := s.rbacRepo.SaveRole(ctx, userAdmin); err != nil {
			return fmt.Errorf("failed to save user admin role: %w", err)
		}
	}

	// 审计员拥有所有读权限
	if auditor, ok := roles["Auditor (审计员)"]; ok {
		auditorPerms := []string{
			"rbac:role:read",
			"rbac:permission:read",
			"rbac:user_role:read",
			"user:read",
		}
		for _, code := range auditorPerms {
			if perm, ok := permissions[code]; ok {
				if err := auditor.AddPermission(perm.PermissionID()); err != nil && !domain.IsBusinessRuleError(err) {
					return fmt.Errorf("failed to add permission %s to auditor: %w", code, err)
				}
			}
		}
		if err := s.rbacRepo.SaveRole(ctx, auditor); err != nil {
			return fmt.Errorf("failed to save auditor role: %w", err)
		}
	}

	// 普通用户只有基本读权限
	if user, ok := roles["User (普通用户)"]; ok {
		userPerms := []string{"user:read"}
		for _, code := range userPerms {
			if perm, ok := permissions[code]; ok {
				if err := user.AddPermission(perm.PermissionID()); err != nil && !domain.IsBusinessRuleError(err) {
					return fmt.Errorf("failed to add permission %s to user: %w", code, err)
				}
			}
		}
		if err := s.rbacRepo.SaveRole(ctx, user); err != nil {
			return fmt.Errorf("failed to save user role: %w", err)
		}
	}

	s.logger.Info("Permissions assigned to roles successfully")
	return nil
}

// PermissionCachePreloader 权限缓存预加载器接口
type PermissionCachePreloader interface {
	SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error
}

// PreloadPermissionCache 预热权限缓存
func (s *RBACSeeder) PreloadPermissionCache(ctx context.Context, cache PermissionCachePreloader) error {
	s.logger.Info("Preloading permission cache")

	// 获取所有角色
	roles, err := s.rbacRepo.FindAllRoles(ctx)
	if err != nil {
		return fmt.Errorf("failed to find all roles: %w", err)
	}

	// 预热每个角色的权限缓存
	for _, role := range roles {
		permissions, err := s.rbacRepo.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			s.logger.Warn("Failed to load permissions for role",
				logging.NewField("role_id", role.RoleID().Value()),
				logging.NewField("error", err.Error()))
			continue
		}

		// 将权限代码存入缓存
		permCodes := make([]string, 0, len(permissions))
		for _, perm := range permissions {
			permCodes = append(permCodes, perm.Code().Value())
		}

		if err := cache.SetRolePermissions(ctx, role.RoleID().Value(), permCodes, 24*time.Hour); err != nil {
			s.logger.Warn("Failed to cache role permissions",
				logging.NewField("role_id", role.RoleID().Value()),
				logging.NewField("error", err.Error()))
		}
	}

	s.logger.Info("Permission cache preloaded successfully")
	return nil
}
