package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// TokenBlacklistL2Cache L2 DragonflyDB缓存实现
type TokenBlacklistL2Cache struct {
	config     L2CacheConfig
	client     *DragonflyClient
	stats      L2CacheStats
	statsMutex sync.RWMutex
}

// NewTokenBlacklistL2Cache 创建L2 DragonflyDB缓存
func NewTokenBlacklistL2Cache(config L2CacheConfig, client *DragonflyClient) *TokenBlacklistL2Cache {
	return &TokenBlacklistL2Cache{
		config: config,
		client: client,
		stats: L2CacheStats{
			Enabled:   config.Enabled,
			Connected: false,
		},
	}
}

// Get 获取缓存值
func (c *TokenBlacklistL2Cache) Get(ctx context.Context, tokenHash string) (*L2CacheEntry, bool) {
	if !c.config.Enabled || c.client == nil {
		c.incrementMiss()
		return nil, false
	}

	key := c.buildKey(tokenHash)

	result, err := c.client.GetClient().Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			c.incrementMiss()
			return nil, false
		}
		// 记录错误但不抛出，降级处理
		c.incrementMiss()
		return nil, false
	}

	var entry L2CacheEntry
	if err := json.Unmarshal([]byte(result), &entry); err != nil {
		c.incrementMiss()
		return nil, false
	}

	// 检查是否过期
	if entry.IsExpired() {
		// 异步删除过期条目
		go func() {
			c.client.GetClient().Del(context.Background(), key)
		}()
		c.incrementMiss()
		return nil, false
	}

	c.incrementHit()
	return &entry, true
}

// GetBatch 批量获取缓存值以提高效率
func (c *TokenBlacklistL2Cache) GetBatch(ctx context.Context, tokenHashes []string) (map[string]*L2CacheEntry, error) {
	if !c.config.Enabled || c.client == nil || len(tokenHashes) == 0 {
		return make(map[string]*L2CacheEntry), nil
	}

	// 构建所有键
	keys := make([]string, len(tokenHashes))
	for i, tokenHash := range tokenHashes {
		keys[i] = c.buildKey(tokenHash)
	}

	// 使用MGET批量获取
	results, err := c.client.GetClient().MGet(ctx, keys...).Result()
	if err != nil {
		// 批量操作失败时，统计所有为miss
		for range tokenHashes {
			c.incrementMiss()
		}
		return nil, fmt.Errorf("failed to batch get cache entries: %w", err)
	}

	entries := make(map[string]*L2CacheEntry)
	expiredKeys := make([]string, 0)

	for i, result := range results {
		tokenHash := tokenHashes[i]

		if result == nil {
			// 键不存在
			c.incrementMiss()
			continue
		}

		resultStr, ok := result.(string)
		if !ok {
			c.incrementMiss()
			continue
		}

		var entry L2CacheEntry
		if err := json.Unmarshal([]byte(resultStr), &entry); err != nil {
			c.incrementMiss()
			continue
		}

		// 检查是否过期
		if entry.IsExpired() {
			expiredKeys = append(expiredKeys, keys[i])
			c.incrementMiss()
			continue
		}

		entries[tokenHash] = &entry
		c.incrementHit()
	}

	// 异步删除过期的键
	if len(expiredKeys) > 0 {
		go func() {
			c.client.GetClient().Del(context.Background(), expiredKeys...)
		}()
	}

	return entries, nil
}

// Set 设置缓存值
func (c *TokenBlacklistL2Cache) Set(ctx context.Context, tokenHash string, entry *L2CacheEntry) error {
	if !c.config.Enabled || c.client == nil {
		return nil
	}

	key := c.buildKey(tokenHash)

	data, err := entry.ToJSON()
	if err != nil {
		return fmt.Errorf("failed to serialize cache entry: %w", err)
	}

	// 计算TTL
	ttl := c.config.TTL
	if entry.ExpiresAt.Before(time.Now().Add(ttl)) {
		// 如果条目的过期时间早于配置的TTL，使用条目的过期时间
		ttl = time.Until(entry.ExpiresAt)
		if ttl <= 0 {
			return nil // 已经过期，不需要缓存
		}
	}

	err = c.client.GetClient().Set(ctx, key, data, ttl).Err()
	if err != nil {
		return fmt.Errorf("failed to set cache entry: %w", err)
	}

	return nil
}

