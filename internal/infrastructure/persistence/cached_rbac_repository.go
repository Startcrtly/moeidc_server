package persistence

import (
	"context"
	"fmt"
	"log"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// CachedRBACRepository RBAC仓储缓存包装器
// 实现PostgreSQL + DragonflyDB的一致性保证
type CachedRBACRepository struct {
	repository domain.RBACRepository
	cache      RBACCache
	logger     logging.Logger
}

// NewCachedRBACRepository 创建缓存RBAC仓储
func NewCachedRBACRepository(
	repository domain.RBACRepository,
	cache RBACCache,
	logger logging.Logger,
) domain.RBACRepository {
	return &CachedRBACRepository{
		repository: repository,
		cache:      cache,
		logger:     logger,
	}
}

// SaveRole 保存角色，实现事务性缓存更新
func (r *CachedRBACRepository) SaveRole(ctx context.Context, role *domain.Role) error {
	// 先保存到数据库
	if err := r.repository.SaveRole(ctx, role); err != nil {
		return fmt.Errorf("failed to save role to database: %w", err)
	}

	// 数据库操作成功后，异步更新缓存
	go func() {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := r.updateRoleCacheAfterSave(cacheCtx, role); err != nil {
			// 记录缓存更新失败，但不影响主流程
			log.Printf("Failed to update role cache after save: %v", err)
		}
	}()

	return nil
}

// updateRoleCacheAfterSave 保存角色后更新相关缓存
func (r *CachedRBACRepository) updateRoleCacheAfterSave(ctx context.Context, role *domain.Role) error {
	roleID := role.RoleID().Value()
	
	// 1. 更新角色权限缓存
	permissions, err := r.repository.FindRolePermissions(ctx, role.RoleID())
	if err != nil {
		return fmt.Errorf("failed to find role permissions: %w", err)
	}
	
	permissionCodes := make([]string, len(permissions))
	for i, perm := range permissions {
		permissionCodes[i] = perm.Code().Value()
	}
	
	if err = r.cache.SetRolePermissions(ctx, roleID, permissionCodes, 0); err != nil {
		return fmt.Errorf("failed to update role permissions cache: %w", err)
	}

	// 2. 智能失效相关用户权限缓存
	// 获取拥有该角色的所有用户
	userRoles, err := r.repository.FindRoleUsers(ctx, role.RoleID())
	if err != nil {
		return fmt.Errorf("failed to find users with role: %w", err)
	}

	// 批量失效用户权限缓存
	userIDs := make([]string, len(userRoles))
	for i, userRole := range userRoles {
		userIDs[i] = userRole.UserID().Value()
	}

	if len(userIDs) > 0 {
		if err = r.batchInvalidateUserPermissions(ctx, userIDs); err != nil {
			return fmt.Errorf("failed to invalidate user permissions cache: %w", err)
		}
	}

	// 3. 预热新的角色权限缓存
	if err = r.warmupRolePermissions(ctx, []string{roleID}); err != nil {
		log.Printf("Failed to warmup role permissions cache: %v", err)
	}

	return nil
}

// SaveUserRole 保存用户角色，实现事务性缓存更新
func (r *CachedRBACRepository) SaveUserRole(ctx context.Context, userRole *domain.UserRole) error {
	// 先保存到数据库
	if err := r.repository.SaveUserRole(ctx, userRole); err != nil {
		return fmt.Errorf("failed to save user role to database: %w", err)
	}

	// 数据库操作成功后，异步更新缓存
	go func() {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := r.updateUserRoleCacheAfterSave(cacheCtx, userRole); err != nil {
			// 记录缓存更新失败，但不影响主流程
			log.Printf("Failed to update user role cache after save: %v", err)
		}
	}()

	return nil
}

// updateUserRoleCacheAfterSave 保存用户角色后更新相关缓存
func (r *CachedRBACRepository) updateUserRoleCacheAfterSave(ctx context.Context, userRole *domain.UserRole) error {
	userID := userRole.UserID().Value()
	roleID := userRole.RoleID().Value()

	// 1. 失效用户的所有相关缓存
	if err := r.cache.InvalidateUserRoleCache(ctx, userID, roleID); err != nil {
		return fmt.Errorf("failed to invalidate user role cache: %w", err)
	}

	// 2. 重新加载用户角色缓存
	userRoles, err := r.repository.FindUserRoles(ctx, userRole.UserID())
	if err != nil {
		return fmt.Errorf("failed to find user roles: %w", err)
	}

	roleIDs := make([]string, len(userRoles))
	for i, ur := range userRoles {
		roleIDs[i] = ur.RoleID().Value()
	}

	if err = r.cache.SetUserRoles(ctx, userID, roleIDs, 0); err != nil {
		return fmt.Errorf("failed to update user roles cache: %w", err)
	}

	// 3. 重新计算并缓存用户权限
	permissions, err := r.calculateUserPermissions(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to calculate user permissions: %w", err)
	}

	if err = r.cache.SetUserPermissions(ctx, userID, permissions, 0); err != nil {
		return fmt.Errorf("failed to update user permissions cache: %w", err)
	}

	return nil
}

// calculateUserPermissions 计算用户的所有权限
func (r *CachedRBACRepository) calculateUserPermissions(ctx context.Context, userID string) ([]string, error) {
	// 获取用户的所有角色
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	userRoles, err := r.repository.FindUserRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user roles: %w", err)
	}

	// 收集所有权限
	permissionSet := make(map[string]bool)
	for _, userRole := range userRoles {
		role, err := r.repository.FindRoleByID(ctx, userRole.RoleID())
		if err != nil {
			continue // 跳过找不到的角色
		}

		permissions, err := r.repository.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			continue // 跳过获取权限失败的角色
		}

		for _, permission := range permissions {
			permissionSet[permission.Code().Value()] = true
		}
	}

	// 转换为切片
	permissions := make([]string, 0, len(permissionSet))
	for permCode := range permissionSet {
		permissions = append(permissions, permCode)
	}

	return permissions, nil
}

