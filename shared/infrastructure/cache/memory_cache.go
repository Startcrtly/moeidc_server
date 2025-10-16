package cache

import (
	"sync"
	"time"
)

// MemoryCache 内存缓存实现
type MemoryCache struct {
	items map[string]*cacheItem
	mutex sync.RWMutex
}

// cacheItem 缓存项
type cacheItem struct {
	value      interface{}
	expiration int64
}

// NewMemoryCache 创建内存缓存
func NewMemoryCache() *MemoryCache {
	cache := &MemoryCache{
		items: make(map[string]*cacheItem),
	}

	// 启动清理协程
	go cache.cleanup()

	return cache
}

// Get 获取缓存值
func (c *MemoryCache) Get(key string) (interface{}, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	item, exists := c.items[key]
	if !exists {
		return nil, ErrCacheKeyNotFound
	}

	// 检查是否过期
	if item.expiration > 0 && time.Now().UnixNano() > item.expiration {
		// 过期了，删除并返回错误
		delete(c.items, key)
		return nil, ErrCacheKeyExpired
	}

	return item.value, nil
}

// Set 设置缓存值
func (c *MemoryCache) Set(key string, value interface{}, ttl time.Duration) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	var expiration int64
	if ttl > 0 {
		expiration = time.Now().Add(ttl).UnixNano()
	}

	c.items[key] = &cacheItem{
		value:      value,
		expiration: expiration,
	}

	return nil
}

// Delete 删除缓存值
func (c *MemoryCache) Delete(key string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	delete(c.items, key)
	return nil
}

// Exists 检查键是否存在
func (c *MemoryCache) Exists(key string) (bool, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	item, exists := c.items[key]
	if !exists {
		return false, nil
	}

	// 检查是否过期
	if item.expiration > 0 && time.Now().UnixNano() > item.expiration {
		return false, nil
	}

	return true, nil
}

// Clear 清空所有缓存
func (c *MemoryCache) Clear() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.items = make(map[string]*cacheItem)
	return nil
}

// Size 获取缓存大小
func (c *MemoryCache) Size() int {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	return len(c.items)
}

// Keys 获取所有键
func (c *MemoryCache) Keys() []string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	keys := make([]string, 0, len(c.items))
	now := time.Now().UnixNano()

	for key, item := range c.items {
		// 跳过过期的键
		if item.expiration > 0 && now > item.expiration {
			continue
		}
		keys = append(keys, key)
	}

	return keys
}

// cleanup 清理过期项
func (c *MemoryCache) cleanup() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		c.cleanupExpired()
	}
}

// cleanupExpired 清理过期项
func (c *MemoryCache) cleanupExpired() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	now := time.Now().UnixNano()
	for key, item := range c.items {
		if item.expiration > 0 && now > item.expiration {
			delete(c.items, key)
		}
	}
}

// Stats 获取缓存统计信息
func (c *MemoryCache) Stats() MemoryCacheStats {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	expired := 0
	now := time.Now().UnixNano()

	for _, item := range c.items {
		if item.expiration > 0 && now > item.expiration {
			expired++
		}
	}

	return MemoryCacheStats{
		Keys:        len(c.items),
		ExpiredKeys: expired,
		HitCount:    0, // 需要额外跟踪
		MissCount:   0, // 需要额外跟踪
	}
}

// MemoryCacheStats 内存缓存统计信息
type MemoryCacheStats struct {
	Keys        int `json:"keys"`
	ExpiredKeys int `json:"expired_keys"`
	HitCount    int `json:"hit_count"`
	MissCount   int `json:"miss_count"`
}
