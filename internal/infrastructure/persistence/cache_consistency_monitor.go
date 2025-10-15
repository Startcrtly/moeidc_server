package persistence

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"moeserver/internal/domain"
)

// CacheConsistencyMonitor 缓存一致性监控器
type CacheConsistencyMonitor struct {
	cache      RBACCache
	repository domain.RBACRepository
	config     *CacheConsistencyConfig
	
	// 监控指标
	inconsistencyCount int64
	validationCount    int64
	repairCount        int64
	
	// 控制
	stopChan chan struct{}
	wg       sync.WaitGroup
	mu       sync.RWMutex
}

// CacheConsistencyConfig 缓存一致性配置
type CacheConsistencyConfig struct {
	// 验证间隔
	ValidationInterval time.Duration
	
	// 批量验证大小
	BatchSize int
	
	// 不一致阈值（超过此阈值将触发全量同步）
	InconsistencyThreshold int
	
	// 自动修复开关
	AutoRepair bool
	
	// 验证超时
	ValidationTimeout time.Duration
	
	// 监控开关
	EnableMonitoring bool
}

// NewCacheConsistencyMonitor 创建缓存一致性监控器
func NewCacheConsistencyMonitor(
	cache RBACCache,
	repository domain.RBACRepository,
	config *CacheConsistencyConfig,
) *CacheConsistencyMonitor {
	if config == nil {
		config = &CacheConsistencyConfig{
			ValidationInterval:     5 * time.Minute,
			BatchSize:              100,
			InconsistencyThreshold: 10,
			AutoRepair:             true,
			ValidationTimeout:      30 * time.Second,
			EnableMonitoring:       true,
		}
	}

	return &CacheConsistencyMonitor{
		cache:      cache,
		repository: repository,
		config:     config,
		stopChan:   make(chan struct{}),
	}
}

// Start 启动监控器
func (m *CacheConsistencyMonitor) Start(ctx context.Context) error {
	if !m.config.EnableMonitoring {
		return nil
	}

	m.wg.Add(1)
	go m.monitorLoop(ctx)
	
	log.Printf("Cache consistency monitor started with interval: %v", m.config.ValidationInterval)
	return nil
}

// Stop 停止监控器
func (m *CacheConsistencyMonitor) Stop() error {
	close(m.stopChan)
	m.wg.Wait()
	log.Printf("Cache consistency monitor stopped")
	return nil
}

// monitorLoop 监控循环
func (m *CacheConsistencyMonitor) monitorLoop(ctx context.Context) {
	defer m.wg.Done()
	
	ticker := time.NewTicker(m.config.ValidationInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopChan:
			return
		case <-ticker.C:
			if err := m.validateConsistency(ctx); err != nil {
				log.Printf("Cache consistency validation failed: %v", err)
			}
		}
	}
}

// validateConsistency 验证缓存一致性
func (m *CacheConsistencyMonitor) validateConsistency(ctx context.Context) error {
	validationCtx, cancel := context.WithTimeout(ctx, m.config.ValidationTimeout)
	defer cancel()

	m.mu.Lock()
	m.validationCount++
	m.mu.Unlock()

	// 1. 验证用户权限一致性
	if err := m.validateUserPermissionsConsistency(validationCtx); err != nil {
		log.Printf("User permissions consistency validation failed: %v", err)
	}

	// 2. 验证角色权限一致性
	if err := m.validateRolePermissionsConsistency(validationCtx); err != nil {
		log.Printf("Role permissions consistency validation failed: %v", err)
	}

	// 3. 验证用户角色一致性
	if err := m.validateUserRolesConsistency(validationCtx); err != nil {
		log.Printf("User roles consistency validation failed: %v", err)
	}

	// 4. 检查是否需要全量同步
	m.mu.RLock()
	inconsistencyCount := m.inconsistencyCount
	m.mu.RUnlock()

	if inconsistencyCount > int64(m.config.InconsistencyThreshold) {
		log.Printf("Inconsistency count (%d) exceeded threshold (%d), triggering full sync", 
			inconsistencyCount, m.config.InconsistencyThreshold)
		
		if err := m.performFullSync(validationCtx); err != nil {
			return fmt.Errorf("full sync failed: %w", err)
		}
		
		// 重置不一致计数
		m.mu.Lock()
		m.inconsistencyCount = 0
		m.mu.Unlock()
	}

	return nil
}