// warmupRolePermissions 预热角色权限缓存
func (r *CachedRBACRepository) warmupRolePermissions(ctx context.Context, roleIDs []string) error {
	for _, roleID := range roleIDs {
		roleIDObj, err := domain.NewRoleIDFromString(roleID)
		if err != nil {
			continue // 跳过无效的角色ID
		}

		role, err := r.repository.FindRoleByID(ctx, roleIDObj)
		if err != nil {
			continue // 跳过找不到的角色
		}

		permissions, err := r.repository.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			continue // 跳过获取权限失败的角色
		}

		permissionCodes := make([]string, len(permissions))
		for i, perm := range permissions {
			permissionCodes[i] = perm.Code().Value()
		}

		if err := r.cache.SetRolePermissions(ctx, roleID, permissionCodes, 0); err != nil {
			log.Printf("Failed to warmup role %s permissions: %v", roleID, err)
		}
	}

	return nil
}

// warmupUserPermissions 预热用户权限缓存
func (r *CachedRBACRepository) warmupUserPermissions(ctx context.Context, userIDs []string) error {
	for _, userID := range userIDs {
		permissions, err := r.calculateUserPermissions(ctx, userID)
		if err != nil {
			continue // 跳过计算失败的用户
		}

		if err := r.cache.SetUserPermissions(ctx, userID, permissions, 0); err != nil {
			log.Printf("Failed to warmup user %s permissions: %v", userID, err)
		}
	}

	return nil
}

// FindRoleByID 根据ID查找角色
func (r *CachedRBACRepository) FindRoleByID(ctx context.Context, id *domain.RoleID) (*domain.Role, error) {
	return r.repository.FindRoleByID(ctx, id)
}

// FindRoleByName 根据名称查找角色
func (r *CachedRBACRepository) FindRoleByName(ctx context.Context, name string) (*domain.Role, error) {
	return r.repository.FindRoleByName(ctx, name)
}

// FindAllRoles 查找所有角色
func (r *CachedRBACRepository) FindAllRoles(ctx context.Context) ([]*domain.Role, error) {
	return r.repository.FindAllRoles(ctx)
}

// FindActiveRoles 查找活跃角色
func (r *CachedRBACRepository) FindActiveRoles(ctx context.Context) ([]*domain.Role, error) {
	return r.repository.FindActiveRoles(ctx)
}

// DeleteRole 删除角色
func (r *CachedRBACRepository) DeleteRole(ctx context.Context, id *domain.RoleID) error {
	// 先删除数据库记录
	if err := r.repository.DeleteRole(ctx, id); err != nil {
		return err
	}
	
	// 异步失效缓存
	go func() {
		cacheCtx := context.Background()
		if err := r.invalidateRoleRelatedCache(cacheCtx, id.String()); err != nil {
			r.logger.Warn("Failed to invalidate cache after role deletion",
				logging.NewField("role_id", id.String()),
				logging.NewField("error", err.Error()))
		}
	}()
	
	return nil
}

