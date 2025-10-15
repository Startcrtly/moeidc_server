package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// RBACCache RBAC缓存接口
type RBACCache interface {
	// 用户权限缓存
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error
	InvalidateUserPermissions(ctx context.Context, userID string) error

	// 角色权限缓存
	GetRolePermissions(ctx context.Context, roleID string) ([]string, error)
	SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error
	InvalidateRolePermissions(ctx context.Context, roleID string) error

	// 用户角色缓存
	GetUserRoles(ctx context.Context, userID string) ([]string, error)
	SetUserRoles(ctx context.Context, userID string, roles []string, ttl time.Duration) error
	InvalidateUserRoles(ctx context.Context, userID string) error

	// 权限检查缓存
	HasPermission(ctx context.Context, userID, permissionCode string) (bool, bool, error) // value, exists, error
	SetPermissionCheck(ctx context.Context, userID, permissionCode string, hasPermission bool, ttl time.Duration) error
	InvalidatePermissionCheck(ctx context.Context, userID, permissionCode string) error

	// 批量操作
	BatchHasPermissions(ctx context.Context, userID string, permissionCodes []string) (map[string]bool, error)
	BatchSetPermissionChecks(ctx context.Context, userID string, permissions map[string]bool, ttl time.Duration) error
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)
	BatchSetUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error

	// 缓存预热
	WarmupUserPermissions(ctx context.Context, userIDs []string) error
	WarmupRolePermissions(ctx context.Context, roleIDs []string) error
	WarmupCommonPermissions(ctx context.Context) error

	// 智能缓存失效
	InvalidateRolePermissionCache(ctx context.Context, roleID string, permissionCode string) error
	InvalidateUserRoleCache(ctx context.Context, userID string, roleID string) error
	
	// JWT Token黑名单管理
	AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)
	
	// 缓存一致性检查
	ValidateCacheConsistency(ctx context.Context, repository domain.RBACRepository) (*CacheConsistencyReport, error)
	
	// 缓存优化
	OptimizeCacheKeys(ctx context.Context) error
	CleanupExpiredKeys(ctx context.Context) error

	// 基础缓存失效
	InvalidateUserCache(ctx context.Context, userID string) error
	InvalidateRoleCache(ctx context.Context, roleID string) error
	InvalidatePermissionCache(ctx context.Context, permissionCode string) error
	InvalidateAllCache(ctx context.Context) error

	// 缓存同步和一致性
	SyncCacheWithDatabase(ctx context.Context, repository domain.RBACRepository) error

	// 缓存统计
	GetCacheStats(ctx context.Context) (*CacheStats, error)

	// 健康检查
	HealthCheck(ctx context.Context) error
}

// CacheStats 缓存统计信息
type CacheStats struct {
	UserPermissionsCacheSize int64   `json:"user_permissions_cache_size"`
	RolePermissionsCacheSize int64   `json:"role_permissions_cache_size"`
	UserRolesCacheSize       int64   `json:"user_roles_cache_size"`
	PermissionCheckCacheSize int64   `json:"permission_check_cache_size"`
	TotalCacheSize           int64   `json:"total_cache_size"`
	TotalKeys                int64   `json:"total_keys"`
	MemoryUsage              int64   `json:"memory_usage"`
	HitRate                  float64 `json:"hit_rate"`
	MissRate                 float64 `json:"miss_rate"`
	
	// 新增性能指标
	CacheHits                int64   `json:"cache_hits"`
	CacheMisses              int64   `json:"cache_misses"`
	InvalidationCount        int64   `json:"invalidation_count"`
	ConsistencyCheckCount    int64   `json:"consistency_check_count"`
	ConsistencyErrors        int64   `json:"consistency_errors"`
	AverageResponseTime      float64 `json:"average_response_time_ms"`
	MaxResponseTime          float64 `json:"max_response_time_ms"`
	MinResponseTime          float64 `json:"min_response_time_ms"`
	LastSyncTime             int64   `json:"last_sync_time"`
	CacheEfficiency          float64 `json:"cache_efficiency"`
}

// DragonflyDBRBACCache 基于DragonflyDB的RBAC缓存实现
type DragonflyDBRBACCache struct {
	client DragonflyClient
	config *RBACCacheConfig
	
	// 性能统计计数器
	cacheHits         int64
	cacheMisses       int64
	invalidationCount int64
	consistencyChecks int64
	consistencyErrors int64
	
	// 响应时间跟踪
	totalResponseTime time.Duration
	maxResponseTime   time.Duration
	minResponseTime   time.Duration
	requestCount      int64
}

// RBACCacheConfig RBAC缓存配置
type RBACCacheConfig struct {
	KeyPrefix          string        `json:"key_prefix"`
	DefaultTTL         time.Duration `json:"default_ttl"`
	UserPermissionsTTL time.Duration `json:"user_permissions_ttl"`
	RolePermissionsTTL time.Duration `json:"role_permissions_ttl"`
	UserRolesTTL       time.Duration `json:"user_roles_ttl"`
	PermissionCheckTTL time.Duration `json:"permission_check_ttl"`
	EnableCompression  bool          `json:"enable_compression"`
	MaxCacheSize       int64         `json:"max_cache_size"`
	CleanupInterval    time.Duration `json:"cleanup_interval"`
}

