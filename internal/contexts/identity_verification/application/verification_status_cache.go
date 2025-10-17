package application

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"moeserver/shared/infrastructure/cache"
)

// VerificationStatusCache 认证状态缓存接口
type VerificationStatusCache interface {
	// GetVerificationStatus 获取用户认证状态
	GetVerificationStatus(ctx context.Context, userID string) (bool, bool, error)
	
	// SetVerificationStatus 设置用户认证状态
	SetVerificationStatus(ctx context.Context, userID string, isVerified bool, ttl time.Duration) error
	
	// InvalidateVerificationStatus 使认证状态缓存失效
	InvalidateVerificationStatus(ctx context.Context, userID string) error
	
	// BatchInvalidateVerificationStatus 批量使认证状态缓存失效
	BatchInvalidateVerificationStatus(ctx context.Context, userIDs []string) error
	
	// GetCacheStats 获取缓存统计信息
	GetCacheStats() CacheStats
}

// CacheStats 缓存统计信息
type CacheStats struct {
	L1HitCount   int64 `json:"l1_hit_count"`
	L1MissCount  int64 `json:"l1_miss_count"`
	L2HitCount   int64 `json:"l2_hit_count"`
	L2MissCount  int64 `json:"l2_miss_count"`
	L1Size       int   `json:"l1_size"`
	TotalQueries int64 `json:"total_queries"`
}

// MultiLevelVerificationStatusCache 多级认证状态缓存实现
type MultiLevelVerificationStatusCache struct {
	l1Cache      *cache.MemoryCache    // L1内存缓存
	l2Cache      *redis.Client         // L2 DragonflyDB缓存
	keyPrefix    string                // 缓存键前缀
	defaultTTL   time.Duration         // 默认TTL
	l1TTL        time.Duration         // L1缓存TTL
	l2TTL        time.Duration         // L2缓存TTL
	
	// 统计信息
	stats struct {
		sync.RWMutex
		l1HitCount   int64
		l1MissCount  int64
		l2HitCount   int64
		l2MissCount  int64
		totalQueries int64
	}
}

// NewMultiLevelVerificationStatusCache 创建多级认证状态缓存
func NewMultiLevelVerificationStatusCache(
	l1Cache *cache.MemoryCache,
	l2Cache *redis.Client,
	keyPrefix string,
	defaultTTL time.Duration,
) *MultiLevelVerificationStatusCache {
	return &MultiLevelVerificationStatusCache{
		l1Cache:    l1Cache,
		l2Cache:    l2Cache,
		keyPrefix:  keyPrefix,
		defaultTTL: defaultTTL,
		l1TTL:      5 * time.Minute,  // L1缓存5分钟
		l2TTL:      15 * time.Minute, // L2缓存15分钟
	}
}

// GetVerificationStatus 获取用户认证状态
func (c *MultiLevelVerificationStatusCache) GetVerificationStatus(ctx context.Context, userID string) (bool, bool, error) {
	c.incrementTotalQueries()
	
	// 尝试从L1缓存获取
	if status, found, err := c.getFromL1Cache(userID); err == nil && found {
		c.incrementL1Hit()
		return status, true, nil
	}
	c.incrementL1Miss()
	
	// 尝试从L2缓存获取
	if status, found, err := c.getFromL2Cache(ctx, userID); err == nil && found {
		c.incrementL2Hit()
		// 回填L1缓存
		_ = c.setToL1Cache(userID, status, c.l1TTL)
		return status, true, nil
	}
	c.incrementL2Miss()
	
	return false, false, nil
}

// SetVerificationStatus 设置用户认证状态
func (c *MultiLevelVerificationStatusCache) SetVerificationStatus(ctx context.Context, userID string, isVerified bool, ttl time.Duration) error {
	if ttl == 0 {
		ttl = c.defaultTTL
	}
	
	// 设置到L1缓存
	if err := c.setToL1Cache(userID, isVerified, c.l1TTL); err != nil {
		return fmt.Errorf("failed to set L1 cache: %w", err)
	}
	
	// 设置到L2缓存
	if err := c.setToL2Cache(ctx, userID, isVerified, c.l2TTL); err != nil {
		return fmt.Errorf("failed to set L2 cache: %w", err)
	}
	
	return nil
}

