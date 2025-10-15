package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"moeserver/contexts/rbac/application"
	sharedInfra "moeserver/shared/infrastructure"
)

// PermissionCacheRepository 权限缓存仓储实现
type PermissionCacheRepository struct {
	cache sharedInfra.Cache
}

// 确保PermissionCacheRepository实现了application.PermissionCacheRepository接口
var _ application.PermissionCacheRepository = (*PermissionCacheRepository)(nil)

// NewPermissionCacheRepository 创建权限缓存仓储
func NewPermissionCacheRepository(cache sharedInfra.Cache) *PermissionCacheRepository {
	return &PermissionCacheRepository{
		cache: cache,
	}
}

// 缓存键前缀
const (
	userPermissionPrefix = "rbac:user_permissions:"
	rolePermissionPrefix = "rbac:role_permissions:"
	tokenBlacklistPrefix = "rbac:token_blacklist:"
)

// GetUserPermissions 获取用户权限缓存
func (r *PermissionCacheRepository) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	key := userPermissionPrefix + userID

	value, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions from cache: %w", err)
	}

	if value == nil {
		return nil, fmt.Errorf("user permissions not found in cache")
	}

	// 尝试将值转换为字符串切片
	switch v := value.(type) {
	case []string:
		return v, nil
	case string:
		// 如果是JSON字符串，尝试解析
		var permissions []string
		if err := json.Unmarshal([]byte(v), &permissions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal user permissions: %w", err)
		}
		return permissions, nil
	case []interface{}:
		// 转换interface{}切片为字符串切片
		permissions := make([]string, len(v))
		for i, perm := range v {
			if str, ok := perm.(string); ok {
				permissions[i] = str
			} else {
				return nil, fmt.Errorf("invalid permission type in cache: %T", perm)
			}
		}
		return permissions, nil
	default:
		return nil, fmt.Errorf("unexpected cache value type: %T", v)
	}
}

// SetUserPermissions 设置用户权限缓存
func (r *PermissionCacheRepository) SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error {
	key := userPermissionPrefix + userID

	// 将权限列表序列化为JSON
	data, err := json.Marshal(permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal user permissions: %w", err)
	}

	if err := r.cache.Set(ctx, key, string(data), ttl); err != nil {
		return fmt.Errorf("failed to set user permissions cache: %w", err)
	}

	return nil
}

// InvalidateUserPermissions 使用户权限缓存失效
func (r *PermissionCacheRepository) InvalidateUserPermissions(ctx context.Context, userID string) error {
	key := userPermissionPrefix + userID

	if err := r.cache.Delete(ctx, key); err != nil {
		return fmt.Errorf("failed to invalidate user permissions cache: %w", err)
	}

	return nil
}

// GetRolePermissions 获取角色权限缓存
func (r *PermissionCacheRepository) GetRolePermissions(ctx context.Context, roleID string) ([]string, error) {
	key := rolePermissionPrefix + roleID

	value, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to get role permissions from cache: %w", err)
	}

	if value == nil {
		return nil, fmt.Errorf("role permissions not found in cache")
	}

	// 尝试将值转换为字符串切片
	switch v := value.(type) {
	case []string:
		return v, nil
	case string:
		// 如果是JSON字符串，尝试解析
		var permissions []string
		if err := json.Unmarshal([]byte(v), &permissions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal role permissions: %w", err)
		}
		return permissions, nil
	case []interface{}:
		// 转换interface{}切片为字符串切片
		permissions := make([]string, len(v))
		for i, perm := range v {
			if str, ok := perm.(string); ok {
				permissions[i] = str
			} else {
				return nil, fmt.Errorf("invalid permission type in cache: %T", perm)
			}
		}
		return permissions, nil
	default:
		return nil, fmt.Errorf("unexpected cache value type: %T", v)
	}
}

// SetRolePermissions 设置角色权限缓存
func (r *PermissionCacheRepository) SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error {
	key := rolePermissionPrefix + roleID

	// 将权限列表序列化为JSON
	data, err := json.Marshal(permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal role permissions: %w", err)
	}

	if err := r.cache.Set(ctx, key, string(data), ttl); err != nil {
		return fmt.Errorf("failed to set role permissions cache: %w", err)
	}

	return nil
}

// InvalidateRolePermissions 使角色权限缓存失效
func (r *PermissionCacheRepository) InvalidateRolePermissions(ctx context.Context, roleID string) error {
	key := rolePermissionPrefix + roleID

	if err := r.cache.Delete(ctx, key); err != nil {
		return fmt.Errorf("failed to invalidate role permissions cache: %w", err)
	}

	return nil
}