// validateUserPermissionsConsistency 验证用户权限一致性
func (m *CacheConsistencyMonitor) validateUserPermissionsConsistency(ctx context.Context) error {
	// 获取活跃用户列表
	activeUsers, err := m.repository.GetActiveUsers(ctx, m.config.BatchSize)
	if err != nil {
		return fmt.Errorf("failed to get active users: %w", err)
	}

	inconsistencies := 0
	for _, userRole := range activeUsers {
		userID := userRole.UserID().String()
		
		// 从缓存获取用户权限
		cachedPermissions, err := m.cache.GetUserPermissions(ctx, userID)
		if err != nil {
			continue // 缓存未命中，跳过
		}

		// 从数据库计算用户权限
		dbPermissions, err := m.calculateUserPermissionsFromDB(ctx, userID)
		if err != nil {
			continue // 数据库查询失败，跳过
		}

		// 比较权限
		if !m.comparePermissions(cachedPermissions, dbPermissions) {
			inconsistencies++
			m.mu.Lock()
			m.inconsistencyCount++
			m.mu.Unlock()

			log.Printf("User permissions inconsistency detected for user: %s", userID)

			// 自动修复
			if m.config.AutoRepair {
				if err := m.repairUserPermissions(ctx, userID, dbPermissions); err != nil {
					log.Printf("Failed to repair user permissions for user %s: %v", userID, err)
				} else {
					m.mu.Lock()
					m.repairCount++
					m.mu.Unlock()
				}
			}
		}
	}

	if inconsistencies > 0 {
		log.Printf("Found %d user permission inconsistencies", inconsistencies)
	}

	return nil
}

// validateRolePermissionsConsistency 验证角色权限一致性
func (m *CacheConsistencyMonitor) validateRolePermissionsConsistency(ctx context.Context) error {
	// 获取常用角色列表
	commonRoles, err := m.repository.GetCommonRoles(ctx, m.config.BatchSize)
	if err != nil {
		return fmt.Errorf("failed to get common roles: %w", err)
	}

	inconsistencies := 0
	for _, role := range commonRoles {
		roleID := role.RoleID().String()
		
		// 从缓存获取角色权限
		cachedPermissions, err := m.cache.GetRolePermissions(ctx, roleID)
		if err != nil {
			continue // 缓存未命中，跳过
		}

		// 从数据库获取角色权限
		dbPermissions, err := m.repository.FindRolePermissions(ctx, role.RoleID())
		if err != nil {
			continue // 数据库查询失败，跳过
		}

		dbPermissionCodes := make([]string, len(dbPermissions))
		for i, perm := range dbPermissions {
			dbPermissionCodes[i] = perm.Code().Value()
		}

		// 比较权限
		if !m.comparePermissions(cachedPermissions, dbPermissionCodes) {
			inconsistencies++
			m.mu.Lock()
			m.inconsistencyCount++
			m.mu.Unlock()

			log.Printf("Role permissions inconsistency detected for role: %s", roleID)

			// 自动修复
			if m.config.AutoRepair {
				if err := m.repairRolePermissions(ctx, roleID, dbPermissionCodes); err != nil {
					log.Printf("Failed to repair role permissions for role %s: %v", roleID, err)
				} else {
					m.mu.Lock()
					m.repairCount++
					m.mu.Unlock()
				}
			}
		}
	}

	if inconsistencies > 0 {
		log.Printf("Found %d role permission inconsistencies", inconsistencies)
	}

	return nil
}

// validateUserRolesConsistency 验证用户角色一致性
func (m *CacheConsistencyMonitor) validateUserRolesConsistency(ctx context.Context) error {
	// 获取活跃用户列表
	activeUsers, err := m.repository.GetActiveUsers(ctx, m.config.BatchSize)
	if err != nil {
		return fmt.Errorf("failed to get active users: %w", err)
	}

	inconsistencies := 0
	for _, userRole := range activeUsers {
		userID := userRole.UserID().String()
		
		// 从缓存获取用户角色
		cachedRoles, err := m.cache.GetUserRoles(ctx, userID)
		if err != nil {
			continue // 缓存未命中，跳过
		}

		// 从数据库获取用户角色
		dbUserRoles, err := m.repository.FindActiveUserRoles(ctx, userRole.UserID())
		if err != nil {
			continue // 数据库查询失败，跳过
		}

		dbRoleIDs := make([]string, len(dbUserRoles))
		for i, ur := range dbUserRoles {
			dbRoleIDs[i] = ur.RoleID().String()
		}

		// 比较角色
		if !m.compareRoles(cachedRoles, dbRoleIDs) {
			inconsistencies++
			m.mu.Lock()
			m.inconsistencyCount++
			m.mu.Unlock()

			log.Printf("User roles inconsistency detected for user: %s", userID)

			// 自动修复
			if m.config.AutoRepair {
				if err := m.repairUserRoles(ctx, userID, dbRoleIDs); err != nil {
					log.Printf("Failed to repair user roles for user %s: %v", userID, err)
				} else {
					m.mu.Lock()
					m.repairCount++
					m.mu.Unlock()
				}
			}
		}
	}

	if inconsistencies > 0 {
		log.Printf("Found %d user role inconsistencies", inconsistencies)
	}

	return nil
}

