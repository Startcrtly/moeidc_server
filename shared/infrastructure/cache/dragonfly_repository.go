package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// CacheRepository DragonflyDB缓存仓储
type CacheRepository struct {
	client    *redis.Client
	keyPrefix string
}

// NewCacheRepository 创建缓存仓储
func NewCacheRepository(client *redis.Client, keyPrefix string) *CacheRepository {
	return &CacheRepository{
		client:    client,
		keyPrefix: keyPrefix,
	}
}

// buildKey 构建完整的键名
func (r *CacheRepository) buildKey(key string) string {
	if r.keyPrefix == "" {
		return key
	}
	return fmt.Sprintf("%s:%s", r.keyPrefix, key)
}

// Get 获取字符串值
func (r *CacheRepository) Get(ctx context.Context, key string) (string, error) {
	fullKey := r.buildKey(key)
	return r.client.Get(ctx, fullKey).Result()
}

// Set 设置字符串值
func (r *CacheRepository) Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	fullKey := r.buildKey(key)
	return r.client.Set(ctx, fullKey, value, ttl).Err()
}

// Delete 删除键
func (r *CacheRepository) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}

	fullKeys := make([]string, len(keys))
	for i, key := range keys {
		fullKeys[i] = r.buildKey(key)
	}

	return r.client.Del(ctx, fullKeys...).Err()
}

// Exists 检查键是否存在
func (r *CacheRepository) Exists(ctx context.Context, keys ...string) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}

	fullKeys := make([]string, len(keys))
	for i, key := range keys {
		fullKeys[i] = r.buildKey(key)
	}

	return r.client.Exists(ctx, fullKeys...).Result()
}

// GetObject 获取对象
func (r *CacheRepository) GetObject(ctx context.Context, key string, dest interface{}) error {
	data, err := r.Get(ctx, key)
	if err != nil {
		return err
	}

	return json.Unmarshal([]byte(data), dest)
}

// SetObject 设置对象
func (r *CacheRepository) SetObject(ctx context.Context, key string, obj interface{}, ttl time.Duration) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("failed to marshal object: %w", err)
	}

	return r.Set(ctx, key, string(data), ttl)
}

// HGet 获取哈希字段值
func (r *CacheRepository) HGet(ctx context.Context, key, field string) (string, error) {
	fullKey := r.buildKey(key)
	return r.client.HGet(ctx, fullKey, field).Result()
}

// HSet 设置哈希字段值
func (r *CacheRepository) HSet(ctx context.Context, key string, values ...interface{}) error {
	fullKey := r.buildKey(key)
	return r.client.HSet(ctx, fullKey, values...).Err()
}

// HGetAll 获取所有哈希字段
func (r *CacheRepository) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	fullKey := r.buildKey(key)
	return r.client.HGetAll(ctx, fullKey).Result()
}

// HDel 删除哈希字段
func (r *CacheRepository) HDel(ctx context.Context, key string, fields ...string) error {
	fullKey := r.buildKey(key)
	return r.client.HDel(ctx, fullKey, fields...).Err()
}

// SetHash 设置哈希对象
func (r *CacheRepository) SetHash(ctx context.Context, key string, obj interface{}) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("failed to marshal object: %w", err)
	}

	var objMap map[string]interface{}
	if err := json.Unmarshal(data, &objMap); err != nil {
		return fmt.Errorf("failed to unmarshal to map: %w", err)
	}

	// 转换为Redis HSET格式
	values := make([]interface{}, 0, len(objMap)*2)
	for k, v := range objMap {
		values = append(values, k, v)
	}

	return r.HSet(ctx, key, values...)
}

// GetHash 获取哈希对象
func (r *CacheRepository) GetHash(ctx context.Context, key string, dest interface{}) error {
	hashData, err := r.HGetAll(ctx, key)
	if err != nil {
		return err
	}

	// 转换为JSON再反序列化
	jsonData, err := json.Marshal(hashData)
	if err != nil {
		return fmt.Errorf("failed to marshal hash data: %w", err)
	}

	return json.Unmarshal(jsonData, dest)
}

// SAdd 添加到集合
func (r *CacheRepository) SAdd(ctx context.Context, key string, members ...interface{}) error {
	fullKey := r.buildKey(key)
	return r.client.SAdd(ctx, fullKey, members...).Err()
}

// SMembers 获取集合成员
func (r *CacheRepository) SMembers(ctx context.Context, key string) ([]string, error) {
	fullKey := r.buildKey(key)
	return r.client.SMembers(ctx, fullKey).Result()
}

// SRem 从集合中移除
func (r *CacheRepository) SRem(ctx context.Context, key string, members ...interface{}) error {
	fullKey := r.buildKey(key)
	return r.client.SRem(ctx, fullKey, members...).Err()
}

// SIsMember 检查是否为集合成员
func (r *CacheRepository) SIsMember(ctx context.Context, key string, member interface{}) (bool, error) {
	fullKey := r.buildKey(key)
	return r.client.SIsMember(ctx, fullKey, member).Result()
}

// SCard 获取集合成员数量
func (r *CacheRepository) SCard(ctx context.Context, key string) (int64, error) {
	fullKey := r.buildKey(key)
	return r.client.SCard(ctx, fullKey).Result()
}

// ZAdd 添加到有序集合
func (r *CacheRepository) ZAdd(ctx context.Context, key string, members ...redis.Z) error {
	fullKey := r.buildKey(key)
	return r.client.ZAdd(ctx, fullKey, members...).Err()
}

// ZRange 获取有序集合范围
func (r *CacheRepository) ZRange(ctx context.Context, key string, start, stop int64) ([]string, error) {
	fullKey := r.buildKey(key)
	return r.client.ZRange(ctx, fullKey, start, stop).Result()
}

// ZRangeWithScores 获取有序集合范围（带分数）
func (r *CacheRepository) ZRangeWithScores(ctx context.Context, key string, start, stop int64) ([]redis.Z, error) {
	fullKey := r.buildKey(key)
	return r.client.ZRangeWithScores(ctx, fullKey, start, stop).Result()
}

// ZRem 删除有序集合成员
func (r *CacheRepository) ZRem(ctx context.Context, key string, members ...interface{}) error {
	fullKey := r.buildKey(key)
	return r.client.ZRem(ctx, fullKey, members...).Err()
}

// ZScore 获取有序集合成员分数
func (r *CacheRepository) ZScore(ctx context.Context, key, member string) (float64, error) {
	fullKey := r.buildKey(key)
	return r.client.ZScore(ctx, fullKey, member).Result()
}

// ZCard 获取有序集合成员数量
func (r *CacheRepository) ZCard(ctx context.Context, key string) (int64, error) {
	fullKey := r.buildKey(key)
	return r.client.ZCard(ctx, fullKey).Result()
}

// Expire 设置过期时间
func (r *CacheRepository) Expire(ctx context.Context, key string, ttl time.Duration) error {
	fullKey := r.buildKey(key)
	return r.client.Expire(ctx, fullKey, ttl).Err()
}

// TTL 获取剩余过期时间
func (r *CacheRepository) TTL(ctx context.Context, key string) (time.Duration, error) {
	fullKey := r.buildKey(key)
	return r.client.TTL(ctx, fullKey).Result()
}

// Pipeline 创建Pipeline
func (r *CacheRepository) Pipeline() redis.Pipeliner {
	return r.client.Pipeline()
}

// TxPipeline 创建事务Pipeline
func (r *CacheRepository) TxPipeline() redis.Pipeliner {
	return r.client.TxPipeline()
}