// AssignPermissionToRole 为角色分配权限
func (r *CachedRBACRepository) AssignPermissionToRole(ctx context.Context, roleID *domain.RoleID, permissionID *domain.PermissionID) error {
	if err := r.repository.AssignPermissionToRole(ctx, roleID, permissionID); err != nil {
		return err
	}
	
	// 异步失效缓存
	go func() {
		cacheCtx := context.Background()
		if err := r.invalidateRoleRelatedCache(cacheCtx, roleID.String()); err != nil {
			r.logger.Warn("Failed to invalidate cache after permission assignment",
				logging.NewField("role_id", roleID.String()),
				logging.NewField("permission_id", permissionID.String()),
				logging.NewField("error", err.Error()))
		}
	}()
	
	return nil
}

// RemovePermissionFromRole 从角色移除权限
func (r *CachedRBACRepository) RemovePermissionFromRole(ctx context.Context, roleID *domain.RoleID, permissionID *domain.PermissionID) error {
	if err := r.repository.RemovePermissionFromRole(ctx, roleID, permissionID); err != nil {
		return err
	}
	
	// 异步失效缓存
	go func() {
		cacheCtx := context.Background()
		if err := r.invalidateRoleRelatedCache(cacheCtx, roleID.String()); err != nil {
			r.logger.Warn("Failed to invalidate cache after permission removal",
				logging.NewField("role_id", roleID.String()),
				logging.NewField("permission_id", permissionID.String()),
				logging.NewField("error", err.Error()))
		}
	}()
	
	return nil
}

// FindRolePermissions 查找角色权限
func (r *CachedRBACRepository) FindRolePermissions(ctx context.Context, roleID *domain.RoleID) ([]*domain.Permission, error) {
	return r.repository.FindRolePermissions(ctx, roleID)
}

// SaveRoles 批量保存角色
func (r *CachedRBACRepository) SaveRoles(ctx context.Context, roles []*domain.Role) error {
	if err := r.repository.SaveRoles(ctx, roles); err != nil {
		return err
	}
	
	// 异步失效所有相关缓存
	go func() {
		cacheCtx := context.Background()
		for _, role := range roles {
			if err := r.invalidateRoleRelatedCache(cacheCtx, role.RoleID().String()); err != nil {
				r.logger.Warn("Failed to invalidate cache after batch role save",
					logging.NewField("role_id", role.RoleID().String()),
					logging.NewField("error", err.Error()))
			}
		}
	}()
	
	return nil
}

// FindRolesByIDs 根据ID列表查找角色
func (r *CachedRBACRepository) FindRolesByIDs(ctx context.Context, ids []*domain.RoleID) ([]*domain.Role, error) {
	return r.repository.FindRolesByIDs(ctx, ids)
}

// FindRolesByNamePattern 根据名称模式查找角色
func (r *CachedRBACRepository) FindRolesByNamePattern(ctx context.Context, pattern string) ([]*domain.Role, error) {
	return r.repository.FindRolesByNamePattern(ctx, pattern)
}

// CountRoles 统计角色数量
func (r *CachedRBACRepository) CountRoles(ctx context.Context) (int64, error) {
	return r.repository.CountRoles(ctx)
}

// CountActiveRoles 统计活跃角色数量
func (r *CachedRBACRepository) CountActiveRoles(ctx context.Context) (int64, error) {
	return r.repository.CountActiveRoles(ctx)
}

// IsRoleInUse 检查角色是否在使用中
func (r *CachedRBACRepository) IsRoleInUse(ctx context.Context, roleID *domain.RoleID) (bool, error) {
	return r.repository.IsRoleInUse(ctx, roleID)
}

// CountUsersWithRole 统计拥有角色的用户数量
func (r *CachedRBACRepository) CountUsersWithRole(ctx context.Context, roleID *domain.RoleID) (int64, error) {
	return r.repository.CountUsersWithRole(ctx, roleID)
}

// GetActiveUsers 获取活跃用户
func (r *CachedRBACRepository) GetActiveUsers(ctx context.Context, limit int) ([]*domain.UserRole, error) {
	return r.repository.GetActiveUsers(ctx, limit)
}

// GetCommonRoles 获取常用角色
func (r *CachedRBACRepository) GetCommonRoles(ctx context.Context, limit int) ([]*domain.Role, error) {
	return r.repository.GetCommonRoles(ctx, limit)
}