// SetBatch 批量设置缓存值
func (c *TokenBlacklistL2Cache) SetBatch(ctx context.Context, entries map[string]*L2CacheEntry) error {
	if !c.config.Enabled || c.client == nil || len(entries) == 0 {
		return nil
	}

	pipe := c.client.GetClient().Pipeline()

	for tokenHash, entry := range entries {
		key := c.buildKey(tokenHash)

		data, err := entry.ToJSON()
		if err != nil {
			continue // 跳过序列化失败的条目
		}

		// 计算TTL
		ttl := c.config.TTL
		if entry.ExpiresAt.Before(time.Now().Add(ttl)) {
			ttl = time.Until(entry.ExpiresAt)
			if ttl <= 0 {
				continue // 跳过已过期的条目
			}
		}

		pipe.Set(ctx, key, data, ttl)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to execute batch set: %w", err)
	}

	return nil
}

// Delete 删除缓存值
func (c *TokenBlacklistL2Cache) Delete(ctx context.Context, tokenHash string) error {
	if !c.config.Enabled || c.client == nil {
		return nil
	}

	key := c.buildKey(tokenHash)
	return c.client.GetClient().Del(ctx, key).Err()
}

// DeleteBatch 批量删除缓存值
func (c *TokenBlacklistL2Cache) DeleteBatch(ctx context.Context, tokenHashes []string) error {
	if !c.config.Enabled || c.client == nil || len(tokenHashes) == 0 {
		return nil
	}

	keys := make([]string, len(tokenHashes))
	for i, tokenHash := range tokenHashes {
		keys[i] = c.buildKey(tokenHash)
	}

	return c.client.GetClient().Del(ctx, keys...).Err()
}

// Exists 检查键是否存在
func (c *TokenBlacklistL2Cache) Exists(ctx context.Context, tokenHash string) (bool, error) {
	if !c.config.Enabled || c.client == nil {
		return false, nil
	}

	key := c.buildKey(tokenHash)
	result, err := c.client.GetClient().Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}

	return result > 0, nil
}

// ExistsBatch 批量检查键是否存在
func (c *TokenBlacklistL2Cache) ExistsBatch(ctx context.Context, tokenHashes []string) (map[string]bool, error) {
	if !c.config.Enabled || c.client == nil || len(tokenHashes) == 0 {
		return make(map[string]bool), nil
	}

	// 构建所有键
	keys := make([]string, len(tokenHashes))
	for i, tokenHash := range tokenHashes {
		keys[i] = c.buildKey(tokenHash)
	}

	// 使用pipeline批量检查存在性
	pipe := c.client.GetClient().Pipeline()
	cmds := make([]*redis.IntCmd, len(keys))

	for i, key := range keys {
		cmds[i] = pipe.Exists(ctx, key)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to batch check existence: %w", err)
	}

	result := make(map[string]bool)
	for i, cmd := range cmds {
		tokenHash := tokenHashes[i]
		exists, err := cmd.Result()
		if err != nil {
			result[tokenHash] = false
		} else {
			result[tokenHash] = exists > 0
		}
	}

	return result, nil
}

// Clear 清空所有缓存（谨慎使用）
func (c *TokenBlacklistL2Cache) Clear(ctx context.Context) error {
	if !c.config.Enabled || c.client == nil {
		return nil
	}

	pattern := c.config.KeyPrefix + "*"

	// 使用SCAN命令获取所有匹配的键
	var cursor uint64
	var keys []string

	for {
		result, nextCursor, err := c.client.GetClient().Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("failed to scan keys: %w", err)
		}

		keys = append(keys, result...)
		cursor = nextCursor

		if cursor == 0 {
			break
		}
	}

	// 批量删除
	if len(keys) > 0 {
		return c.client.GetClient().Del(ctx, keys...).Err()
	}

	return nil
}

// GetSize 获取缓存大小
func (c *TokenBlacklistL2Cache) GetSize(ctx context.Context) (int64, error) {
	if !c.config.Enabled || c.client == nil {
		return 0, nil
	}

	pattern := c.config.KeyPrefix + "*"
	var cursor uint64
	var count int64

	for {
		result, nextCursor, err := c.client.GetClient().Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return 0, fmt.Errorf("failed to scan keys: %w", err)
		}

		count += int64(len(result))
		cursor = nextCursor

		if cursor == 0 {
			break
		}
	}

	return count, nil
}

// GetStats 获取缓存统计信息
func (c *TokenBlacklistL2Cache) GetStats(ctx context.Context) L2CacheStats {
	c.statsMutex.RLock()
	stats := c.stats
	c.statsMutex.RUnlock()

	// 更新连接状态
	if c.client != nil {
		stats.Connected = c.client.Ping() == nil
		if stats.Connected {
			// 获取连接池统计
			stats.ConnectionPool = c.client.GetStats()
		}
	}

	// 获取缓存大小
	if size, err := c.GetSize(ctx); err == nil {
		stats.Size = size
	}

	return stats
}

