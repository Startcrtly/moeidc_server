package infrastructure

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
)

// CachedUserRepository 带缓存的用户仓储装饰器
type CachedUserRepository struct {
	repository domain.UserRepository
	cache      infrastructure.Cache
	ttl        time.Duration
}

// NewCachedUserRepository 创建带缓存的用户仓储
func NewCachedUserRepository(repository domain.UserRepository, cache infrastructure.Cache, ttl time.Duration) *CachedUserRepository {
	if ttl == 0 {
		ttl = 30 * time.Minute // 默认30分钟缓存
	}

	return &CachedUserRepository{
		repository: repository,
		cache:      cache,
		ttl:        ttl,
	}
}

// Save 保存用户（清除相关缓存）
func (r *CachedUserRepository) Save(ctx context.Context, user *domain.User) error {
	// 先保存到数据库
	if err := r.repository.Save(ctx, user); err != nil {
		return err
	}

	// 清除相关缓存
	r.invalidateUserCache(ctx, user)

	return nil
}

// FindByID 根据ID查找用户（带缓存）
func (r *CachedUserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	// 尝试从缓存获取
	cacheKey := r.getUserCacheKey(id)
	if cached, err := r.cache.Get(ctx, cacheKey); err == nil {
		if user, ok := cached.(*domain.User); ok {
			return user, nil
		}
	}

	// 从数据库获取
	user, err := r.repository.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// 缓存结果
	_ = r.cache.Set(ctx, cacheKey, user, r.ttl)

	return user, nil
}

// FindByUsername 根据用户名查找用户（带缓存）
func (r *CachedUserRepository) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	// 尝试从缓存获取
	cacheKey := r.getUsernameCacheKey(username)
	if cached, err := r.cache.Get(ctx, cacheKey); err == nil {
		if user, ok := cached.(*domain.User); ok {
			return user, nil
		}
	}

	// 从数据库获取
	user, err := r.repository.FindByUsername(ctx, username)
	if err != nil {
		return nil, err
	}

	// 缓存结果
	_ = r.cache.Set(ctx, cacheKey, user, r.ttl)
	_ = r.cache.Set(ctx, r.getUserCacheKey(user.ID()), user, r.ttl)

	return user, nil
}

// FindByEmail 根据邮箱查找用户（带缓存）
func (r *CachedUserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	// 尝试从缓存获取
	cacheKey := r.getEmailCacheKey(email)
	if cached, err := r.cache.Get(ctx, cacheKey); err == nil {
		if user, ok := cached.(*domain.User); ok {
			return user, nil
		}
	}

	// 从数据库获取
	user, err := r.repository.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}

	// 缓存结果
	_ = r.cache.Set(ctx, cacheKey, user, r.ttl)
	_ = r.cache.Set(ctx, r.getUserCacheKey(user.ID()), user, r.ttl)

	return user, nil
}

// Delete 删除用户（清除缓存）
func (r *CachedUserRepository) Delete(ctx context.Context, id string) error {
	// 先获取用户信息以便清除相关缓存
	user, err := r.repository.FindByID(ctx, id)
	if err == nil {
		r.invalidateUserCache(ctx, user)
	}

	// 删除用户
	return r.repository.Delete(ctx, id)
}

// FindWithPagination 分页查找用户（带缓存）
func (r *CachedUserRepository) FindWithPagination(ctx context.Context, offset, limit int) ([]*domain.User, error) {
	// 分页查询通常不缓存，因为数据变化频繁
	return r.repository.FindWithPagination(ctx, offset, limit)
}

// FindAll 查找所有用户
func (r *CachedUserRepository) FindAll(ctx context.Context) ([]*domain.User, error) {
	// 全量查询通常不缓存，因为数据量可能很大
	return r.repository.FindAll(ctx)
}