// DefaultRBACCacheConfig 默认RBAC缓存配置
func DefaultRBACCacheConfig() *RBACCacheConfig {
	return &RBACCacheConfig{
		KeyPrefix:          "rbac",
		DefaultTTL:         30 * time.Minute,
		UserPermissionsTTL: 15 * time.Minute,
		RolePermissionsTTL: 60 * time.Minute,
		UserRolesTTL:       30 * time.Minute,
		PermissionCheckTTL: 10 * time.Minute,
		EnableCompression:  false,
		MaxCacheSize:       1000000, // 100万条记录
		CleanupInterval:    5 * time.Minute,
	}
}

// NewDragonflyRBACCache 创建基于DragonflyDB的RBAC缓存实例
func NewDragonflyRBACCache(client DragonflyClient, config *RBACCacheConfig) *DragonflyDBRBACCache {
	if config == nil {
		config = DefaultRBACCacheConfig()
	}
	return &DragonflyDBRBACCache{
		client: client,
		config: config,
	}
}

// GetUserPermissions 获取用户权限缓存
func (c *DragonflyDBRBACCache) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	start := time.Now()
	defer func() {
		c.trackResponseTime(time.Since(start))
	}()
	
	key := c.buildUserPermissionsKey(userID)
	data, err := c.client.Get(ctx, key)
	if err != nil {
		c.cacheMisses++
		return nil, err
	}

	c.cacheHits++
	var permissions []string
	if err := json.Unmarshal([]byte(data), &permissions); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user permissions: %w", err)
	}

	return permissions, nil
}

// SetUserPermissions 设置用户权限缓存
func (c *DragonflyDBRBACCache) SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error {
	key := c.buildUserPermissionsKey(userID)

	data, err := json.Marshal(permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal user permissions: %w", err)
	}

	if ttl == 0 {
		ttl = c.config.UserPermissionsTTL
	}

	return c.client.Set(ctx, key, string(data), ttl)
}

// InvalidateUserPermissions 失效用户权限缓存
func (c *DragonflyDBRBACCache) InvalidateUserPermissions(ctx context.Context, userID string) error {
	key := c.buildUserPermissionsKey(userID)
	c.invalidationCount++
	return c.client.Del(ctx, key)
}

// GetRolePermissions 获取角色权限缓存
func (c *DragonflyDBRBACCache) GetRolePermissions(ctx context.Context, roleID string) ([]string, error) {
	start := time.Now()
	defer func() {
		c.trackResponseTime(time.Since(start))
	}()
	
	key := c.buildRolePermissionsKey(roleID)
	data, err := c.client.Get(ctx, key)
	if err != nil {
		c.cacheMisses++
		return nil, err
	}

	c.cacheHits++
	var permissions []string
	if err := json.Unmarshal([]byte(data), &permissions); err != nil {
		return nil, fmt.Errorf("failed to unmarshal role permissions: %w", err)
	}

	return permissions, nil
}

// SetRolePermissions 设置角色权限缓存
func (c *DragonflyDBRBACCache) SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error {
	key := c.buildRolePermissionsKey(roleID)

	data, err := json.Marshal(permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal role permissions: %w", err)
	}

	if ttl == 0 {
		ttl = c.config.RolePermissionsTTL
	}

	return c.client.Set(ctx, key, string(data), ttl)
}

// InvalidateRolePermissions 失效角色权限缓存
func (c *DragonflyDBRBACCache) InvalidateRolePermissions(ctx context.Context, roleID string) error {
	key := c.buildRolePermissionsKey(roleID)
	c.invalidationCount++
	return c.client.Del(ctx, key)
}

// GetUserRoles 获取用户角色缓存
func (c *DragonflyDBRBACCache) GetUserRoles(ctx context.Context, userID string) ([]string, error) {
	start := time.Now()
	defer func() {
		c.trackResponseTime(time.Since(start))
	}()
	
	key := c.buildUserRolesKey(userID)
	data, err := c.client.Get(ctx, key)
	if err != nil {
		c.cacheMisses++
		return nil, err
	}

	c.cacheHits++
	var roles []string
	if err := json.Unmarshal([]byte(data), &roles); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user roles: %w", err)
	}

	return roles, nil
}

// SetUserRoles 设置用户角色缓存
func (c *DragonflyDBRBACCache) SetUserRoles(ctx context.Context, userID string, roles []string, ttl time.Duration) error {
	key := c.buildUserRolesKey(userID)

	data, err := json.Marshal(roles)
	if err != nil {
		return fmt.Errorf("failed to marshal user roles: %w", err)
	}

	if ttl == 0 {
		ttl = c.config.UserRolesTTL
	}

	return c.client.Set(ctx, key, string(data), ttl)
}

// InvalidateUserRoles 失效用户角色缓存
func (c *DragonflyDBRBACCache) InvalidateUserRoles(ctx context.Context, userID string) error {
	key := c.buildUserRolesKey(userID)
	c.invalidationCount++
	return c.client.Del(ctx, key)
}

// HasPermission 检查权限缓存
func (c *DragonflyDBRBACCache) HasPermission(ctx context.Context, userID, permissionCode string) (bool, bool, error) {
	start := time.Now()
	defer func() {
		c.trackResponseTime(time.Since(start))
	}()
	
	key := c.buildPermissionCheckKey(userID, permissionCode)
	data, err := c.client.Get(ctx, key)
	if err != nil {
		c.cacheMisses++
		return false, false, err
	}

	c.cacheHits++
	hasPermission := data == "true"
	return hasPermission, true, nil
}