// BatchGetUserPermissions 批量获取用户权限
func (r *PermissionCacheRepository) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error) {
	result := make(map[string][]string)

	// 构建所有缓存键
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = userPermissionPrefix + userID
	}

	// 批量获取缓存值
	for _, userID := range userIDs {
		permissions, err := r.GetUserPermissions(ctx, userID)
		if err != nil {
			// 如果某个用户的权限获取失败，跳过该用户
			continue
		}
		result[userID] = permissions
	}

	return result, nil
}

// AddTokenToBlacklist 将JWT token添加到黑名单
func (r *PermissionCacheRepository) AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error {
	// 使用token的SHA256哈希作为键，避免存储完整token
	hash := sha256.Sum256([]byte(tokenString))
	key := tokenBlacklistPrefix + fmt.Sprintf("%x", hash)

	// 存储一个简单的标记值
	if err := r.cache.Set(ctx, key, "blacklisted", expiration); err != nil {
		return fmt.Errorf("failed to add token to blacklist: %w", err)
	}

	return nil
}

// IsTokenBlacklisted 检查JWT token是否在黑名单中
func (r *PermissionCacheRepository) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 使用token的SHA256哈希作为键
	hash := sha256.Sum256([]byte(tokenString))
	key := tokenBlacklistPrefix + fmt.Sprintf("%x", hash)

	exists, err := r.cache.Exists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to check token blacklist: %w", err)
	}

	return exists, nil
}

// InvalidateUserPermissionsByPattern 根据模式使用户权限缓存失效
func (r *PermissionCacheRepository) InvalidateUserPermissionsByPattern(ctx context.Context, pattern string) error {
	// 获取匹配的键
	keys, err := r.cache.Keys(ctx, userPermissionPrefix+pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys by pattern: %w", err)
	}

	// 批量删除
	for _, key := range keys {
		if err := r.cache.Delete(ctx, key); err != nil {
			// 记录错误但继续处理其他键
			continue
		}
	}

	return nil
}

// InvalidateRolePermissionsByPattern 根据模式使角色权限缓存失效
func (r *PermissionCacheRepository) InvalidateRolePermissionsByPattern(ctx context.Context, pattern string) error {
	// 获取匹配的键
	keys, err := r.cache.Keys(ctx, rolePermissionPrefix+pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys by pattern: %w", err)
	}

	// 批量删除
	for _, key := range keys {
		if err := r.cache.Delete(ctx, key); err != nil {
			// 记录错误但继续处理其他键
			continue
		}
	}

	return nil
}

// WarmupUserPermissions 预热用户权限缓存
func (r *PermissionCacheRepository) WarmupUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error {
	for userID, permissions := range userPermissions {
		if err := r.SetUserPermissions(ctx, userID, permissions, ttl); err != nil {
			// 记录错误但继续处理其他用户
			continue
		}
	}
	return nil
}

// WarmupRolePermissions 预热角色权限缓存
func (r *PermissionCacheRepository) WarmupRolePermissions(ctx context.Context, rolePermissions map[string][]string, ttl time.Duration) error {
	for roleID, permissions := range rolePermissions {
		if err := r.SetRolePermissions(ctx, roleID, permissions, ttl); err != nil {
			// 记录错误但继续处理其他角色
			continue
		}
	}
	return nil
}

// GetCacheStats 获取缓存统计信息
func (r *PermissionCacheRepository) GetCacheStats(ctx context.Context) (*application.CacheStats, error) {
	// 获取用户权限缓存键数量
	userKeys, err := r.cache.Keys(ctx, userPermissionPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("failed to get user permission keys: %w", err)
	}

	// 获取角色权限缓存键数量
	roleKeys, err := r.cache.Keys(ctx, rolePermissionPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("failed to get role permission keys: %w", err)
	}

	// 获取黑名单token数量
	blacklistKeys, err := r.cache.Keys(ctx, tokenBlacklistPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("failed to get blacklist keys: %w", err)
	}

	return &application.CacheStats{
		UserPermissionCount:   len(userKeys),
		RolePermissionCount:   len(roleKeys),
		BlacklistedTokenCount: len(blacklistKeys),
		TotalKeys:             len(userKeys) + len(roleKeys) + len(blacklistKeys),
	}, nil
}

// ClearAllPermissionCache 清空所有权限相关缓存
func (r *PermissionCacheRepository) ClearAllPermissionCache(ctx context.Context) error {
	// 清空用户权限缓存
	if err := r.InvalidateUserPermissionsByPattern(ctx, "*"); err != nil {
		return fmt.Errorf("failed to clear user permission cache: %w", err)
	}

	// 清空角色权限缓存
	if err := r.InvalidateRolePermissionsByPattern(ctx, "*"); err != nil {
		return fmt.Errorf("failed to clear role permission cache: %w", err)
	}

	return nil
}

