package infrastructure

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moeserver/contexts/auth/application"
	rbacApp "moeserver/contexts/rbac/application"
	"moeserver/internal/infrastructure/persistence"
	aclInfra "moeserver/shared/infrastructure/acl"
	"moeserver/shared/infrastructure/logging"
)

// RBACPermissionACL RBAC权限防腐层实现，使用DragonflyDB缓存
type RBACPermissionACL struct {
	rbacService rbacApp.RBACAuthService
	cache       persistence.RBACCache
	logger      aclInfra.Logger

	// 缓存统计
	stats struct {
		mu                  sync.RWMutex
		totalRequests       int64
		cacheHits           int64
		userPermissionCount int
		validationCount     int
	}
}

// NewRBACPermissionACL 创建RBAC权限防腐层
func NewRBACPermissionACL(rbacService rbacApp.RBACAuthService, cache persistence.RBACCache, logger aclInfra.Logger) *RBACPermissionACL {
	return &RBACPermissionACL{
		rbacService: rbacService,
		cache:       cache,
		logger:      logger,
	}
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证
func (acl *RBACPermissionACL) GetUserPermissionsForAuth(ctx context.Context, userID string) (*application.UserPermissionsForAuth, error) {
	acl.updateStats(func() {
		acl.stats.totalRequests++
	})

	// 首先尝试从DragonflyDB缓存获取
	cachedPermissions, err := acl.cache.GetUserPermissions(ctx, userID)
	if err == nil && len(cachedPermissions) > 0 {
		// 缓存命中，同时获取用户角色
		cachedRoles, roleErr := acl.cache.GetUserRoles(ctx, userID)
		if roleErr == nil {
			acl.updateStats(func() {
				acl.stats.cacheHits++
			})

			acl.logger.Debug("从DragonflyDB缓存获取用户权限成功",
				logging.NewField("user_id", userID),
				logging.NewField("permissions_count", len(cachedPermissions)),
				logging.NewField("roles_count", len(cachedRoles)))

			return &application.UserPermissionsForAuth{
				UserID:      userID,
				Roles:       cachedRoles,
				Permissions: cachedPermissions,
				LastUpdated: time.Now(),
				CacheHit:    true,
			}, nil
		}
	}

	// 缓存未命中，从RBAC服务获取（查询PostgreSQL）
	acl.logger.Debug("缓存未命中，从RBAC服务获取用户权限",
		logging.NewField("user_id", userID))

	// 获取用户权限
	permissions, err := acl.rbacService.GetUserPermissions(ctx, userID)
	if err != nil {
		acl.logger.Error("获取用户权限失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 获取用户角色
	roles, err := acl.rbacService.GetUserRoles(ctx, userID)
	if err != nil {
		acl.logger.Error("获取用户角色失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("failed to get user roles: %w", err)
	}

	// 缓存权限信息到DragonflyDB，设置15分钟过期时间
	if cacheErr := acl.cache.SetUserPermissions(ctx, userID, permissions, 15*time.Minute); cacheErr != nil {
		acl.logger.Warn("缓存用户权限到DragonflyDB失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", cacheErr.Error()))
	}

	// 缓存角色信息到DragonflyDB
	if cacheErr := acl.cache.SetUserRoles(ctx, userID, roles, 15*time.Minute); cacheErr != nil {
		acl.logger.Warn("缓存用户角色到DragonflyDB失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", cacheErr.Error()))
	}

	acl.updateStats(func() {
		acl.stats.userPermissionCount++
	})

	acl.logger.Info("成功获取用户权限信息",
		logging.NewField("user_id", userID),
		logging.NewField("permissions_count", len(permissions)),
		logging.NewField("roles_count", len(roles)))

	return &application.UserPermissionsForAuth{
		UserID:      userID,
		Roles:       roles,
		Permissions: permissions,
		LastUpdated: time.Now(),
		CacheHit:    false,
	}, nil
}

// ValidateUserPermission 验证用户权限
func (acl *RBACPermissionACL) ValidateUserPermission(ctx context.Context, userID, permission string) (*application.PermissionValidationResult, error) {
	acl.updateStats(func() {
		acl.stats.totalRequests++
		acl.stats.validationCount++
	})

	// 首先尝试从缓存获取权限检查结果
	hasPermission, exists, err := acl.cache.HasPermission(ctx, userID, permission)
	if err == nil && exists {
		acl.updateStats(func() {
			acl.stats.cacheHits++
		})

		acl.logger.Debug("从缓存获取权限验证结果",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("has_permission", hasPermission))

		return &application.PermissionValidationResult{
			UserID:        userID,
			Permission:    permission,
			HasPermission: hasPermission,
			ValidatedAt:   time.Now(),
			CacheHit:      true,
		}, nil
	}

	// 缓存未命中，从RBAC服务验证权限
	acl.logger.Debug("缓存未命中，从RBAC服务验证权限",
		logging.NewField("user_id", userID),
		logging.NewField("permission", permission))

	validationResult, err := acl.rbacService.ValidateUserPermissionForAuth(ctx, userID, permission)
	if err != nil {
		acl.logger.Error("验证用户权限失败",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("failed to validate user permission: %w", err)
	}

	hasPermission = validationResult.HasPermission

	// 缓存权限验证结果，设置10分钟过期时间
	if cacheErr := acl.cache.SetPermissionCheck(ctx, userID, permission, hasPermission, 10*time.Minute); cacheErr != nil {
		acl.logger.Warn("缓存权限验证结果失败",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("error", cacheErr.Error()))
	}

	acl.logger.Info("权限验证完成",
		logging.NewField("user_id", userID),
		logging.NewField("permission", permission),
		logging.NewField("has_permission", hasPermission))

	return &application.PermissionValidationResult{
		UserID:        userID,
		Permission:    permission,
		HasPermission: hasPermission,
		ValidatedAt:   time.Now(),
		CacheHit:      false,
	}, nil
}

// BatchGetUserPermissions 批量获取用户权限
func (acl *RBACPermissionACL) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string]*application.UserPermissionsForAuth, error) {
	if len(userIDs) == 0 {
		return make(map[string]*application.UserPermissionsForAuth), nil
	}

	acl.updateStats(func() {
		acl.stats.totalRequests++
	})

	result := make(map[string]*application.UserPermissionsForAuth)
	uncachedUserIDs := []string{}

	// 首先尝试从缓存批量获取
	cachedPermissions, err := acl.cache.BatchGetUserPermissions(ctx, userIDs)
	if err == nil {
		for _, userID := range userIDs {
			if permissions, exists := cachedPermissions[userID]; exists && len(permissions) > 0 {
				// 同时获取用户角色
				roles, roleErr := acl.cache.GetUserRoles(ctx, userID)
				if roleErr == nil {
					acl.updateStats(func() {
						acl.stats.cacheHits++
					})

					result[userID] = &application.UserPermissionsForAuth{
						UserID:      userID,
						Roles:       roles,
						Permissions: permissions,
						LastUpdated: time.Now(),
						CacheHit:    true,
					}
					continue
				}
			}
			uncachedUserIDs = append(uncachedUserIDs, userID)
		}
	} else {
		uncachedUserIDs = userIDs
	}

	// 对于缓存未命中的用户，从RBAC服务获取
	if len(uncachedUserIDs) > 0 {
		acl.logger.Debug("批量从RBAC服务获取用户权限",
			logging.NewField("uncached_user_count", len(uncachedUserIDs)))

		// 使用goroutine并发获取权限信息
		type userPermResult struct {
			userID      string
			permissions []string
			roles       []string
			err         error
		}

		resultChan := make(chan userPermResult, len(uncachedUserIDs))

		for _, userID := range uncachedUserIDs {
			go func(uid string) {
				permissions, err := acl.rbacService.GetUserPermissions(ctx, uid)
				if err != nil {
					resultChan <- userPermResult{userID: uid, err: err}
					return
				}

				roles, err := acl.rbacService.GetUserRoles(ctx, uid)
				if err != nil {
					resultChan <- userPermResult{userID: uid, err: err}
					return
				}

				resultChan <- userPermResult{
					userID:      uid,
					permissions: permissions,
					roles:       roles,
				}
			}(userID)
		}

		// 收集结果
		batchPermissions := make(map[string][]string)
		batchRoles := make(map[string][]string)

		for i := 0; i < len(uncachedUserIDs); i++ {
			select {
			case res := <-resultChan:
				if res.err != nil {
					acl.logger.Warn("获取用户权限失败",
						logging.NewField("user_id", res.userID),
						logging.NewField("error", res.err.Error()))
					continue
				}

				result[res.userID] = &application.UserPermissionsForAuth{
					UserID:      res.userID,
					Roles:       res.roles,
					Permissions: res.permissions,
					LastUpdated: time.Now(),
					CacheHit:    false,
				}

				batchPermissions[res.userID] = res.permissions
				batchRoles[res.userID] = res.roles

			case <-ctx.Done():
				acl.logger.Error("批量获取用户权限超时", logging.NewField("error", ctx.Err().Error()))
				return result, ctx.Err()
			}
		}

		// 批量缓存权限信息
		if len(batchPermissions) > 0 {
			if cacheErr := acl.cache.BatchSetUserPermissions(ctx, batchPermissions, 15*time.Minute); cacheErr != nil {
				acl.logger.Warn("批量缓存用户权限失败", logging.NewField("error", cacheErr.Error()))
			}
		}

		acl.updateStats(func() {
			acl.stats.userPermissionCount += len(batchPermissions)
		})
	}

	acl.logger.Info("批量获取用户权限完成",
		logging.NewField("total_users", len(userIDs)),
		logging.NewField("cached_users", len(userIDs)-len(uncachedUserIDs)),
		logging.NewField("fetched_users", len(uncachedUserIDs)))

	return result, nil
}

// InvalidateUserPermissionCache 失效用户权限缓存
func (acl *RBACPermissionACL) InvalidateUserPermissionCache(ctx context.Context, userID string) error {
	acl.logger.Debug("失效用户权限缓存",
		logging.NewField("user_id", userID))

	// 失效用户相关的所有缓存
	if err := acl.cache.InvalidateUserCache(ctx, userID); err != nil {
		acl.logger.Error("失效用户缓存失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return fmt.Errorf("failed to invalidate user permission cache: %w", err)
	}

	acl.logger.Info("用户权限缓存失效成功",
		logging.NewField("user_id", userID))

	return nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (acl *RBACPermissionACL) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	acl.logger.Debug("刷新用户权限缓存",
		logging.NewField("user_id", userID))

	// 首先失效现有缓存
	if err := acl.InvalidateUserPermissionCache(ctx, userID); err != nil {
		return fmt.Errorf("failed to invalidate cache before refresh: %w", err)
	}

	// 从RBAC服务重新获取权限信息
	permissions, err := acl.rbacService.GetUserPermissions(ctx, userID)
	if err != nil {
		acl.logger.Error("刷新缓存时获取用户权限失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return fmt.Errorf("failed to get user permissions for cache refresh: %w", err)
	}

	roles, err := acl.rbacService.GetUserRoles(ctx, userID)
	if err != nil {
		acl.logger.Error("刷新缓存时获取用户角色失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return fmt.Errorf("failed to get user roles for cache refresh: %w", err)
	}

	// 重新缓存权限信息
	if err := acl.cache.SetUserPermissions(ctx, userID, permissions, 15*time.Minute); err != nil {
		acl.logger.Error("刷新缓存时设置用户权限失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return fmt.Errorf("failed to set user permissions cache: %w", err)
	}

	if err := acl.cache.SetUserRoles(ctx, userID, roles, 15*time.Minute); err != nil {
		acl.logger.Error("刷新缓存时设置用户角色失败",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()))
		return fmt.Errorf("failed to set user roles cache: %w", err)
	}

	acl.logger.Info("用户权限缓存刷新成功",
		logging.NewField("user_id", userID),
		logging.NewField("permissions_count", len(permissions)),
		logging.NewField("roles_count", len(roles)))

	return nil
}

// GetCacheStats 获取缓存统计信息
func (acl *RBACPermissionACL) GetCacheStats(ctx context.Context) (*application.PermissionCacheStats, error) {
	// 从底层缓存获取详细统计信息
	cacheStats, err := acl.cache.GetCacheStats(ctx)
	if err != nil {
		acl.logger.Error("获取缓存统计信息失败", logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("failed to get cache stats: %w", err)
	}

	// 获取当前统计信息
	acl.stats.mu.RLock()
	totalRequests := acl.stats.totalRequests
	cacheHits := acl.stats.cacheHits
	userPermissionCount := acl.stats.userPermissionCount
	validationCount := acl.stats.validationCount
	acl.stats.mu.RUnlock()

	// 计算缓存命中率
	var cacheHitRatio float64
	if totalRequests > 0 {
		cacheHitRatio = float64(cacheHits) / float64(totalRequests)
	}

	acl.logger.Info("获取缓存统计信息成功",
		logging.NewField("total_requests", totalRequests),
		logging.NewField("cache_hits", cacheHits),
		logging.NewField("cache_hit_ratio", cacheHitRatio),
		logging.NewField("user_permission_count", userPermissionCount),
		logging.NewField("validation_count", validationCount),
		logging.NewField("total_cache_size", cacheStats.TotalCacheSize),
		logging.NewField("memory_usage_bytes", cacheStats.MemoryUsage),
		logging.NewField("avg_response_time_ms", cacheStats.AverageResponseTime))

	return &application.PermissionCacheStats{
		UserPermissionCount:       userPermissionCount,
		PermissionValidationCount: validationCount,
		CacheHitRatio:             cacheHitRatio,
		TotalRequests:             totalRequests,
		CacheHits:                 cacheHits,
		LastUpdated:               time.Now(),

		// 新增底层缓存统计信息
		TotalCacheSize:           cacheStats.TotalCacheSize,
		MemoryUsage:              cacheStats.MemoryUsage,
		UserPermissionsCacheSize: cacheStats.UserPermissionsCacheSize,
		RolePermissionsCacheSize: cacheStats.RolePermissionsCacheSize,
		UserRolesCacheSize:       cacheStats.UserRolesCacheSize,
		PermissionCheckCacheSize: cacheStats.PermissionCheckCacheSize,
		AverageResponseTime:      cacheStats.AverageResponseTime,
		MaxResponseTime:          cacheStats.MaxResponseTime,
		MinResponseTime:          cacheStats.MinResponseTime,
		CacheEfficiency:          cacheStats.CacheEfficiency,
		InvalidationCount:        cacheStats.InvalidationCount,
	}, nil
}

// updateStats 线程安全地更新统计信息
func (acl *RBACPermissionACL) updateStats(updateFunc func()) {
	acl.stats.mu.Lock()
	defer acl.stats.mu.Unlock()
	updateFunc()
}