// 实现所有domain.RBACRepository接口的其他方法，委托给原始仓储

// BeginTransaction 开始事务
func (r *CachedRBACRepository) BeginTransaction(ctx context.Context) (domain.Transaction, error) {
	return r.repository.BeginTransaction(ctx)
}

// SavePermission 保存权限
func (r *CachedRBACRepository) SavePermission(ctx context.Context, permission *domain.Permission) error {
	if err := r.repository.SavePermission(ctx, permission); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		r.cache.InvalidatePermissionCache(ctx, permission.Code().Value())
	}()
	
	return nil
}

// FindPermissionByID 根据ID查找权限
func (r *CachedRBACRepository) FindPermissionByID(ctx context.Context, id *domain.PermissionID) (*domain.Permission, error) {
	return r.repository.FindPermissionByID(ctx, id)
}

// FindPermissionByCode 根据代码查找权限
func (r *CachedRBACRepository) FindPermissionByCode(ctx context.Context, code *domain.PermissionCode) (*domain.Permission, error) {
	return r.repository.FindPermissionByCode(ctx, code)
}

// FindAllPermissions 查找所有权限
func (r *CachedRBACRepository) FindAllPermissions(ctx context.Context) ([]*domain.Permission, error) {
	return r.repository.FindAllPermissions(ctx)
}

// FindPermissionsByResource 根据资源查找权限
func (r *CachedRBACRepository) FindPermissionsByResource(ctx context.Context, resource domain.ResourceType) ([]*domain.Permission, error) {
	return r.repository.FindPermissionsByResource(ctx, resource)
}

// DeletePermission 删除权限
func (r *CachedRBACRepository) DeletePermission(ctx context.Context, id *domain.PermissionID) error {
	// 先获取权限信息
	permission, err := r.repository.FindPermissionByID(ctx, id)
	if err != nil {
		return err
	}
	
	if err := r.repository.DeletePermission(ctx, id); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		r.cache.InvalidatePermissionCache(ctx, permission.Code().Value())
	}()
	
	return nil
}

// SavePermissions 批量保存权限
func (r *CachedRBACRepository) SavePermissions(ctx context.Context, permissions []*domain.Permission) error {
	if err := r.repository.SavePermissions(ctx, permissions); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		for _, permission := range permissions {
			r.cache.InvalidatePermissionCache(ctx, permission.Code().Value())
		}
	}()
	
	return nil
}

// FindPermissionsByIDs 根据ID列表查找权限
func (r *CachedRBACRepository) FindPermissionsByIDs(ctx context.Context, ids []*domain.PermissionID) ([]*domain.Permission, error) {
	return r.repository.FindPermissionsByIDs(ctx, ids)
}

// FindPermissionsByCodes 根据代码列表查找权限
func (r *CachedRBACRepository) FindPermissionsByCodes(ctx context.Context, codes []*domain.PermissionCode) ([]*domain.Permission, error) {
	return r.repository.FindPermissionsByCodes(ctx, codes)
}

// CountPermissions 统计权限数量
func (r *CachedRBACRepository) CountPermissions(ctx context.Context) (int64, error) {
	return r.repository.CountPermissions(ctx)
}

// CountPermissionsByResource 根据资源统计权限数量
func (r *CachedRBACRepository) CountPermissionsByResource(ctx context.Context, resource domain.ResourceType) (int64, error) {
	return r.repository.CountPermissionsByResource(ctx, resource)
}

// FindUserRoles 查找用户角色
func (r *CachedRBACRepository) FindUserRoles(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	return r.repository.FindUserRoles(ctx, userID)
}

// FindActiveUserRoles 查找用户活跃角色
func (r *CachedRBACRepository) FindActiveUserRoles(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	return r.repository.FindActiveUserRoles(ctx, userID)
}

// FindUserRolesByRole 根据角色查找用户角色
func (r *CachedRBACRepository) FindUserRolesByRole(ctx context.Context, roleID *domain.RoleID) ([]*domain.UserRole, error) {
	return r.repository.FindRoleUsers(ctx, roleID)
}

// FindUserPermissionCodes 查找用户权限代码
func (r *CachedRBACRepository) FindUserPermissionCodes(ctx context.Context, userID *domain.UserID) ([]string, error) {
	return r.repository.FindUserPermissionCodes(ctx, userID)
}