// SetPermissionCheck 设置权限检查缓存
func (c *DragonflyDBRBACCache) SetPermissionCheck(ctx context.Context, userID, permissionCode string, hasPermission bool, ttl time.Duration) error {
	key := c.buildPermissionCheckKey(userID, permissionCode)

	value := "false"
	if hasPermission {
		value = "true"
	}

	if ttl == 0 {
		ttl = c.config.PermissionCheckTTL
	}

	return c.client.Set(ctx, key, value, ttl)
}

// InvalidatePermissionCheck 失效权限检查缓存
func (c *DragonflyDBRBACCache) InvalidatePermissionCheck(ctx context.Context, userID, permissionCode string) error {
	key := c.buildPermissionCheckKey(userID, permissionCode)
	c.invalidationCount++
	return c.client.Del(ctx, key)
}

// InvalidateUserCache 失效用户相关的所有缓存
func (c *DragonflyDBRBACCache) InvalidateUserCache(ctx context.Context, userID string) error {
	// 构建用户相关的所有key
	keys := []string{
		c.buildUserPermissionsKey(userID),
		c.buildUserRolesKey(userID),
	}

	// 获取用户的权限检查缓存key
	permissionCheckPattern := fmt.Sprintf("%s:permission_check:%s:*", c.config.KeyPrefix, userID)
	permissionCheckKeys, err := c.client.Keys(ctx, permissionCheckPattern)
	if err == nil {
		keys = append(keys, permissionCheckKeys...)
	}

	// 批量删除所有相关缓存
	if len(keys) > 0 {
		return c.client.Del(ctx, keys...)
	}

	return nil
}

// trackResponseTime 跟踪响应时间
func (c *DragonflyDBRBACCache) trackResponseTime(duration time.Duration) {
	c.requestCount++
	c.totalResponseTime += duration
	
	// 更新最大响应时间
	if duration > c.maxResponseTime {
		c.maxResponseTime = duration
	}
	
	// 更新最小响应时间（初始化或找到更小值）
	if c.minResponseTime == 0 || duration < c.minResponseTime {
		c.minResponseTime = duration
	}
}