// calculateUserPermissionsFromDB 从数据库计算用户权限
func (m *CacheConsistencyMonitor) calculateUserPermissionsFromDB(ctx context.Context, userID string) ([]string, error) {
	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户角色
	userRoles, err := m.repository.FindActiveUserRoles(ctx, userIDObj)
	if err != nil {
		return nil, fmt.Errorf("failed to find user roles: %w", err)
	}

	// 收集所有权限
	permissionSet := make(map[string]bool)
	for _, userRole := range userRoles {
		permissions, err := m.repository.FindRolePermissions(ctx, userRole.RoleID())
		if err != nil {
			continue // 跳过查询失败的角色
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

// comparePermissions 比较权限列表
func (m *CacheConsistencyMonitor) comparePermissions(cached, db []string) bool {
	if len(cached) != len(db) {
		return false
	}

	cachedSet := make(map[string]bool)
	for _, perm := range cached {
		cachedSet[perm] = true
	}

	for _, perm := range db {
		if !cachedSet[perm] {
			return false
		}
	}

	return true
}

// compareRoles 比较角色列表
func (m *CacheConsistencyMonitor) compareRoles(cached, db []string) bool {
	if len(cached) != len(db) {
		return false
	}

	cachedSet := make(map[string]bool)
	for _, role := range cached {
		cachedSet[role] = true
	}

	for _, role := range db {
		if !cachedSet[role] {
			return false
		}
	}

	return true
}

// repairUserPermissions 修复用户权限缓存
func (m *CacheConsistencyMonitor) repairUserPermissions(ctx context.Context, userID string, permissions []string) error {
	return m.cache.SetUserPermissions(ctx, userID, permissions, 0)
}

// repairRolePermissions 修复角色权限缓存
func (m *CacheConsistencyMonitor) repairRolePermissions(ctx context.Context, roleID string, permissions []string) error {
	return m.cache.SetRolePermissions(ctx, roleID, permissions, 0)
}

// repairUserRoles 修复用户角色缓存
func (m *CacheConsistencyMonitor) repairUserRoles(ctx context.Context, userID string, roles []string) error {
	return m.cache.SetUserRoles(ctx, userID, roles, 0)
}

// performFullSync 执行全量同步
func (m *CacheConsistencyMonitor) performFullSync(ctx context.Context) error {
	log.Printf("Starting full cache sync...")

	// 1. 清空所有缓存
	if err := m.cache.InvalidateAllCache(ctx); err != nil {
		return fmt.Errorf("failed to invalidate all cache: %w", err)
	}

	// 2. 预热常用数据
	if err := m.warmupCommonData(ctx); err != nil {
		log.Printf("Failed to warmup common data: %v", err)
	}

	log.Printf("Full cache sync completed")
	return nil
}

// warmupCommonData 预热常用数据
func (m *CacheConsistencyMonitor) warmupCommonData(ctx context.Context) error {
	var permissions []*domain.Permission
	var userRoles []*domain.UserRole
	var err error

	// 预热常用角色
	commonRoles, err := m.repository.GetCommonRoles(ctx, 50)
	if err == nil {
		for _, role := range commonRoles {
			roleID := role.RoleID().String()
			permissions, err = m.repository.FindRolePermissions(ctx, role.RoleID())
			if err != nil {
				continue
			}

			permissionCodes := make([]string, len(permissions))
			for i, perm := range permissions {
				permissionCodes[i] = perm.Code().Value()
			}

			if err = m.cache.SetRolePermissions(ctx, roleID, permissionCodes, 0); err != nil {
				log.Printf("Failed to set role permissions for role %s: %v", roleID, err)
			}
		}
	}

	// 预热活跃用户
	activeUsers, err := m.repository.GetActiveUsers(ctx, 100)
	if err == nil {
		for _, userRole := range activeUsers {
			userID := userRole.UserID().String()
			
			// 预热用户权限
			var userPermissions []string
			userPermissions, err = m.calculateUserPermissionsFromDB(ctx, userID)
			if err == nil {
				if err = m.cache.SetUserPermissions(ctx, userID, userPermissions, 0); err != nil {
					log.Printf("Failed to set user permissions for user %s: %v", userID, err)
				}
			}

			// 预热用户角色
			userRoles, err = m.repository.FindActiveUserRoles(ctx, userRole.UserID())
			if err == nil {
				roleIDs := make([]string, len(userRoles))
				for i, ur := range userRoles {
					roleIDs[i] = ur.RoleID().String()
				}
				if err = m.cache.SetUserRoles(ctx, userID, roleIDs, 0); err != nil {
					log.Printf("Failed to set user roles for user %s: %v", userID, err)
				}
			}
		}
	}

	return nil
}

// GetStats 获取监控统计信息
func (m *CacheConsistencyMonitor) GetStats() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return map[string]interface{}{
		"validation_count":    m.validationCount,
		"inconsistency_count": m.inconsistencyCount,
		"repair_count":        m.repairCount,
		"config":              m.config,
	}
}