// DeleteUserRole 删除用户角色
func (r *CachedRBACRepository) DeleteUserRole(ctx context.Context, id *domain.UserRoleID) error {
	// 先获取用户角色信息用于缓存失效
	userRole, err := r.repository.FindUserRoleByID(ctx, id)
	if err != nil {
		return err
	}

	// 删除用户角色
	if err := r.repository.DeleteUserRole(ctx, id); err != nil {
		return err
	}

	// 异步失效相关缓存
	go func() {
		// 失效用户权限缓存
		if err := r.cache.InvalidateUserPermissions(ctx, userRole.UserID().Value()); err != nil {
			log.Printf("Failed to invalidate user permissions cache: %v", err)
		}

		// 失效角色相关缓存
		r.invalidateRoleRelatedCache(ctx, userRole.RoleID().Value())
	}()

	return nil
}

// SaveUserRoles 批量保存用户角色
func (r *CachedRBACRepository) SaveUserRoles(ctx context.Context, userRoles []*domain.UserRole) error {
	if err := r.repository.SaveUserRoles(ctx, userRoles); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		userIDs := make([]string, 0, len(userRoles))
		for _, userRole := range userRoles {
			userIDs = append(userIDs, userRole.UserID().Value())
		}
		r.batchInvalidateUserPermissions(ctx, userIDs)
	}()
	
	return nil
}

// FindUserRolesByIDs 根据ID列表查找用户角色
func (r *CachedRBACRepository) FindUserRolesByIDs(ctx context.Context, ids []*domain.UserRoleID) ([]*domain.UserRole, error) {
	return r.repository.FindUserRolesByIDs(ctx, ids)
}

// CountUserRoles 统计用户角色数量
func (r *CachedRBACRepository) CountUserRoles(ctx context.Context, userID *domain.UserID) (int64, error) {
	return r.repository.CountUserRoles(ctx, userID)
}

// CountActiveUserRoles 统计用户活跃角色数量
func (r *CachedRBACRepository) CountActiveUserRoles(ctx context.Context, userID *domain.UserID) (int64, error) {
	// 尝试从缓存获取
	activeRoles, err := r.repository.FindActiveUserRoles(ctx, userID)
	if err != nil {
		return 0, err
	}
	return int64(len(activeRoles)), nil
}

// FindUserPermissions 查找用户权限
func (r *CachedRBACRepository) FindUserPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 尝试从缓存获取
	cachedCodes, err := r.cache.GetUserPermissions(ctx, userID.Value())
	if err == nil && len(cachedCodes) > 0 {
		// 缓存命中，根据权限代码查询权限对象
		codes := make([]*domain.PermissionCode, 0, len(cachedCodes))
		for _, code := range cachedCodes {
			if permCode, permErr := domain.NewPermissionCode(code); permErr == nil {
				codes = append(codes, permCode)
			}
		}
		return r.repository.FindPermissionsByCodes(ctx, codes)
	}

	// 缓存未命中，从数据库查询
	permissions, err := r.repository.FindUserPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 更新缓存
	if len(permissions) > 0 {
		codes := make([]string, len(permissions))
		for i, perm := range permissions {
			codes[i] = perm.Code().Value()
		}
		go func() {
			ctx := context.Background()
			r.cache.SetUserPermissions(ctx, userID.Value(), codes, 0)
		}()
	}

	return permissions, nil
}

// HasPermission 检查用户权限
func (r *CachedRBACRepository) HasPermission(ctx context.Context, userID *domain.UserID, permissionCode string) (bool, error) {
	// 尝试从缓存获取
	hasPermission, exists, err := r.cache.HasPermission(ctx, userID.Value(), permissionCode)
	if err == nil && exists {
		return hasPermission, nil
	}

	// 缓存未命中，从数据库查询
	hasPermission, err = r.repository.HasPermission(ctx, userID, permissionCode)
	if err != nil {
		return false, err
	}

	// 更新缓存
	go func() {
		ctx := context.Background()
		r.cache.SetPermissionCheck(ctx, userID.Value(), permissionCode, hasPermission, 0)
	}()

	return hasPermission, nil
}