// InvalidateRoleCache 失效角色相关的所有缓存（改进版）
func (c *DragonflyDBRBACCache) InvalidateRoleCache(ctx context.Context, roleID string) error {
	// 构建角色相关的key
	roleKey := c.buildRolePermissionsKey(roleID)

	// 获取所有拥有该角色的用户，并失效他们的缓存
	userRolePattern := fmt.Sprintf("%s:user_roles:*", c.config.KeyPrefix)
	userRoleKeys, err := c.client.Keys(ctx, userRolePattern)
	if err != nil {
		return fmt.Errorf("failed to get user role keys: %w", err)
	}

	keysToDelete := []string{roleKey}

	// 检查每个用户角色缓存，如果包含该角色则失效相关缓存
	for _, userRoleKey := range userRoleKeys {
		roles, err := c.client.SMembers(ctx, userRoleKey)
		if err != nil {
			continue
		}

		// 检查是否包含该角色
		for _, role := range roles {
			if role == roleID {
				// 提取用户ID并失效相关缓存
				parts := strings.Split(userRoleKey, ":")
				if len(parts) >= 3 {
					userID := parts[len(parts)-1]
					keysToDelete = append(keysToDelete,
						c.buildUserPermissionsKey(userID),
						userRoleKey,
					)

					// 获取该用户的权限检查缓存
					permissionCheckPattern := fmt.Sprintf("%s:permission_check:%s:*", c.config.KeyPrefix, userID)
					permissionCheckKeys, err := c.client.Keys(ctx, permissionCheckPattern)
					if err == nil {
						keysToDelete = append(keysToDelete, permissionCheckKeys...)
					}
				}
				break
			}
		}
	}

	// 批量删除所有相关缓存
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// InvalidatePermissionCache 失效权限相关的所有缓存（新增方法）
func (c *DragonflyDBRBACCache) InvalidatePermissionCache(ctx context.Context, permissionCode string) error {
	// 获取所有权限检查缓存key
	permissionCheckPattern := fmt.Sprintf("%s:permission_check:*:%s", c.config.KeyPrefix, permissionCode)
	permissionCheckKeys, err := c.client.Keys(ctx, permissionCheckPattern)
	if err != nil {
		return fmt.Errorf("failed to get permission check keys: %w", err)
	}

	// 获取所有用户权限缓存，检查是否包含该权限
	userPermissionsPattern := fmt.Sprintf("%s:user_permissions:*", c.config.KeyPrefix)
	userPermissionsKeys, err := c.client.Keys(ctx, userPermissionsPattern)
	if err != nil {
		return fmt.Errorf("failed to get user permissions keys: %w", err)
	}

	keysToDelete := permissionCheckKeys

	// 检查每个用户权限缓存
	for _, userPermKey := range userPermissionsKeys {
		permissions, permErr := c.client.SMembers(ctx, userPermKey)
		if permErr != nil {
			continue
		}

		// 检查是否包含该权限
		for _, perm := range permissions {
			if perm == permissionCode {
				keysToDelete = append(keysToDelete, userPermKey)
				break
			}
		}
	}

	// 获取所有角色权限缓存，检查是否包含该权限
	rolePermissionsPattern := fmt.Sprintf("%s:role_permissions:*", c.config.KeyPrefix)
	rolePermissionsKeys, err := c.client.Keys(ctx, rolePermissionsPattern)
	if err == nil {
		for _, rolePermKey := range rolePermissionsKeys {
			permissions, err := c.client.SMembers(ctx, rolePermKey)
			if err != nil {
				continue
			}

			// 检查是否包含该权限
			for _, perm := range permissions {
				if perm == permissionCode {
					keysToDelete = append(keysToDelete, rolePermKey)
					break
				}
			}
		}
	}

	// 批量删除所有相关缓存
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// SyncCacheWithDatabase 同步缓存与数据库（新增方法）
func (c *DragonflyDBRBACCache) SyncCacheWithDatabase(ctx context.Context, repository domain.RBACRepository) error {
	// 获取所有缓存的用户ID
	userPermissionsPattern := fmt.Sprintf("%s:user_permissions:*", c.config.KeyPrefix)
	userPermissionsKeys, err := c.client.Keys(ctx, userPermissionsPattern)
	if err != nil {
		return fmt.Errorf("failed to get user permissions keys: %w", err)
	}

	// 验证每个用户的权限缓存
	for _, key := range userPermissionsKeys {
		parts := strings.Split(key, ":")
		if len(parts) < 3 {
			continue
		}

		userIDStr := parts[len(parts)-1]
		userID, err := domain.NewUserIDFromString(userIDStr)
		if err != nil {
			continue
		}

		// 从数据库获取最新权限
		dbPermissions, err := repository.FindUserPermissionCodes(ctx, userID)
		if err != nil {
			continue
		}

		// 从缓存获取权限
		cachedPermissions, err := c.client.SMembers(ctx, key)
		if err != nil {
			continue
		}

		// 比较权限是否一致
		if !c.comparePermissions(dbPermissions, cachedPermissions) {
			// 权限不一致，更新缓存
			c.InvalidateUserPermissions(ctx, userIDStr)
			c.SetUserPermissions(ctx, userIDStr, dbPermissions, c.config.UserPermissionsTTL)
		}
	}

	return nil
}

// comparePermissions 比较两个权限列表是否相同
func (c *DragonflyDBRBACCache) comparePermissions(dbPerms []string, cachedPerms []string) bool {
	if len(dbPerms) != len(cachedPerms) {
		return false
	}

	// 转换为map进行比较
	dbPermMap := make(map[string]bool)
	for _, perm := range dbPerms {
		dbPermMap[perm] = true
	}

	for _, perm := range cachedPerms {
		if !dbPermMap[perm] {
			return false
		}
	}

	return true
}

// WarmupUserPermissions 预热指定用户的权限缓存
func (r *CachedRBACRepository) WarmupUserPermissions(ctx context.Context, userIDs []string) error {
	r.logger.Debug("开始预热用户权限缓存", 
		logging.NewField("user_count", len(userIDs)))
	
	for _, userIDStr := range userIDs {
		userID, err := domain.NewUserIDFromString(userIDStr)
		if err != nil {
			r.logger.Warn("无效的用户ID，跳过预热", 
				logging.NewField("user_id", userIDStr),
				logging.NewField("error", err.Error()))
			continue // 跳过无效的用户ID
		}

		// 预加载用户权限
		permissions, err := r.repository.FindUserPermissions(ctx, userID)
		if err != nil {
			r.logger.Warn("获取用户权限失败，跳过预热", 
				logging.NewField("user_id", userIDStr),
				logging.NewField("error", err.Error()))
			continue // 跳过错误，继续处理其他用户
		}

		// 转换为字符串切片并缓存
		permissionCodes := make([]string, len(permissions))
		for i, perm := range permissions {
			permissionCodes[i] = perm.Code().Value()
		}
		r.cache.SetUserPermissions(ctx, userIDStr, permissionCodes, r.cache.(*DragonflyDBRBACCache).config.UserPermissionsTTL)

		// 预加载用户角色
		roles, err := r.repository.FindUserRoles(ctx, userID)
		if err != nil {
			r.logger.Warn("获取用户角色失败，跳过角色预热", 
				logging.NewField("user_id", userIDStr),
				logging.NewField("error", err.Error()))
			continue
		}

		roleIDs := make([]string, len(roles))
		for i, role := range roles {
			roleIDs[i] = role.RoleID().Value()
		}
		r.cache.SetUserRoles(ctx, userIDStr, roleIDs, r.cache.(*DragonflyDBRBACCache).config.UserRolesTTL)
	}
	
	r.logger.Debug("用户权限缓存预热完成", 
		logging.NewField("user_count", len(userIDs)))

	return nil
}

// WarmupRolePermissions 预热指定角色的权限缓存
func (r *CachedRBACRepository) WarmupRolePermissions(ctx context.Context, roleIDs []string) error {
	r.logger.Debug("开始预热角色权限缓存", 
		logging.NewField("role_count", len(roleIDs)))
	
	for _, roleIDStr := range roleIDs {
		roleID, err := domain.NewRoleIDFromString(roleIDStr)
		if err != nil {
			r.logger.Warn("无效的角色ID，跳过预热", 
				logging.NewField("role_id", roleIDStr),
				logging.NewField("error", err.Error()))
			continue // 跳过无效的角色ID
		}

		// 预加载角色权限
		permissions, err := r.repository.FindRolePermissions(ctx, roleID)
		if err != nil {
			r.logger.Warn("获取角色权限失败，跳过预热", 
				logging.NewField("role_id", roleIDStr),
				logging.NewField("error", err.Error()))
			continue // 跳过错误，继续处理其他角色
		}

		// 转换为字符串切片并缓存
		permissionCodes := make([]string, len(permissions))
		for i, perm := range permissions {
			permissionCodes[i] = perm.Code().Value()
		}
		r.cache.SetRolePermissions(ctx, roleIDStr, permissionCodes, r.cache.(*DragonflyDBRBACCache).config.RolePermissionsTTL)
	}
	
	r.logger.Debug("角色权限缓存预热完成", 
		logging.NewField("role_count", len(roleIDs)))

	return nil
}

// InvalidateAllCache 失效所有缓存
func (c *DragonflyDBRBACCache) InvalidateAllCache(ctx context.Context) error {
	pattern := fmt.Sprintf("%s:*", c.config.KeyPrefix)
	keys, err := c.client.Keys(ctx, pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys: %w", err)
	}

	if len(keys) > 0 {
		return c.client.Del(ctx, keys...)
	}

	return nil
}

// GetCacheStats 获取缓存统计信息
func (c *DragonflyDBRBACCache) GetCacheStats(ctx context.Context) (*CacheStats, error) {
	stats := &CacheStats{}

	// 获取各类缓存的大小
	patterns := map[string]*int64{
		fmt.Sprintf("%s:user_permissions:*", c.config.KeyPrefix): &stats.UserPermissionsCacheSize,
		fmt.Sprintf("%s:role_permissions:*", c.config.KeyPrefix): &stats.RolePermissionsCacheSize,
		fmt.Sprintf("%s:user_roles:*", c.config.KeyPrefix):       &stats.UserRolesCacheSize,
		fmt.Sprintf("%s:permission_check:*", c.config.KeyPrefix): &stats.PermissionCheckCacheSize,
	}

	for pattern, sizePtr := range patterns {
		keys, err := c.client.Keys(ctx, pattern)
		if err != nil {
			continue // 忽略错误，继续统计其他类型
		}
		*sizePtr = int64(len(keys))
		stats.TotalCacheSize += *sizePtr
	}

	// 设置总键数
	stats.TotalKeys = stats.TotalCacheSize

	// 设置内存使用量（简化处理，实际应用中可能需要更精确的计算）
	stats.MemoryUsage = stats.TotalKeys * 1024 // 假设每个键平均占用1KB

	// 设置性能统计指标
	stats.CacheHits = c.cacheHits
	stats.CacheMisses = c.cacheMisses
	stats.InvalidationCount = c.invalidationCount
	stats.ConsistencyCheckCount = c.consistencyChecks
	stats.ConsistencyErrors = c.consistencyErrors

	// 计算命中率和未命中率
	totalRequests := stats.CacheHits + stats.CacheMisses
	if totalRequests > 0 {
		stats.HitRate = float64(stats.CacheHits) / float64(totalRequests)
		stats.MissRate = float64(stats.CacheMisses) / float64(totalRequests)
	}

	// 计算缓存效率（命中率 * 缓存大小利用率）
	if stats.TotalKeys > 0 {
		utilizationRate := float64(stats.TotalKeys) / float64(c.config.MaxCacheSize)
		stats.CacheEfficiency = stats.HitRate * utilizationRate
	}

	// 设置最后同步时间
	stats.LastSyncTime = time.Now().Unix()

	// 设置响应时间统计
	if c.requestCount > 0 {
		stats.AverageResponseTime = float64(c.totalResponseTime.Nanoseconds()) / float64(c.requestCount) / 1e6 // 转换为毫秒
		stats.MaxResponseTime = float64(c.maxResponseTime.Nanoseconds()) / 1e6 // 转换为毫秒
		stats.MinResponseTime = float64(c.minResponseTime.Nanoseconds()) / 1e6 // 转换为毫秒
	} else {
		stats.AverageResponseTime = 0
		stats.MaxResponseTime = 0
		stats.MinResponseTime = 0
	}

	return stats, nil
}

// 辅助方法：构建各种缓存key
func (c *DragonflyDBRBACCache) buildUserPermissionsKey(userID string) string {
	return fmt.Sprintf("%s:user_permissions:%s", c.config.KeyPrefix, userID)
}

func (c *DragonflyDBRBACCache) buildRolePermissionsKey(roleID string) string {
	return fmt.Sprintf("%s:role_permissions:%s", c.config.KeyPrefix, roleID)
}

func (c *DragonflyDBRBACCache) buildUserRolesKey(userID string) string {
	return fmt.Sprintf("%s:user_roles:%s", c.config.KeyPrefix, userID)
}

func (c *DragonflyDBRBACCache) buildPermissionCheckKey(userID, permissionCode string) string {
	return fmt.Sprintf("%s:permission_check:%s:%s", c.config.KeyPrefix, userID, permissionCode)
}

// 实现缓存装饰器的权限查询方法

// FindUserPermissions 查找用户权限（带缓存）
func (r *DragonflyDBRBACCache) FindUserPermissions(ctx context.Context, userID *domain.UserID) ([]*domain.Permission, error) {
	// 这个方法应该在CachedRBACRepository中实现，这里只是占位符
	return nil, fmt.Errorf("method should be implemented in CachedRBACRepository")
}

// HasPermission 检查用户权限（带缓存）
func (r *DragonflyDBRBACCache) HasPermissionInRepository(ctx context.Context, userID *domain.UserID, permissionCode string) (bool, error) {
	// 这个方法应该在CachedRBACRepository中实现，这里只是占位符
	return false, fmt.Errorf("method should be implemented in CachedRBACRepository")
}

// 实现其他仓储接口方法（委托给原始仓储）
// 这里只展示几个关键方法，其他方法类似实现

// BatchHasPermissions 批量检查用户权限
func (c *DragonflyDBRBACCache) BatchHasPermissions(ctx context.Context, userID string, permissionCodes []string) (map[string]bool, error) {
	if len(permissionCodes) == 0 {
		return make(map[string]bool), nil
	}

	// 构建所有权限检查的key
	keys := make([]string, len(permissionCodes))
	for i, code := range permissionCodes {
		keys[i] = c.buildPermissionCheckKey(userID, code)
	}

	// 批量获取缓存值
	values, err := c.client.MGet(ctx, keys...)
	if err != nil {
		return nil, fmt.Errorf("批量获取权限检查缓存失败: %w", err)
	}

	result := make(map[string]bool)
	for i, value := range values {
		if value != nil {
			// 解析缓存值
			if valueStr, ok := value.(string); ok {
				result[permissionCodes[i]] = valueStr == "true"
			}
		}
	}

	return result, nil
}

// BatchSetPermissionChecks 批量设置权限检查结果
func (c *DragonflyDBRBACCache) BatchSetPermissionChecks(ctx context.Context, userID string, permissions map[string]bool, ttl time.Duration) error {
	if len(permissions) == 0 {
		return nil
	}

	// 使用Pipeline进行批量设置
	pipe := c.client.Pipeline()
	defer pipe.Close()

	for permissionCode, hasPermission := range permissions {
		key := c.buildPermissionCheckKey(userID, permissionCode)
		value := "false"
		if hasPermission {
			value = "true"
		}

		if ttl > 0 {
			pipe.Set(ctx, key, value, ttl)
		} else {
			pipe.Set(ctx, key, value, c.config.DefaultTTL)
		}
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("批量设置权限检查缓存失败: %w", err)
	}

	return nil
}

// BatchGetUserPermissions 批量获取用户权限
func (c *DragonflyDBRBACCache) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error) {
	if len(userIDs) == 0 {
		return make(map[string][]string), nil
	}

	// 构建所有用户权限的key
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = c.buildUserPermissionsKey(userID)
	}

	// 批量获取缓存值
	values, err := c.client.MGet(ctx, keys...)
	if err != nil {
		return nil, fmt.Errorf("批量获取用户权限缓存失败: %w", err)
	}

	result := make(map[string][]string)
	for i, value := range values {
		if value != nil {
			// 解析JSON数据
			if valueStr, ok := value.(string); ok {
				var permissions []string
				if err := json.Unmarshal([]byte(valueStr), &permissions); err == nil {
					result[userIDs[i]] = permissions
				}
			}
		}
	}

	return result, nil
}