// HealthCheck 健康检查
func (c *TokenBlacklistL2Cache) HealthCheck(ctx context.Context) error {
	// 1. 检查缓存是否启用
	if !c.config.Enabled {
		return errors.New("L2 cache is disabled")
	}

	// 2. 检查客户端连接
	if c.client == nil {
		return errors.New("dragonfly client is nil")
	}

	// 3. 设置健康检查超时时间
	healthCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 4. 检查连接状态
	if err := c.client.Ping(); err != nil {
		return fmt.Errorf("dragonfly connection failed: %w", err)
	}

	// 5. 生成唯一的测试键值，避免冲突
	testID := fmt.Sprintf("health_check_%d", time.Now().UnixNano())
	testKey := c.buildKey(testID)
	testEntry := NewL2CacheEntry(testID, false, time.Now().Add(time.Minute), "health_check")

	// 6. 写测试 - 使用带超时的上下文
	if err := c.Set(healthCtx, testID, testEntry); err != nil {
		return fmt.Errorf("write test failed for key %s: %w", testKey, err)
	}

	// 7. 读测试
	entry, found := c.Get(healthCtx, testID)
	if !found {
		return fmt.Errorf("read test failed: key %s not found", testKey)
	}

	// 8. 验证读取的数据完整性
	if entry == nil {
		return fmt.Errorf("read test failed: nil entry for key %s", testKey)
	}

	// 9. 清理测试数据 - 确保在超时情况下也能尝试清理
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cleanupCancel()

	if err := c.client.GetClient().Del(cleanupCtx, testKey).Err(); err != nil {
		// 记录清理失败但不作为健康检查失败
		// 在实际应用中可以使用日志记录器记录警告
		// 这里暂时忽略清理错误，不影响健康检查结果
	}

	// 10. 返回成功
	return nil
}

// 添加详细的健康检查报告
func (c *TokenBlacklistL2Cache) DetailedHealthCheck(ctx context.Context) *HealthReport {
	report := &HealthReport{
		Timestamp: time.Now(),
		Component: "TokenBlacklistL2Cache",
	}

	// 检查基本配置
	if !c.config.Enabled {
		report.Status = HealthStatusDisabled
		report.Message = "L2 cache is disabled"
		return report
	}

	if c.client == nil {
		report.Status = HealthStatusUnhealthy
		report.Message = "Dragonfly client is nil"
		return report
	}

	// 执行完整健康检查
	if err := c.HealthCheck(ctx); err != nil {
		report.Status = HealthStatusUnhealthy
		report.Message = err.Error()
	} else {
		report.Status = HealthStatusHealthy
		report.Message = "All health checks passed"
	}

	return report
}