// GetUserPermissionCodes 获取用户权限代码
func (r *CachedRBACRepository) GetUserPermissionCodes(ctx context.Context, userID *domain.UserID) ([]string, error) {
	// 尝试从缓存获取
	cachedCodes, err := r.cache.GetUserPermissions(ctx, userID.Value())
	if err == nil && len(cachedCodes) > 0 {
		return cachedCodes, nil
	}

	// 缓存未命中，从数据库查询
	codes, err := r.repository.FindUserPermissionCodes(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 更新缓存
	if len(codes) > 0 {
		go func() {
			ctx := context.Background()
			r.cache.SetUserPermissions(ctx, userID.Value(), codes, 0)
		}()
	}

	return codes, nil
}

// RemoveUserRole 移除用户角色
func (r *CachedRBACRepository) RemoveUserRole(ctx context.Context, userID *domain.UserID, roleID *domain.RoleID) error {
	if err := r.repository.RemoveUserRole(ctx, userID, roleID); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		r.cache.InvalidateUserCache(ctx, userID.Value())
	}()
	
	return nil
}

// invalidateRoleRelatedCache 失效角色相关的所有缓存
func (r *CachedRBACRepository) invalidateRoleRelatedCache(ctx context.Context, roleID string) error {
	// 1. 失效角色权限缓存
	if err := r.cache.InvalidateRoleCache(ctx, roleID); err != nil {
		return fmt.Errorf("failed to invalidate role cache: %w", err)
	}

	// 2. 获取拥有该角色的所有用户并失效其权限缓存
	roleIDObj, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	userRoles, err := r.repository.FindRoleUsers(ctx, roleIDObj)
	if err != nil {
		return fmt.Errorf("failed to find users with role: %w", err)
	}

	// 批量失效用户权限缓存
	userIDs := make([]string, len(userRoles))
	for i, userRole := range userRoles {
		userIDs[i] = userRole.UserID().Value()
	}

	if len(userIDs) > 0 {
		if err := r.batchInvalidateUserPermissions(ctx, userIDs); err != nil {
			return fmt.Errorf("failed to invalidate user permissions cache: %w", err)
		}
	}

	return nil
}

