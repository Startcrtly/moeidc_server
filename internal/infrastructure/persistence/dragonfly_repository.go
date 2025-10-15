package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"moeserver/internal/domain"
)

// DragonflyClient DragonflyDB客户端接口
type DragonflyClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Exists(ctx context.Context, keys ...string) (int64, error)
	Keys(ctx context.Context, pattern string) ([]string, error)
	
	// 批量操作
	MGet(ctx context.Context, keys ...string) ([]interface{}, error)
	Pipeline() DragonflyPipeline
	
	// Hash操作
	HGet(ctx context.Context, key, field string) (string, error)
	HSet(ctx context.Context, key string, values ...interface{}) error
	HGetAll(ctx context.Context, key string) (map[string]string, error)
	HDel(ctx context.Context, key string, fields ...string) error
	
	// Set操作
	SAdd(ctx context.Context, key string, members ...interface{}) error
	SMembers(ctx context.Context, key string) ([]string, error)
	SRem(ctx context.Context, key string, members ...interface{}) error
	
	// Sorted Set操作
	ZAdd(ctx context.Context, key string, members ...interface{}) error
	ZRange(ctx context.Context, key string, start, stop int64) ([]string, error)
	ZRem(ctx context.Context, key string, members ...interface{}) error
	
	// 健康检查
	Ping(ctx context.Context) error
	
	Close() error
}

// DragonflyPipeline Pipeline接口
type DragonflyPipeline interface {
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
	Get(ctx context.Context, key string) error
	Del(ctx context.Context, keys ...string) error
	Exec(ctx context.Context) ([]interface{}, error)
	Close() error
}

// DragonflyRepository DragonflyDB仓储实现
type DragonflyRepository[T domain.AggregateRoot] struct {
	*BaseRepository[T]
	client    DragonflyClient
	keyPrefix string
	ttl       time.Duration
}

// NewDragonflyRepository 创建DragonflyDB仓储
func NewDragonflyRepository[T domain.AggregateRoot](client DragonflyClient, uow UnitOfWork, keyPrefix string, ttl time.Duration) *DragonflyRepository[T] {
	return &DragonflyRepository[T] {
		BaseRepository: NewBaseRepository[T](uow),
		client:         client,
		keyPrefix:      keyPrefix,
		ttl:            ttl,
	}
}

// Save 保存聚合根
func (r *DragonflyRepository[T]) Save(ctx context.Context, aggregate T) error {
	if err := r.BaseRepository.Save(ctx, aggregate); err != nil {
		return err
	}

	// 序列化聚合根
	data, err := r.serialize(aggregate)
	if err != nil {
		return fmt.Errorf("failed to serialize aggregate: %w", err)
	}

	// 保存到DragonflyDB
	key := r.buildKey(aggregate.ID())
	if err := r.client.Set(ctx, key, data, r.ttl); err != nil {
		return fmt.Errorf("failed to save aggregate to DragonflyDB: %w", err)
	}

	// 添加到索引
	if err := r.addToIndex(ctx, aggregate); err != nil {
		return fmt.Errorf("failed to add to index: %w", err)
	}

	return nil
}

// FindByID 根据ID查找聚合根
func (r *DragonflyRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	key := r.buildKey(id)
	data, err := r.client.Get(ctx, key)
	if err != nil {
		return zero, fmt.Errorf("entity with id '%s' not found: %w", id, err)
	}

	entity, err := r.deserialize(data)
	if err != nil {
		return zero, fmt.Errorf("failed to deserialize entity: %w", err)
	}

	return entity, nil
}

// FindAll 查找所有聚合根
func (r *DragonflyRepository[T]) FindAll(ctx context.Context) ([]T, error) {
	pattern := r.buildKey("*")
	keys, err := r.client.Keys(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to get keys: %w", err)
	}

	var results []T
	for _, key := range keys {
		data, err := r.client.Get(ctx, key)
		if err != nil {
			continue // 跳过获取失败的键
		}

		entity, err := r.deserialize(data)
		if err != nil {
			continue // 跳过反序列化失败的数据
		}

		if !entity.IsDeleted() {
			results = append(results, entity)
		}
	}

	return results, nil
}

// FindBySpecification 根据规约查找聚合根
func (r *DragonflyRepository[T]) FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	allEntities, err := r.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	var results []T
	for _, entity := range allEntities {
		if spec.IsSatisfiedBy(entity) {
			results = append(results, entity)
		}
	}

	return results, nil
}

// Count 统计聚合根数量
func (r *DragonflyRepository[T]) Count(ctx context.Context) (int64, error) {
	pattern := r.buildKey("*")
	keys, err := r.client.Keys(ctx, pattern)
	if err != nil {
		return 0, fmt.Errorf("failed to get keys: %w", err)
	}

	count := int64(0)
	for _, key := range keys {
		data, err := r.client.Get(ctx, key)
		if err != nil {
			continue
		}

		entity, err := r.deserialize(data)
		if err != nil {
			continue
		}

		if !entity.IsDeleted() {
			count++
		}
	}

	return count, nil
}

// CountBySpecification 根据规约统计聚合根数量
func (r *DragonflyRepository[T]) CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error) {
	entities, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return 0, err
	}

	return int64(len(entities)), nil
}

// Delete 删除
func (r *DragonflyRepository[T]) Delete(ctx context.Context, id string) error {
	if err := r.BaseRepository.Delete(ctx, id); err != nil {
		return err
	}

	// 软删除：标记为已删除而不是物理删除
	entity, err := r.FindByID(ctx, id)
	if err != nil {
		return err
	}

	entity.MarkAsDeleted()
	return r.Save(ctx, entity)
}

// HardDelete 物理删除
func (r *DragonflyRepository[T]) HardDelete(ctx context.Context, id string) error {
	key := r.buildKey(id)
	if err := r.client.Del(ctx, key); err != nil {
		return fmt.Errorf("failed to delete entity from DragonflyDB: %w", err)
	}

	// 从索引中移除
	if err := r.removeFromIndex(ctx, id); err != nil {
		return fmt.Errorf("failed to remove from index: %w", err)
	}

	return nil
}

// buildKey 构建键名
func (r *DragonflyRepository[T]) buildKey(id string) string {
	return fmt.Sprintf("%s:%s", r.keyPrefix, id)
}

// serialize 序列化聚合根
func (r *DragonflyRepository[T]) serialize(aggregate T) (string, error) {
	data, err := json.Marshal(aggregate)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// deserialize 反序列化聚合根
func (r *DragonflyRepository[T]) deserialize(data string) (T, error) {
	var zero T
	var entity T

	// 创建新实例
	entityType := reflect.TypeOf(zero).Elem()
	entityValue := reflect.New(entityType)
	entity = entityValue.Interface().(T)

	if err := json.Unmarshal([]byte(data), entity); err != nil {
		return zero, err
	}

	return entity, nil
}

// addToIndex 添加到索引
func (r *DragonflyRepository[T]) addToIndex(ctx context.Context, aggregate T) error {
	indexKey := fmt.Sprintf("%s:index", r.keyPrefix)
	return r.client.SAdd(ctx, indexKey, aggregate.ID())
}

// removeFromIndex 从索引中移除
func (r *DragonflyRepository[T]) removeFromIndex(ctx context.Context, id string) error {
	indexKey := fmt.Sprintf("%s:index", r.keyPrefix)
	return r.client.SRem(ctx, indexKey, id)
}