// 健康检查报告结构体
type HealthReport struct {
	Timestamp time.Time `json:"timestamp"`
	Component string    `json:"component"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
}

// 健康状态常量
const (
	HealthStatusHealthy   = "healthy"
	HealthStatusUnhealthy = "unhealthy"
	HealthStatusDisabled  = "disabled"
)

// GetKeys 获取所有键
func (c *TokenBlacklistL2Cache) GetKeys(ctx context.Context) ([]string, error) {
	if !c.config.Enabled || c.client == nil {
		return nil, nil
	}

	pattern := c.config.KeyPrefix + "*"
	var cursor uint64
	var keys []string

	for {
		result, nextCursor, err := c.client.GetClient().Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, fmt.Errorf("failed to scan keys: %w", err)
		}

		// 移除前缀，只返回token hash
		for _, key := range result {
			if tokenHash := c.extractTokenHash(key); tokenHash != "" {
				keys = append(keys, tokenHash)
			}
		}

		cursor = nextCursor

		if cursor == 0 {
			break
		}
	}

	return keys, nil
}

// buildKey 构建缓存键
func (c *TokenBlacklistL2Cache) buildKey(tokenHash string) string {
	return c.config.KeyPrefix + tokenHash
}

// extractTokenHash 从缓存键中提取token hash
func (c *TokenBlacklistL2Cache) extractTokenHash(key string) string {
	if len(key) > len(c.config.KeyPrefix) {
		return key[len(c.config.KeyPrefix):]
	}
	return ""
}

// incrementHit 增加命中计数
func (c *TokenBlacklistL2Cache) incrementHit() {
	c.statsMutex.Lock()
	defer c.statsMutex.Unlock()

	c.stats.HitCount++
	c.updateHitRate()
}

// incrementMiss 增加未命中计数
func (c *TokenBlacklistL2Cache) incrementMiss() {
	c.statsMutex.Lock()
	defer c.statsMutex.Unlock()

	c.stats.MissCount++
	c.updateHitRate()
}

// updateHitRate 更新命中率（需要持有锁）
func (c *TokenBlacklistL2Cache) updateHitRate() {
	total := c.stats.HitCount + c.stats.MissCount
	if total > 0 {
		c.stats.HitRate = float64(c.stats.HitCount) / float64(total)
	}
}

// SetWithPipeline 使用pipeline进行高效的批量混合操作
func (c *TokenBlacklistL2Cache) SetWithPipeline(ctx context.Context, operations []PipelineOperation) error {
	if !c.config.Enabled || c.client == nil || len(operations) == 0 {
		return nil
	}

	pipe := c.client.GetClient().Pipeline()

	for _, op := range operations {
		switch op.Type {
		case PipelineOpSet:
			if op.Entry != nil {
				key := c.buildKey(op.TokenHash)
				data, err := op.Entry.ToJSON()
				if err != nil {
					continue // 跳过序列化失败的条目
				}

				// 计算TTL
				ttl := c.config.TTL
				if op.Entry.ExpiresAt.Before(time.Now().Add(ttl)) {
					ttl = time.Until(op.Entry.ExpiresAt)
					if ttl <= 0 {
						continue // 跳过已过期的条目
					}
				}

				pipe.Set(ctx, key, data, ttl)
			}
		case PipelineOpDelete:
			key := c.buildKey(op.TokenHash)
			pipe.Del(ctx, key)
		case PipelineOpExpire:
			if op.TTL > 0 {
				key := c.buildKey(op.TokenHash)
				pipe.Expire(ctx, key, op.TTL)
			}
		}
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to execute pipeline operations: %w", err)
	}

	return nil
}

// PipelineOperationType 管道操作类型
type PipelineOperationType int

const (
	PipelineOpSet PipelineOperationType = iota
	PipelineOpDelete
	PipelineOpExpire
)

// PipelineOperation 管道操作
type PipelineOperation struct {
	Type      PipelineOperationType
	TokenHash string
	Entry     *L2CacheEntry
	TTL       time.Duration
}

// GetMultiWithTTL 批量获取缓存值并返回TTL信息
func (c *TokenBlacklistL2Cache) GetMultiWithTTL(ctx context.Context, tokenHashes []string) (map[string]*L2CacheEntryWithTTL, error) {
	if !c.config.Enabled || c.client == nil || len(tokenHashes) == 0 {
		return make(map[string]*L2CacheEntryWithTTL), nil
	}

	// 使用pipeline批量获取值和TTL
	pipe := c.client.GetClient().Pipeline()
	getCmds := make([]*redis.StringCmd, len(tokenHashes))
	ttlCmds := make([]*redis.DurationCmd, len(tokenHashes))

	for i, tokenHash := range tokenHashes {
		key := c.buildKey(tokenHash)
		getCmds[i] = pipe.Get(ctx, key)
		ttlCmds[i] = pipe.TTL(ctx, key)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		// 批量操作失败时，统计所有为miss
		for range tokenHashes {
			c.incrementMiss()
		}
		return nil, fmt.Errorf("failed to batch get cache entries with TTL: %w", err)
	}

	entries := make(map[string]*L2CacheEntryWithTTL)
	expiredKeys := make([]string, 0)

	for i, getCmd := range getCmds {
		tokenHash := tokenHashes[i]

		result, err := getCmd.Result()
		if err != nil {
			if err == redis.Nil {
				c.incrementMiss()
				continue
			}
			c.incrementMiss()
			continue
		}

		var entry L2CacheEntry
		if err := json.Unmarshal([]byte(result), &entry); err != nil {
			c.incrementMiss()
			continue
		}

		// 检查是否过期
		if entry.IsExpired() {
			expiredKeys = append(expiredKeys, c.buildKey(tokenHash))
			c.incrementMiss()
			continue
		}

		// 获取TTL
		ttl, err := ttlCmds[i].Result()
		if err != nil {
			ttl = -1 // 表示无法获取TTL
		}

		entries[tokenHash] = &L2CacheEntryWithTTL{
			Entry: &entry,
			TTL:   ttl,
		}
		c.incrementHit()
	}

	// 异步删除过期的键
	if len(expiredKeys) > 0 {
		go func() {
			c.client.GetClient().Del(context.Background(), expiredKeys...)
		}()
	}

	return entries, nil
}

// L2CacheEntryWithTTL L2缓存条目包含TTL信息
type L2CacheEntryWithTTL struct {
	Entry *L2CacheEntry
	TTL   time.Duration
}
