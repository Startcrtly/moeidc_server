package persistence

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisDragonflyClient Redis客户端适配器，用于连接DragonflyDB
type RedisDragonflyClient struct {
	client *redis.Client
}

// NewRedisDragonflyClient 创建Redis客户端适配器，用于连接DragonflyDB
func NewRedisDragonflyClient(addr, password string, db int) *RedisDragonflyClient {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	return &RedisDragonflyClient{
		client: client,
	}
}

// Get 获取键值
func (c *RedisDragonflyClient) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, key).Result()
}

// Set 设置键值
func (c *RedisDragonflyClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	return c.client.Set(ctx, key, value, expiration).Err()
}

// Del 删除键
func (c *RedisDragonflyClient) Del(ctx context.Context, keys ...string) error {
	return c.client.Del(ctx, keys...).Err()
}

// Exists 检查键是否存在
func (c *RedisDragonflyClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	return c.client.Exists(ctx, keys...).Result()
}

// Keys 获取匹配的键
func (c *RedisDragonflyClient) Keys(ctx context.Context, pattern string) ([]string, error) {
	return c.client.Keys(ctx, pattern).Result()
}

// HGet 获取哈希字段值
func (c *RedisDragonflyClient) HGet(ctx context.Context, key, field string) (string, error) {
	return c.client.HGet(ctx, key, field).Result()
}

// HSet 设置哈希字段值
func (c *RedisDragonflyClient) HSet(ctx context.Context, key string, values ...interface{}) error {
	return c.client.HSet(ctx, key, values...).Err()
}

// HGetAll 获取所有哈希字段
func (c *RedisDragonflyClient) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	return c.client.HGetAll(ctx, key).Result()
}

// HDel 删除哈希字段
func (c *RedisDragonflyClient) HDel(ctx context.Context, key string, fields ...string) error {
	return c.client.HDel(ctx, key, fields...).Err()
}

// SAdd 添加集合成员
func (c *RedisDragonflyClient) SAdd(ctx context.Context, key string, members ...interface{}) error {
	return c.client.SAdd(ctx, key, members...).Err()
}

// SMembers 获取集合所有成员
func (c *RedisDragonflyClient) SMembers(ctx context.Context, key string) ([]string, error) {
	return c.client.SMembers(ctx, key).Result()
}

// SRem 删除集合成员
func (c *RedisDragonflyClient) SRem(ctx context.Context, key string, members ...interface{}) error {
	return c.client.SRem(ctx, key, members...).Err()
}

// ZAdd 添加有序集合成员
func (c *RedisDragonflyClient) ZAdd(ctx context.Context, key string, members ...interface{}) error {
	// Convert to redis.Z format
	zMembers := make([]redis.Z, 0, len(members)/2)
	for i := 0; i < len(members); i += 2 {
		if i+1 < len(members) {
			score, ok := members[i].(float64)
			if !ok {
				score = 0
			}
			zMembers = append(zMembers, redis.Z{
				Score:  score,
				Member: members[i+1],
			})
		}
	}
	return c.client.ZAdd(ctx, key, zMembers...).Err()
}

// ZRange 获取有序集合范围
func (c *RedisDragonflyClient) ZRange(ctx context.Context, key string, start, stop int64) ([]string, error) {
	return c.client.ZRange(ctx, key, start, stop).Result()
}

// ZRem 删除有序集合成员
func (c *RedisDragonflyClient) ZRem(ctx context.Context, key string, members ...interface{}) error {
	return c.client.ZRem(ctx, key, members...).Err()
}

// Close 关闭连接
func (c *RedisDragonflyClient) Close() error {
	return c.client.Close()
}

// MGet 批量获取多个key的值
func (c *RedisDragonflyClient) MGet(ctx context.Context, keys ...string) ([]interface{}, error) {
	if c.client == nil {
		return nil, fmt.Errorf("Redis客户端未连接")
	}
	
	cmd := c.client.MGet(ctx, keys...)
	return cmd.Result()
}

// Pipeline 创建Pipeline
func (c *RedisDragonflyClient) Pipeline() DragonflyPipeline {
	if c.client == nil {
		return nil
	}
	
	return &RedisDragonflyPipeline{
		pipe: c.client.Pipeline(),
	}
}

// PoolStats 获取连接池统计信息
func (c *RedisDragonflyClient) PoolStats() *redis.PoolStats {
	return c.client.PoolStats()
}

// Info 获取服务器信息
func (c *RedisDragonflyClient) Info(ctx context.Context, sections ...string) *redis.StringCmd {
	return c.client.Info(ctx, sections...)
}

// RedisDragonflyPipeline Redis Pipeline适配器
type RedisDragonflyPipeline struct {
	pipe redis.Pipeliner
}

// Set Pipeline设置键值
func (p *RedisDragonflyPipeline) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	p.pipe.Set(ctx, key, value, expiration)
	return nil
}

// Get Pipeline获取键值
func (p *RedisDragonflyPipeline) Get(ctx context.Context, key string) error {
	p.pipe.Get(ctx, key)
	return nil
}

// Del Pipeline删除键
func (p *RedisDragonflyPipeline) Del(ctx context.Context, keys ...string) error {
	p.pipe.Del(ctx, keys...)
	return nil
}

// Exec 执行Pipeline
func (p *RedisDragonflyPipeline) Exec(ctx context.Context) ([]interface{}, error) {
	cmds, err := p.pipe.Exec(ctx)
	if err != nil {
		return nil, err
	}
	
	results := make([]interface{}, len(cmds))
	for i, cmd := range cmds {
		results[i] = cmd
	}
	return results, nil
}

// Close 关闭Pipeline
func (p *RedisDragonflyPipeline) Close() error {
	// Redis Pipeline 不需要显式关闭，返回nil
	return nil
}

// Ping 健康检查
func (c *RedisDragonflyClient) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}