// Count 统计用户总数（带缓存）
func (r *CachedUserRepository) Count(ctx context.Context) (int64, error) {
	cacheKey := "user:count:total"

	// 尝试从缓存获取
	if cached, err := r.cache.Get(ctx, cacheKey); err == nil {
		if count, ok := cached.(int64); ok {
			return count, nil
		}
	}

	// 从数据库获取
	count, err := r.repository.Count(ctx)
	if err != nil {
		return 0, err
	}

	// 缓存结果（较短的TTL，因为用户数量可能经常变化）
	_ = r.cache.Set(ctx, cacheKey, count, 5*time.Minute)

	return count, nil
}

// Exists 检查用户是否存在（带缓存）
func (r *CachedUserRepository) Exists(ctx context.Context, id string) (bool, error) {
	// 先检查缓存中是否有用户数据
	cacheKey := r.getUserCacheKey(id)
	if cached, err := r.cache.Get(ctx, cacheKey); err == nil {
		if _, ok := cached.(*domain.User); ok {
			return true, nil
		}
	}

	// 从数据库检查
	return r.repository.Exists(ctx, id)
}

// 缓存键生成方法

// getUserCacheKey 生成用户ID缓存键
func (r *CachedUserRepository) getUserCacheKey(id string) string {
	return fmt.Sprintf("user:id:%s", id)
}

// getUsernameCacheKey 生成用户名缓存键
func (r *CachedUserRepository) getUsernameCacheKey(username string) string {
	return fmt.Sprintf("user:username:%s", username)
}

// getEmailCacheKey 生成邮箱缓存键
func (r *CachedUserRepository) getEmailCacheKey(email string) string {
	return fmt.Sprintf("user:email:%s", email)
}

// invalidateUserCache 清除用户相关缓存
func (r *CachedUserRepository) invalidateUserCache(ctx context.Context, user *domain.User) {
	// 清除ID缓存
	_ = r.cache.Delete(ctx, r.getUserCacheKey(user.ID()))

	// 清除用户名缓存
	_ = r.cache.Delete(ctx, r.getUsernameCacheKey(user.Username().Value()))

	// 清除邮箱缓存
	_ = r.cache.Delete(ctx, r.getEmailCacheKey(user.Email().Value()))

	// 清除统计缓存
	_ = r.cache.Delete(ctx, "user:count:total")
}

// WarmupCache 预热缓存
func (r *CachedUserRepository) WarmupCache(ctx context.Context, userIDs []string) error {
	for _, id := range userIDs {
		if _, err := r.FindByID(ctx, id); err != nil {
			// 记录错误但继续处理其他用户
			fmt.Printf("Warning: failed to warmup cache for user %s: %v\n", id, err)
		}
	}
	return nil
}

// ClearCache 清除所有用户相关缓存
func (r *CachedUserRepository) ClearCache(ctx context.Context) error {
	// 获取所有用户相关的缓存键
	pattern := "user:*"
	keys, err := r.cache.Keys(ctx, pattern)
	if err != nil {
		return fmt.Errorf("failed to get cache keys: %w", err)
	}

	// 删除所有相关缓存
	for _, key := range keys {
		_ = r.cache.Delete(ctx, key)
	}

	return nil
}

// GetCacheStats 获取缓存统计信息
func (r *CachedUserRepository) GetCacheStats(ctx context.Context) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// 获取用户相关的缓存键数量
	pattern := "user:*"
	keys, err := r.cache.Keys(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to get cache keys: %w", err)
	}

	stats["total_cached_keys"] = len(keys)
	stats["cache_ttl_minutes"] = r.ttl.Minutes()

	// 按类型统计缓存键
	idKeys := 0
	usernameKeys := 0
	emailKeys := 0
	otherKeys := 0

	for _, key := range keys {
		switch {
		case len(key) > 8 && key[:8] == "user:id:":
			idKeys++
		case len(key) > 14 && key[:14] == "user:username:":
			usernameKeys++
		case len(key) > 11 && key[:11] == "user:email:":
			emailKeys++
		default:
			otherKeys++
		}
	}

	stats["cached_by_id"] = idKeys
	stats["cached_by_username"] = usernameKeys
	stats["cached_by_email"] = emailKeys
	stats["other_cached"] = otherKeys

	return stats, nil
}