// BatchSetUserPermissions 批量设置用户权限
func (c *DragonflyDBRBACCache) BatchSetUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error {
	if len(userPermissions) == 0 {
		return nil
	}

	// 使用Pipeline进行批量设置
	pipe := c.client.Pipeline()
	defer pipe.Close()

	for userID, permissions := range userPermissions {
		key := c.buildUserPermissionsKey(userID)

		// 序列化权限列表
		data, err := json.Marshal(permissions)
		if err != nil {
			return fmt.Errorf("序列化用户权限失败: %w", err)
		}

		if ttl > 0 {
			pipe.Set(ctx, key, string(data), ttl)
		} else {
			pipe.Set(ctx, key, string(data), c.config.DefaultTTL)
		}
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("批量设置用户权限缓存失败: %w", err)
	}

	return nil
}

// WarmupUserPermissions 预热用户权限缓存
func (c *DragonflyDBRBACCache) WarmupUserPermissions(ctx context.Context, userIDs []string) error {
	// 这个方法需要与repository配合，在CachedRBACRepository中实现
	return fmt.Errorf("WarmupUserPermissions should be implemented in CachedRBACRepository, not DragonflyDBRBACCache")
}

// WarmupRolePermissions 预热角色权限缓存
func (c *DragonflyDBRBACCache) WarmupRolePermissions(ctx context.Context, roleIDs []string) error {
	// 这个方法需要与repository配合，在CachedRBACRepository中实现
	return fmt.Errorf("WarmupRolePermissions should be implemented in CachedRBACRepository, not DragonflyDBRBACCache")
}

