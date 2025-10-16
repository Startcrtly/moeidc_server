package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// TokenBlacklistL1Cache L1内存缓存实现
type TokenBlacklistL1Cache struct {
	config      L1CacheConfig
	items       map[string]*l1CacheItem
	lruList     *list.List
	mutex       sync.RWMutex
	stats       L1CacheStats
	stopCleanup chan struct{}
}

// l1CacheItem L1缓存项
type l1CacheItem struct {
	key     string
	entry   *L1CacheEntry
	element *list.Element
}

// NewTokenBlacklistL1Cache 创建L1内存缓存
func NewTokenBlacklistL1Cache(config L1CacheConfig) *TokenBlacklistL1Cache {
	cache := &TokenBlacklistL1Cache{
		config:      config,
		items:       make(map[string]*l1CacheItem),
		lruList:     list.New(),
		stats:       L1CacheStats{Enabled: config.Enabled, MaxSize: config.MaxSize},
		stopCleanup: make(chan struct{}),
	}

	if config.Enabled {
		// 启动清理协程
		go cache.startCleanup()
	}

	return cache
}

// Get 获取缓存值
func (c *TokenBlacklistL1Cache) Get(ctx context.Context, tokenHash string) (*L1CacheEntry, bool) {
	if !c.config.Enabled {
		return nil, false
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	item, exists := c.items[tokenHash]
	if !exists {
		c.stats.MissCount++
		c.updateHitRate()
		return nil, false
	}

	// 检查是否过期
	if item.entry.IsExpired() {
		c.removeItem(item)
		c.stats.MissCount++
		c.updateHitRate()
		return nil, false
	}

	// 更新LRU位置
	c.lruList.MoveToFront(item.element)

	// 更新访问信息
	item.entry.Touch()

	c.stats.HitCount++
	c.updateHitRate()

	return item.entry, true
}

// Set 设置缓存值
func (c *TokenBlacklistL1Cache) Set(ctx context.Context, tokenHash string, entry *L1CacheEntry) error {
	if !c.config.Enabled {
		return nil
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	// 如果已存在，更新值
	if existingItem, exists := c.items[tokenHash]; exists {
		existingItem.entry = entry
		c.lruList.MoveToFront(existingItem.element)
		return nil
	}

	// 检查容量限制
	if len(c.items) >= c.config.MaxSize {
		c.evictLRU()
	}

	// 添加新项
	element := c.lruList.PushFront(tokenHash)
	item := &l1CacheItem{
		key:     tokenHash,
		entry:   entry,
		element: element,
	}
	c.items[tokenHash] = item
	c.stats.Size = len(c.items)

	return nil
}

// Delete 删除缓存值
func (c *TokenBlacklistL1Cache) Delete(ctx context.Context, tokenHash string) error {
	if !c.config.Enabled {
		return nil
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	if item, exists := c.items[tokenHash]; exists {
		c.removeItem(item)
	}

	return nil
}

// Clear 清空所有缓存
func (c *TokenBlacklistL1Cache) Clear(ctx context.Context) error {
	if !c.config.Enabled {
		return nil
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.items = make(map[string]*l1CacheItem)
	c.lruList.Init()
	c.stats.Size = 0

	return nil
}

// Size 获取缓存大小
func (c *TokenBlacklistL1Cache) Size() int {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return len(c.items)
}

// GetStats 获取缓存统计信息
func (c *TokenBlacklistL1Cache) GetStats() L1CacheStats {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	stats := c.stats
	stats.Size = len(c.items)
	return stats
}

// HealthCheck 健康检查
func (c *TokenBlacklistL1Cache) HealthCheck(ctx context.Context) error {
	if !c.config.Enabled {
		return nil
	}

	// 简单的读写测试
	testKey := "health_check_test"
	testEntry := NewL1CacheEntry(false, time.Now().Add(time.Minute))

	if err := c.Set(ctx, testKey, testEntry); err != nil {
		return err
	}

	if _, found := c.Get(ctx, testKey); !found {
		return ErrCacheOperationTimeout
	}

	return c.Delete(ctx, testKey)
}

// Close 关闭缓存
func (c *TokenBlacklistL1Cache) Close() error {
	if c.stopCleanup != nil {
		close(c.stopCleanup)
	}
	return nil
}

// removeItem 移除缓存项（需要持有锁）
func (c *TokenBlacklistL1Cache) removeItem(item *l1CacheItem) {
	delete(c.items, item.key)
	c.lruList.Remove(item.element)
	c.stats.Size = len(c.items)
}

// evictLRU 淘汰最近最少使用的项（需要持有锁）
func (c *TokenBlacklistL1Cache) evictLRU() {
	if c.lruList.Len() == 0 {
		return
	}

	// 获取最后一个元素（最少使用）
	element := c.lruList.Back()
	if element != nil {
		key := element.Value.(string)
		if item, exists := c.items[key]; exists {
			c.removeItem(item)
			c.stats.EvictionCount++
		}
	}
}

// updateHitRate 更新命中率（需要持有锁）
func (c *TokenBlacklistL1Cache) updateHitRate() {
	total := c.stats.HitCount + c.stats.MissCount
	if total > 0 {
		c.stats.HitRate = float64(c.stats.HitCount) / float64(total)
	}
}

// startCleanup 启动清理协程
func (c *TokenBlacklistL1Cache) startCleanup() {
	ticker := time.NewTicker(c.config.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.cleanupExpired()
		case <-c.stopCleanup:
			return
		}
	}
}

// cleanupExpired 清理过期项
func (c *TokenBlacklistL1Cache) cleanupExpired() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	now := time.Now()
	var expiredKeys []string

	// 收集过期的键
	for key, item := range c.items {
		if item.entry.ExpiresAt.Before(now) {
			expiredKeys = append(expiredKeys, key)
		}
	}

	// 删除过期项
	for _, key := range expiredKeys {
		if item, exists := c.items[key]; exists {
			c.removeItem(item)
		}
	}
}

// GetExpiredCount 获取过期条目数量
func (c *TokenBlacklistL1Cache) GetExpiredCount() int {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	now := time.Now()
	count := 0

	for _, item := range c.items {
		if item.entry.ExpiresAt.Before(now) {
			count++
		}
	}

	return count
}

// GetKeys 获取所有有效键
func (c *TokenBlacklistL1Cache) GetKeys() []string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	now := time.Now()
	keys := make([]string, 0, len(c.items))

	for key, item := range c.items {
		if item.entry.ExpiresAt.After(now) {
			keys = append(keys, key)
		}
	}

	return keys
}
