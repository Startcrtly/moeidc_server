package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"moeserver/shared/infrastructure/cache"
	"moeserver/shared/infrastructure/logging"
)

// DragonflyClient DragonflyDB客户端接口
type DragonflyClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Keys(ctx context.Context, pattern string) ([]string, error)
	MGet(ctx context.Context, keys ...string) ([]interface{}, error)
	SMembers(ctx context.Context, key string) ([]string, error)
	Exists(ctx context.Context, key string) (int64, error)
	Pipeline() DragonflyPipeline
	Ping(ctx context.Context) error
}

// DragonflyPipeline DragonflyDB管道接口
type DragonflyPipeline interface {
	Set(ctx context.Context, key, value string, ttl time.Duration)
	Exec(ctx context.Context) ([]interface{}, error)
	Close() error
}

// DragonflyDBRBACCache 基于DragonflyDB的RBAC缓存实现
type DragonflyDBRBACCache struct {
	client DragonflyClient
	config *RBACCacheConfig
	logger logging.Logger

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
func NewDragonflyRBACCache(client DragonflyClient, config *RBACCacheConfig, logger logging.Logger) cache.RBACCache {
	if config == nil {
		config = DefaultRBACCacheConfig()
	}
	return &DragonflyDBRBACCache{
		client: client,
		config: config,
		logger: logger,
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

func (c *DragonflyDBRBACCache) buildTokenBlacklistKey(tokenString string) string {
	// 使用token的SHA256哈希作为键，避免存储完整的token
	hash := sha256.Sum256([]byte(tokenString))
	return fmt.Sprintf("%s:token_blacklist:%x", c.config.KeyPrefix, hash)
}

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
	// 这个方法需要与repository配合，在具体的服务层实现
	return fmt.Errorf("WarmupUserPermissions should be implemented in service layer with repository")
}

// WarmupRolePermissions 预热角色权限缓存
func (c *DragonflyDBRBACCache) WarmupRolePermissions(ctx context.Context, roleIDs []string) error {
	// 这个方法需要与repository配合，在具体的服务层实现
	return fmt.Errorf("WarmupRolePermissions should be implemented in service layer with repository")
}

// WarmupCommonPermissions 预热常用权限缓存
func (c *DragonflyDBRBACCache) WarmupCommonPermissions(ctx context.Context) error {
	// 这个方法需要与repository配合，在具体的服务层实现
	return fmt.Errorf("WarmupCommonPermissions should be implemented in service layer with repository")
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

// ValidateCacheConsistency 验证缓存一致性
func (c *DragonflyDBRBACCache) ValidateCacheConsistency(ctx context.Context, repository cache.RBACRepository) (*cache.CacheConsistencyReport, error) {
	c.consistencyChecks++

	report := &cache.CacheConsistencyReport{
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

		// 从数据库获取权限
		dbPermissions, dbErr := repository.FindUserPermissionCodes(ctx, userIDStr)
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

	// 如果发现不一致，增加错误计数
	if len(report.InconsistentUsers) > 0 || len(report.InconsistentRoles) > 0 {
		c.consistencyErrors += int64(len(report.InconsistentUsers) + len(report.InconsistentRoles))
	}

	return report, nil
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

	// 检查每个键是否过期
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
	}

	// 删除过期键
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

	return nil
}

// InvalidateRoleCache 失效角色相关的所有缓存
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

// InvalidatePermissionCache 失效权限相关的所有缓存
func (c *DragonflyDBRBACCache) InvalidatePermissionCache(ctx context.Context, permissionCode string) error {
	// 获取所有权限检查缓存key
	permissionCheckPattern := fmt.Sprintf("%s:permission_check:*:%s", c.config.KeyPrefix, permissionCode)
	permissionCheckKeys, err := c.client.Keys(ctx, permissionCheckPattern)
	if err != nil {
		return fmt.Errorf("failed to get permission check keys: %w", err)
	}

	keysToDelete := permissionCheckKeys

	// 批量删除所有相关缓存
	if len(keysToDelete) > 0 {
		return c.client.Del(ctx, keysToDelete...)
	}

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

// SyncCacheWithDatabase 同步缓存与数据库
func (c *DragonflyDBRBACCache) SyncCacheWithDatabase(ctx context.Context, repository cache.RBACRepository) error {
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

		// 从数据库获取最新权限
		dbPermissions, err := repository.FindUserPermissionCodes(ctx, userIDStr)
		if err != nil {
			continue
		}

		// 从缓存获取权限
		cachedPermissions, err := c.GetUserPermissions(ctx, userIDStr)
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

// GetCacheStats 获取缓存统计信息
func (c *DragonflyDBRBACCache) GetCacheStats(ctx context.Context) (*cache.CacheStats, error) {
	stats := &cache.CacheStats{}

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
		stats.MaxResponseTime = float64(c.maxResponseTime.Nanoseconds()) / 1e6                                 // 转换为毫秒
		stats.MinResponseTime = float64(c.minResponseTime.Nanoseconds()) / 1e6                                 // 转换为毫秒
	} else {
		stats.AverageResponseTime = 0
		stats.MaxResponseTime = 0
		stats.MinResponseTime = 0
	}

	return stats, nil
}

// HealthCheck 健康检查
func (c *DragonflyDBRBACCache) HealthCheck(ctx context.Context) error {
	return c.client.Ping(ctx)
}

// GetCacheSize 获取缓存大小
func (c *DragonflyDBRBACCache) GetCacheSize(ctx context.Context) (int64, error) {
	pattern := fmt.Sprintf("%s:*", c.config.KeyPrefix)
	keys, err := c.client.Keys(ctx, pattern)
	if err != nil {
		return 0, fmt.Errorf("failed to get cache keys: %w", err)
	}
	return int64(len(keys)), nil
}

// GetCacheKeys 获取缓存键列表
func (c *DragonflyDBRBACCache) GetCacheKeys(ctx context.Context, pattern string) ([]string, error) {
	fullPattern := fmt.Sprintf("%s:%s", c.config.KeyPrefix, pattern)
	return c.client.Keys(ctx, fullPattern)
}

// SetCacheTTL 设置缓存TTL（需要DragonflyClient支持Expire方法）
func (c *DragonflyDBRBACCache) SetCacheTTL(ctx context.Context, key string, ttl time.Duration) error {
	// 注意：这需要DragonflyClient接口支持Expire方法
	// 目前的接口中没有这个方法，所以返回未实现错误
	return fmt.Errorf("SetCacheTTL not implemented: DragonflyClient interface needs Expire method")
}

// StartMonitoring 开始监控
func (c *DragonflyDBRBACCache) StartMonitoring(ctx context.Context) error {
	c.logger.Info("开始RBAC缓存监控")
	// 这里可以启动后台goroutine进行监控
	return nil
}

// StopMonitoring 停止监控
func (c *DragonflyDBRBACCache) StopMonitoring(ctx context.Context) error {
	c.logger.Info("停止RBAC缓存监控")
	// 这里可以停止监控goroutine
	return nil
}

// GetMonitoringReport 获取监控报告
func (c *DragonflyDBRBACCache) GetMonitoringReport(ctx context.Context) (*cache.MonitoringReport, error) {
	// 计算成功率
	totalOps := c.cacheHits + c.cacheMisses
	var successRate float64
	if totalOps > 0 {
		successRate = float64(c.cacheHits) / float64(totalOps) * 100
	}

	// 计算缓存命中率
	var hitRate float64
	if totalOps > 0 {
		hitRate = float64(c.cacheHits) / float64(totalOps) * 100
	}

	// 计算平均响应时间
	var avgResponseTime float64
	if c.requestCount > 0 {
		avgResponseTime = float64(c.totalResponseTime.Nanoseconds()) / float64(c.requestCount) / 1e6
	}

	report := &cache.MonitoringReport{
		ReportTime:          time.Now(),
		MonitorPeriod:       "实时",
		TotalOperations:     totalOps,
		SuccessfulOps:       c.cacheHits,
		FailedOps:           c.cacheMisses,
		SuccessRate:         successRate,
		AvgResponseTime:     avgResponseTime,
		MinResponseTime:     float64(c.minResponseTime.Nanoseconds()) / 1e6,
		MaxResponseTime:     float64(c.maxResponseTime.Nanoseconds()) / 1e6,
		CacheHitRate:        hitRate,
		CacheMissRate:       100 - hitRate,
		MemoryUsage:         c.requestCount * 1024,   // 简化计算
		ConnectionCount:     1,                       // 简化处理
		TimeoutErrors:       0,                       // 需要实际统计
		ConnectionErrors:    0,                       // 需要实际统计
		SerializationErrors: 0,                       // 需要实际统计
		TopAccessedKeys:     []cache.KeyAccessInfo{}, // 需要实际统计
		TopMissedKeys:       []cache.KeyAccessInfo{}, // 需要实际统计
		Alerts:              []cache.CacheAlert{},    // 需要实际告警逻辑
	}

	// 添加性能告警
	if hitRate < 80 {
		alert := cache.CacheAlert{
			Level:       "WARN",
			Type:        "PERFORMANCE",
			Message:     "缓存命中率低于80%",
			Timestamp:   time.Now(),
			Threshold:   80.0,
			ActualValue: hitRate,
			Resolved:    false,
		}
		report.Alerts = append(report.Alerts, alert)
	}

	return report, nil
}