// WarmupCommonPermissions 预热常用权限缓存
func (c *DragonflyDBRBACCache) WarmupCommonPermissions(ctx context.Context) error {
	// 这个方法需要与repository配合，在CachedRBACRepository中实现
	return fmt.Errorf("WarmupCommonPermissions should be implemented in CachedRBACRepository, not DragonflyDBRBACCache")
}

// HealthCheck 健康检查
func (c *DragonflyDBRBACCache) HealthCheck(ctx context.Context) error {
	return c.client.Ping(ctx)
}

func NewDragonflyDBRBACCache(client DragonflyClient, config *RBACCacheConfig) *DragonflyDBRBACCache {
	if config == nil {
		config = DefaultRBACCacheConfig()
	}
	return &DragonflyDBRBACCache{
		client: client,
		config: config,
	}
}

// CacheConsistencyReport 缓存一致性报告
type CacheConsistencyReport struct {
	TotalChecked        int                    `json:"total_checked"`
	InconsistentUsers   []string              `json:"inconsistent_users"`
	InconsistentRoles   []string              `json:"inconsistent_roles"`
	MissingCacheEntries []string              `json:"missing_cache_entries"`
	ExtraCacheEntries   []string              `json:"extra_cache_entries"`
	CheckedAt           time.Time             `json:"checked_at"`
	Details             map[string]interface{} `json:"details"`
}