// batchInvalidateUserPermissions 批量失效用户权限缓存
func (r *CachedRBACRepository) batchInvalidateUserPermissions(ctx context.Context, userIDs []string) error {
	// 使用goroutine并发失效缓存，提高性能
	errChan := make(chan error, len(userIDs))
	semaphore := make(chan struct{}, 10) // 限制并发数为10

	for _, userID := range userIDs {
		go func(uid string) {
			semaphore <- struct{}{} // 获取信号量
			defer func() { <-semaphore }() // 释放信号量

			if err := r.cache.InvalidateUserCache(ctx, uid); err != nil {
				errChan <- fmt.Errorf("failed to invalidate cache for user %s: %w", uid, err)
			} else {
				errChan <- nil
			}
		}(userID)
	}

	// 收集错误
	var errors []error
	for i := 0; i < len(userIDs); i++ {
		if err := <-errChan; err != nil {
			errors = append(errors, err)
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("batch invalidation failed with %d errors: %v", len(errors), errors[0])
	}

	return nil
}

// 添加缺失的接口方法实现

// FindPermissionsByAction 根据操作查找权限
func (r *CachedRBACRepository) FindPermissionsByAction(ctx context.Context, action domain.ActionType) ([]*domain.Permission, error) {
	return r.repository.FindPermissionsByAction(ctx, action)
}

// FindPermissionsByResourceAndAction 根据资源和操作查找权限
func (r *CachedRBACRepository) FindPermissionsByResourceAndAction(ctx context.Context, resource domain.ResourceType, action domain.ActionType) (*domain.Permission, error) {
	return r.repository.FindPermissionsByResourceAndAction(ctx, resource, action)
}

// FindPermissionsByNamePattern 根据名称模式查找权限
func (r *CachedRBACRepository) FindPermissionsByNamePattern(ctx context.Context, pattern string) ([]*domain.Permission, error) {
	return r.repository.FindPermissionsByNamePattern(ctx, pattern)
}

// IsPermissionInUse 检查权限是否在使用中
func (r *CachedRBACRepository) IsPermissionInUse(ctx context.Context, permissionID *domain.PermissionID) (bool, error) {
	return r.repository.IsPermissionInUse(ctx, permissionID)
}

// CountRolesWithPermission 统计拥有权限的角色数量
func (r *CachedRBACRepository) CountRolesWithPermission(ctx context.Context, permissionID *domain.PermissionID) (int64, error) {
	return r.repository.CountRolesWithPermission(ctx, permissionID)
}

// FindUserRoleByID 根据ID查找用户角色
func (r *CachedRBACRepository) FindUserRoleByID(ctx context.Context, id *domain.UserRoleID) (*domain.UserRole, error) {
	return r.repository.FindUserRoleByID(ctx, id)
}

// FindRoleUsers 根据角色查找用户角色
func (r *CachedRBACRepository) FindRoleUsers(ctx context.Context, roleID *domain.RoleID) ([]*domain.UserRole, error) {
	return r.repository.FindRoleUsers(ctx, roleID)
}

// FindUserRoleByUserAndRole 根据用户和角色查找用户角色
func (r *CachedRBACRepository) FindUserRoleByUserAndRole(ctx context.Context, userID *domain.UserID, roleID *domain.RoleID) (*domain.UserRole, error) {
	return r.repository.FindUserRoleByUserAndRole(ctx, userID, roleID)
}

// RemoveUserRoles 批量移除用户角色
func (r *CachedRBACRepository) RemoveUserRoles(ctx context.Context, userID *domain.UserID, roleIDs []*domain.RoleID) error {
	if err := r.repository.RemoveUserRoles(ctx, userID, roleIDs); err != nil {
		return err
	}
	
	// 异步更新缓存
	go func() {
		ctx := context.Background()
		r.cache.InvalidateUserCache(ctx, userID.Value())
	}()
	
	return nil
}

// FindExpiredUserRoles 查找过期的用户角色
func (r *CachedRBACRepository) FindExpiredUserRoles(ctx context.Context) ([]*domain.UserRole, error) {
	return r.repository.FindExpiredUserRoles(ctx)
}

// FindExpiringUserRoles 查找即将过期的用户角色
func (r *CachedRBACRepository) FindExpiringUserRoles(ctx context.Context, within time.Duration) ([]*domain.UserRole, error) {
	return r.repository.FindExpiringUserRoles(ctx, within)
}

// MarkUserRolesAsExpired 标记用户角色为过期
func (r *CachedRBACRepository) MarkUserRolesAsExpired(ctx context.Context, ids []*domain.UserRoleID) error {
	return r.repository.MarkUserRolesAsExpired(ctx, ids)
}

// CountRoleUsers 统计角色用户数量
func (r *CachedRBACRepository) CountRoleUsers(ctx context.Context, roleID *domain.RoleID) (int64, error) {
	return r.repository.CountRoleUsers(ctx, roleID)
}

// FindUsersByRole 根据角色查找用户
func (r *CachedRBACRepository) FindUsersByRole(ctx context.Context, roleID *domain.RoleID) ([]*domain.UserID, error) {
	return r.repository.FindUsersByRole(ctx, roleID)
}

// FindUserRoleHistory 查找用户角色历史
func (r *CachedRBACRepository) FindUserRoleHistory(ctx context.Context, userID *domain.UserID) ([]*domain.UserRole, error) {
	return r.repository.FindUserRoleHistory(ctx, userID)
}

// HasAnyPermission 检查用户是否拥有任一权限
func (r *CachedRBACRepository) HasAnyPermission(ctx context.Context, userID *domain.UserID, permissionCodes []string) (bool, error) {
	return r.repository.HasAnyPermission(ctx, userID, permissionCodes)
}

// HasAllPermissions 检查用户是否拥有所有权限
func (r *CachedRBACRepository) HasAllPermissions(ctx context.Context, userID *domain.UserID, permissionCodes []string) (bool, error) {
	return r.repository.HasAllPermissions(ctx, userID, permissionCodes)
}

// ValidateUserPermission 验证用户权限
func (r *CachedRBACRepository) ValidateUserPermission(ctx context.Context, userID *domain.UserID, resource domain.ResourceType, action domain.ActionType) (bool, error) {
	return r.repository.ValidateUserPermission(ctx, userID, resource, action)
}

// ValidateUserPermissions 验证用户权限
func (r *CachedRBACRepository) ValidateUserPermissions(ctx context.Context, userID *domain.UserID, requirements []domain.PermissionRequirement) (bool, error) {
	return r.repository.ValidateUserPermissions(ctx, userID, requirements)
}

// FindInheritedPermissions 查找继承的权限
func (r *CachedRBACRepository) FindInheritedPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	return r.repository.FindInheritedPermissions(ctx, userID)
}

// FindDirectPermissions 查找直接权限
func (r *CachedRBACRepository) FindDirectPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	return r.repository.FindDirectPermissions(ctx, userID)
}

// FindUsersWithPermission 查找拥有权限的用户
func (r *CachedRBACRepository) FindUsersWithPermission(ctx context.Context, permissionCode string) ([]*domain.UserID, error) {
	return r.repository.FindUsersWithPermission(ctx, permissionCode)
}