// InvalidateVerificationStatus 使认证状态缓存失效
func (c *MultiLevelVerificationStatusCache) InvalidateVerificationStatus(ctx context.Context, userID string) error {
	// 从L1缓存删除
	_ = c.l1Cache.Delete(c.getL1Key(userID))
	
	// 从L2缓存删除
	key := c.getL2Key(userID)
	if err := c.l2Cache.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("failed to delete from L2 cache: %w", err)
	}
	
	return nil
}

// BatchInvalidateVerificationStatus 批量使认证状态缓存失效
func (c *MultiLevelVerificationStatusCache) BatchInvalidateVerificationStatus(ctx context.Context, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	
	// 批量从L1缓存删除
	for _, userID := range userIDs {
		_ = c.l1Cache.Delete(c.getL1Key(userID))
	}
	
	// 批量从L2缓存删除
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = c.getL2Key(userID)
	}
	
	if err := c.l2Cache.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("failed to batch delete from L2 cache: %w", err)
	}
	
	return nil
}

// GetCacheStats 获取缓存统计信息
func (c *MultiLevelVerificationStatusCache) GetCacheStats() CacheStats {
	c.stats.RLock()
	defer c.stats.RUnlock()
	
	return CacheStats{
		L1HitCount:   c.stats.l1HitCount,
		L1MissCount:  c.stats.l1MissCount,
		L2HitCount:   c.stats.l2HitCount,
		L2MissCount:  c.stats.l2MissCount,
		L1Size:       c.l1Cache.Size(),
		TotalQueries: c.stats.totalQueries,
	}
}

// getFromL1Cache 从L1缓存获取
func (c *MultiLevelVerificationStatusCache) getFromL1Cache(userID string) (bool, bool, error) {
	key := c.getL1Key(userID)
	value, err := c.l1Cache.Get(key)
	if err != nil {
		return false, false, err
	}
	
	if status, ok := value.(bool); ok {
		return status, true, nil
	}
	
	return false, false, fmt.Errorf("invalid cache value type")
}

// setToL1Cache 设置到L1缓存
func (c *MultiLevelVerificationStatusCache) setToL1Cache(userID string, isVerified bool, ttl time.Duration) error {
	key := c.getL1Key(userID)
	return c.l1Cache.Set(key, isVerified, ttl)
}

// getFromL2Cache 从L2缓存获取
func (c *MultiLevelVerificationStatusCache) getFromL2Cache(ctx context.Context, userID string) (bool, bool, error) {
	key := c.getL2Key(userID)
	result, err := c.l2Cache.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return false, false, nil
		}
		return false, false, err
	}
	
	return result == "1", true, nil
}

// setToL2Cache 设置到L2缓存
func (c *MultiLevelVerificationStatusCache) setToL2Cache(ctx context.Context, userID string, isVerified bool, ttl time.Duration) error {
	key := c.getL2Key(userID)
	value := "0"
	if isVerified {
		value = "1"
	}
	
	return c.l2Cache.Set(ctx, key, value, ttl).Err()
}

// getL1Key 获取L1缓存键
func (c *MultiLevelVerificationStatusCache) getL1Key(userID string) string {
	return fmt.Sprintf("verification_status:%s", userID)
}

// getL2Key 获取L2缓存键
func (c *MultiLevelVerificationStatusCache) getL2Key(userID string) string {
	return fmt.Sprintf("%s:verification_status:%s", c.keyPrefix, userID)
}

// 统计方法
func (c *MultiLevelVerificationStatusCache) incrementTotalQueries() {
	c.stats.Lock()
	c.stats.totalQueries++
	c.stats.Unlock()
}

func (c *MultiLevelVerificationStatusCache) incrementL1Hit() {
	c.stats.Lock()
	c.stats.l1HitCount++
	c.stats.Unlock()
}

func (c *MultiLevelVerificationStatusCache) incrementL1Miss() {
	c.stats.Lock()
	c.stats.l1MissCount++
	c.stats.Unlock()
}

func (c *MultiLevelVerificationStatusCache) incrementL2Hit() {
	c.stats.Lock()
	c.stats.l2HitCount++
	c.stats.Unlock()
}

func (c *MultiLevelVerificationStatusCache) incrementL2Miss() {
	c.stats.Lock()
	c.stats.l2MissCount++
	c.stats.Unlock()
}