// InvalidateRolePermissionCache 失效特定角色的特定权限缓存
func (c *DragonflyDBRBACCache) InvalidateRolePermissionCache(ctx context.Context, roleID string, permissionCode string) error {
	// 失效角色权限缓存
	roleKey := c.buildRolePermissionsKey(roleID)
	if err := c.client.Del(ctx, roleKey); err != nil {
		return fmt.Errorf("failed to invalidate role permissions cache: %w", err)
	}

	// 获取所有拥有该角色的用户
	userRolePattern := fmt.Sprintf("%s:user_roles:*", c.config.KeyPrefix)
	userRoleKeys, err := c.client.Keys(ctx, userRolePattern)
	if err != nil {
		return fmt.Errorf("failed to get user role keys: %w", err)
	}

	keysToDelete := []string{}

	// 检查每个用户是否拥有该角色
	for _, userRoleKey := range userRoleKeys {
		roles, err := c.client.SMembers(ctx, userRoleKey)
		if err != nil {
			continue
		}

		// 检查是否包含该角色
		for _, role := range roles {
			if role == roleID {
				// 提取用户ID
				parts := strings.Split(userRoleKey, ":")
				if len(parts) >= 3 {
					userID := parts[len(parts)-1]
					
					// 失效用户权限缓存
					keysToDelete = append(keysToDelete, c.buildUserPermissionsKey(userID))
					
					// 失效特定的权限检查缓存
					permissionCheckKey := c.buildPermissionCheckKey(userID, permissionCode)
					keysToDelete = append(keysToDelete, permissionCheckKey)
				}
				break
			}
		}
	}

	// 批量删除相关缓存
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// InvalidateUserRoleCache 失效特定用户的特定角色缓存
func (c *DragonflyDBRBACCache) InvalidateUserRoleCache(ctx context.Context, userID string, roleID string) error {
	keysToDelete := []string{
		c.buildUserRolesKey(userID),
		c.buildUserPermissionsKey(userID),
	}

	// 获取该角色的所有权限
	rolePermissions, err := c.GetRolePermissions(ctx, roleID)
	if err == nil {
		// 失效该用户对这些权限的检查缓存
		for _, permission := range rolePermissions {
			permissionCheckKey := c.buildPermissionCheckKey(userID, permission)
			keysToDelete = append(keysToDelete, permissionCheckKey)
		}
	}

	// 批量删除相关缓存
	return c.client.Del(ctx, keysToDelete...)
}

// ValidateCacheConsistency 验证缓存一致性
func (c *DragonflyDBRBACCache) ValidateCacheConsistency(ctx context.Context, repository domain.RBACRepository) (*CacheConsistencyReport, error) {
	c.consistencyChecks++
	
	report := &CacheConsistencyReport{
		CheckedAt:           time.Now(),
		InconsistentUsers:   []string{},
		InconsistentRoles:   []string{},
		MissingCacheEntries: []string{},
		ExtraCacheEntries:   []string{},
		Details:             make(map[string]interface{}),
	}

	// 检查用户权限缓存一致性
	userPermissionsPattern := fmt.Sprintf("%s:user_permissions:*", c.config.KeyPrefix)
	userPermissionsKeys, err := c.client.Keys(ctx, userPermissionsPattern)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions keys: %w", err)
	}

	for _, key := range userPermissionsKeys {
		parts := strings.Split(key, ":")
		if len(parts) < 3 {
			continue
		}

		userIDStr := parts[len(parts)-1]
		userID, userIDErr := domain.NewUserIDFromString(userIDStr)
		if userIDErr != nil {
			continue
		}

		// 从数据库获取权限
		dbPermissions, dbErr := repository.FindUserPermissionCodes(ctx, userID)
		if dbErr != nil {
			continue
		}

		// 从缓存获取权限
		cachedPermissions, cacheErr := c.GetUserPermissions(ctx, userIDStr)
		if cacheErr != nil {
			report.MissingCacheEntries = append(report.MissingCacheEntries, key)
			continue
		}

		// 比较权限
		if !c.comparePermissions(dbPermissions, cachedPermissions) {
			report.InconsistentUsers = append(report.InconsistentUsers, userIDStr)
		}

		report.TotalChecked++
	}

	// 检查角色权限缓存一致性
	rolePermissionsPattern := fmt.Sprintf("%s:role_permissions:*", c.config.KeyPrefix)
	rolePermissionsKeys, err := c.client.Keys(ctx, rolePermissionsPattern)
	if err == nil {
		for _, key := range rolePermissionsKeys {
			parts := strings.Split(key, ":")
			if len(parts) < 3 {
				continue
			}

			roleIDStr := parts[len(parts)-1]
			roleID, err := domain.NewRoleIDFromString(roleIDStr)
			if err != nil {
				continue
			}

			// 从数据库获取角色权限
		dbPermissions, err := repository.FindRolePermissions(ctx, roleID)
		if err != nil {
			continue
		}

		// 转换为权限代码列表
		var dbPermissionCodes []string
		for _, perm := range dbPermissions {
			dbPermissionCodes = append(dbPermissionCodes, perm.Code().String())
		}

			// 从缓存获取角色权限
			cachedPermissions, err := c.GetRolePermissions(ctx, roleIDStr)
			if err != nil {
				report.MissingCacheEntries = append(report.MissingCacheEntries, key)
				continue
			}

			// 比较权限
			if !c.comparePermissions(dbPermissionCodes, cachedPermissions) {
				report.InconsistentRoles = append(report.InconsistentRoles, roleIDStr)
				c.consistencyErrors++
			}
		}

		report.TotalChecked++
	}

	// 如果发现不一致，增加错误计数
	if len(report.InconsistentUsers) > 0 || len(report.InconsistentRoles) > 0 {
		c.consistencyErrors += int64(len(report.InconsistentUsers) + len(report.InconsistentRoles))
	}

	return report, nil
}