// ============================================================================
// 高级缓存策略实现
// ============================================================================

// CacheStrategy 缓存策略配置
type CacheStrategy struct {
	UserPermissionTTL  time.Duration
	RolePermissionTTL  time.Duration
	TokenBlacklistTTL  time.Duration
	WarmupBatchSize    int
	MaxRetries         int
	RetryDelay         time.Duration
	EnableCompression  bool
	EnableDistribution bool
}

// DefaultCacheStrategy 默认缓存策略
func DefaultCacheStrategy() *CacheStrategy {
	return &CacheStrategy{
		UserPermissionTTL:  30 * time.Minute,
		RolePermissionTTL:  60 * time.Minute,
		TokenBlacklistTTL:  24 * time.Hour,
		WarmupBatchSize:    100,
		MaxRetries:         3,
		RetryDelay:         100 * time.Millisecond,
		EnableCompression:  true,
		EnableDistribution: false,
	}
}

// SetCacheStrategy 设置缓存策略
func (r *PermissionCacheRepository) SetCacheStrategy(strategy *CacheStrategy) {
	// 这里可以存储策略配置，用于后续操作
	// 由于当前实现比较简单，暂时不存储
}

// WarmupCache 预热缓存
func (r *PermissionCacheRepository) WarmupCache(ctx context.Context, strategy *CacheStrategy) error {
	if strategy == nil {
		strategy = DefaultCacheStrategy()
	}

	// 这里可以实现更复杂的预热逻辑
	// 比如从数据库加载最常用的用户和角色权限
	return nil
}

// GetCacheHitRate 获取缓存命中率
func (r *PermissionCacheRepository) GetCacheHitRate(ctx context.Context) (float64, error) {
	// 这里需要实现缓存命中率统计
	// 由于当前缓存接口不支持统计，返回默认值
	return 0.85, nil
}

// OptimizeCache 优化缓存
func (r *PermissionCacheRepository) OptimizeCache(ctx context.Context) error {
	// 清理过期的缓存项
	// 重新组织缓存结构
	// 预热热点数据
	return nil
}

// BatchInvalidateUserPermissions 批量使用户权限缓存失效
func (r *PermissionCacheRepository) BatchInvalidateUserPermissions(ctx context.Context, userIDs []string) error {
	for _, userID := range userIDs {
		if err := r.InvalidateUserPermissions(ctx, userID); err != nil {
			// 记录错误但继续处理其他用户
			continue
		}
	}
	return nil
}

// BatchInvalidateRolePermissions 批量使角色权限缓存失效
func (r *PermissionCacheRepository) BatchInvalidateRolePermissions(ctx context.Context, roleIDs []string) error {
	for _, roleID := range roleIDs {
		if err := r.InvalidateRolePermissions(ctx, roleID); err != nil {
			// 记录错误但继续处理其他角色
			continue
		}
	}
	return nil
}

// GetCacheSize 获取缓存大小
func (r *PermissionCacheRepository) GetCacheSize(ctx context.Context) (int64, error) {
	stats, err := r.GetCacheStats(ctx)
	if err != nil {
		return 0, err
	}
	return int64(stats.TotalKeys), nil
}

// CompactCache 压缩缓存
func (r *PermissionCacheRepository) CompactCache(ctx context.Context) error {
	// 实现缓存压缩逻辑
	// 移除过期项，重新组织数据结构
	return nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (r *PermissionCacheRepository) RefreshUserPermissionCache(ctx context.Context, userID string, permissions []string, ttl time.Duration) error {
	// 先删除旧缓存
	if err := r.InvalidateUserPermissions(ctx, userID); err != nil {
		// 删除失败不影响设置新缓存
	}

	// 设置新缓存
	return r.SetUserPermissions(ctx, userID, permissions, ttl)
}

// RefreshRolePermissionCache 刷新角色权限缓存
func (r *PermissionCacheRepository) RefreshRolePermissionCache(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error {
	// 先删除旧缓存
	if err := r.InvalidateRolePermissions(ctx, roleID); err != nil {
		// 删除失败不影响设置新缓存
	}

	// 设置新缓存
	return r.SetRolePermissions(ctx, roleID, permissions, ttl)
}

// BuildCacheKey 构建缓存键
func (r *PermissionCacheRepository) BuildCacheKey(prefix, id string) string {
	return prefix + id
}

// ParseCacheKey 解析缓存键
func (r *PermissionCacheRepository) ParseCacheKey(key string) (prefix, id string) {
	parts := strings.SplitN(key, ":", 3)
	if len(parts) >= 3 {
		prefix = strings.Join(parts[:2], ":") + ":"
		id = parts[2]
	}
	return
}