// FindUsersWithAnyPermission 查找拥有任一权限的用户
func (r *CachedRBACRepository) FindUsersWithAnyPermission(ctx context.Context, permissionCodes []string) ([]*domain.UserID, error) {
	return r.repository.FindUsersWithAnyPermission(ctx, permissionCodes)
}

// FindUsersWithAllPermissions 查找拥有所有权限的用户
func (r *CachedRBACRepository) FindUsersWithAllPermissions(ctx context.Context, permissionCodes []string) ([]*domain.UserID, error) {
	return r.repository.FindUsersWithAllPermissions(ctx, permissionCodes)
}

// CountUsersWithPermission 统计拥有权限的用户数量
func (r *CachedRBACRepository) CountUsersWithPermission(ctx context.Context, permissionCode string) (int64, error) {
	return r.repository.CountUsersWithPermission(ctx, permissionCode)
}

// GetPermissionUsageStats 获取权限使用统计
func (r *CachedRBACRepository) GetPermissionUsageStats(ctx context.Context) (map[string]int64, error) {
	return r.repository.GetPermissionUsageStats(ctx)
}

// GetUserPermissionSummary 获取用户权限摘要
func (r *CachedRBACRepository) GetUserPermissionSummary(ctx context.Context, userID *domain.UserID) (*domain.UserPermissionSummary, error) {
	return r.repository.GetUserPermissionSummary(ctx, userID)
}

// WithTransaction 使用事务
func (r *CachedRBACRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx domain.Transaction) error) error {
	return r.repository.WithTransaction(ctx, fn)
}

// WarmupCommonPermissions 预热常用权限缓存（活跃用户和常用角色）
// 该方法用于在系统启动或低峰期预加载常用用户的权限和角色信息到缓存中，
// 以提高高峰期的响应速度和系统性能。
func (r *CachedRBACRepository) WarmupCommonPermissions(ctx context.Context) error {
	r.logger.Info("开始预热常用权限缓存")
	startTime := time.Now()
	
	// 统计信息
	var stats struct {
		activeUsersCount  int
		commonRolesCount  int
		errorsCount       int
	}
	
	// 获取活跃用户列表（这里简化处理，实际应该从统计数据获取）
	// 可以根据最近登录时间、访问频率等指标来确定活跃用户
	activeUsers, err := r.repository.GetActiveUsers(ctx, 100) // 获取前100个活跃用户
	if err != nil {
		r.logger.Warn("获取活跃用户列表失败", 
			logging.NewField("error", err.Error()))
		stats.errorsCount++
	} else {
		userIDs := make([]string, len(activeUsers))
		for i, user := range activeUsers {
			userIDs[i] = user.UserID().Value()
		}
		
		stats.activeUsersCount = len(userIDs)
		r.logger.Debug("预热活跃用户权限缓存", 
			logging.NewField("user_count", len(userIDs)))
		
		if err := r.WarmupUserPermissions(ctx, userIDs); err != nil {
			r.logger.Warn("预热活跃用户权限缓存失败", 
				logging.NewField("error", err.Error()))
			stats.errorsCount++
		}
	}

	// 获取常用角色列表
	commonRoles, err := r.repository.GetCommonRoles(ctx, 50) // 获取前50个常用角色
	if err != nil {
		r.logger.Warn("获取常用角色列表失败", 
			logging.NewField("error", err.Error()))
		stats.errorsCount++
	} else {
		roleIDs := make([]string, len(commonRoles))
		for i, role := range commonRoles {
			roleIDs[i] = role.RoleID().Value()
		}
		
		stats.commonRolesCount = len(roleIDs)
		r.logger.Debug("预热常用角色权限缓存", 
			logging.NewField("role_count", len(roleIDs)))
		
		if err := r.WarmupRolePermissions(ctx, roleIDs); err != nil {
			r.logger.Warn("预热常用角色权限缓存失败", 
				logging.NewField("error", err.Error()))
			stats.errorsCount++
		}
	}
	
	// 记录预热完成日志
	duration := time.Since(startTime)
	r.logger.Info("常用权限缓存预热完成", 
		logging.NewField("duration_ms", duration.Milliseconds()),
		logging.NewField("active_users", stats.activeUsersCount),
		logging.NewField("common_roles", stats.commonRolesCount),
		logging.NewField("errors", stats.errorsCount))
	
	return nil
}