// OptimizeCacheKeys 优化缓存键，清理无效或过期的键
func (c *DragonflyDBRBACCache) OptimizeCacheKeys(ctx context.Context) error {
	// 获取所有缓存键
	pattern := fmt.Sprintf("%s:*", c.config.KeyPrefix)
	keys, err := c.client.Keys(ctx, pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys: %w", err)
	}

	keysToDelete := []string{}

	// 检查每个键的有效性
	for _, key := range keys {
		// 检查键是否存在
		existsCount, err := c.client.Exists(ctx, key)
		if err != nil || existsCount == 0 {
			keysToDelete = append(keysToDelete, key)
			continue
		}

		// 检查键的TTL - 注释掉TTL相关功能，因为DragonflyClient接口中没有TTL方法
		// ttl, err := c.client.TTL(ctx, key)
		// if err != nil {
		// 	continue
		// }

		// 如果TTL为-1（永不过期）但应该有TTL，则重新设置TTL
		// if ttl == -1 {
		// 	var defaultTTL time.Duration
		// 	if strings.Contains(key, "user_permissions") {
		// 		defaultTTL = c.config.UserPermissionsTTL
		// 	} else if strings.Contains(key, "role_permissions") {
		// 		defaultTTL = c.config.RolePermissionsTTL
		// 	} else if strings.Contains(key, "user_roles") {
		// 		defaultTTL = c.config.UserRolesTTL
		// 	} else if strings.Contains(key, "permission_check") {
		// 		defaultTTL = c.config.PermissionCheckTTL
		// 	} else {
		// 		defaultTTL = c.config.DefaultTTL
		// 	}

		// 	// 重新设置TTL
		// 	c.client.Expire(ctx, key, defaultTTL)
		// }
	}

	// 删除无效键
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// CleanupExpiredKeys 清理过期的键
func (c *DragonflyDBRBACCache) CleanupExpiredKeys(ctx context.Context) error {
	// 获取所有缓存键
	pattern := fmt.Sprintf("%s:*", c.config.KeyPrefix)
	keys, err := c.client.Keys(ctx, pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys: %w", err)
	}

	keysToDelete := []string{}

	// 检查每个键是否过期 - 注释掉TTL相关功能，因为DragonflyClient接口中没有TTL方法
	for _, key := range keys {
		// 检查键是否存在
		existsCount, err := c.client.Exists(ctx, key)
		if err != nil {
			continue
		}

		// 如果键不存在，添加到删除列表
		if existsCount == 0 {
			keysToDelete = append(keysToDelete, key)
		}

		// ttl, err := c.client.TTL(ctx, key)
		// if err != nil {
		// 	continue
		// }

		// TTL为-2表示键不存在或已过期
		// if ttl == -2 {
		// 	keysToDelete = append(keysToDelete, key)
		// }
	}

	// 删除过期键
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// AddTokenToBlacklist 将JWT token添加到黑名单
func (c *DragonflyDBRBACCache) AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error {
	// 构建黑名单键
	key := c.buildTokenBlacklistKey(tokenString)
	
	// 将token存储到黑名单中，值可以是任意字符串，重要的是键的存在
	return c.client.Set(ctx, key, "blacklisted", expiration)
}

// IsTokenBlacklisted 检查JWT token是否在黑名单中
func (c *DragonflyDBRBACCache) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 构建黑名单键
	key := c.buildTokenBlacklistKey(tokenString)
	
	// 检查键是否存在
	_, err := c.client.Get(ctx, key)
	if err != nil {
		// 如果键不存在，说明token不在黑名单中
		return false, nil
	}
	
	// 如果键存在，说明token在黑名单中
	return true, nil
}

// buildTokenBlacklistKey 构建token黑名单键
func (c *DragonflyDBRBACCache) buildTokenBlacklistKey(tokenString string) string {
	// 使用token的SHA256哈希作为键，避免存储完整的token
	hash := sha256.Sum256([]byte(tokenString))
	return fmt.Sprintf("%s:token_blacklist:%x", c.config.KeyPrefix, hash)
}
