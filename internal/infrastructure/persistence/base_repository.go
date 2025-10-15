package persistence

import (
	"context"
	"fmt"
	"reflect"

	"moeserver/internal/domain"
)

// BaseRepository 仓储基类
type BaseRepository[T domain.AggregateRoot] struct {
	entityType reflect.Type
	uow        UnitOfWork
}

// NewBaseRepository 创建基础仓储
func NewBaseRepository[T domain.AggregateRoot](uow UnitOfWork) *BaseRepository[T] {
	var zero T
	entityType := reflect.TypeOf(zero).Elem()

	return &BaseRepository[T]{
		entityType: entityType,
		uow:        uow,
	}
}

// Save 保存聚合根
func (r *BaseRepository[T]) Save(ctx context.Context, aggregate T) error {
	// 使用反射检查是否为nil
	if reflect.ValueOf(aggregate).IsNil() {
		return fmt.Errorf("aggregate cannot be nil")
	}

	// 检查是否为新实体
	if aggregate.IsTransient() {
		r.uow.RegisterNew(aggregate)
	} else {
		r.uow.RegisterDirty(aggregate)
	}

	// 处理领域事件
	if aggregate.HasDomainEvents() {
		// 这里应该发布领域事件
		// 在实际实现中，会通过事件总线发布事件
		events := aggregate.GetUncommittedEvents()
		for _, event := range events {
			// 发布事件的逻辑
			_ = event // 占位符
		}
		aggregate.MarkEventsAsCommitted()
	}

	return nil
}

// FindByID 根据ID查找聚合根
func (r *BaseRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	// 这里应该实现实际的查找逻辑
	// 在具体实现中，会查询数据库并构造聚合根
	return zero, fmt.Errorf("not implemented")
}

// FindByIDs 根据ID列表查找聚合根
func (r *BaseRepository[T]) FindByIDs(ctx context.Context, ids []string) ([]T, error) {
	if len(ids) == 0 {
		return []T{}, nil
	}

	var results []T
	for _, id := range ids {
		entity, err := r.FindByID(ctx, id)
		if err != nil {
			continue // 跳过不存在的实体
		}
		results = append(results, entity)
	}

	return results, nil
}

// FindAll 查找所有聚合根
func (r *BaseRepository[T]) FindAll(ctx context.Context) ([]T, error) {
	// 这里应该实现实际的查找逻辑
	return []T{}, fmt.Errorf("not implemented")
}

// FindBySpecification 根据规格查找聚合根
func (r *BaseRepository[T]) FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	// 这里应该实现基于规格的查询逻辑
	// 在具体实现中，会将规格转换为SQL查询
	return []T{}, fmt.Errorf("not implemented")
}

// FindOneBySpecification 根据规格查找单个聚合根
func (r *BaseRepository[T]) FindOneBySpecification(ctx context.Context, spec domain.Specification[T]) (T, error) {
	var zero T
	results, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return zero, err
	}

	if len(results) == 0 {
		return zero, fmt.Errorf("entity not found")
	}

	if len(results) > 1 {
		return zero, fmt.Errorf("multiple entities found, expected one")
	}

	return results[0], nil
}

// Count 统计聚合根数量
func (r *BaseRepository[T]) Count(ctx context.Context) (int64, error) {
	// 这里应该实现实际的统计逻辑
	return 0, fmt.Errorf("not implemented")
}

// CountBySpecification 根据规格统计聚合根数量
func (r *BaseRepository[T]) CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error) {
	if spec == nil {
		return r.Count(ctx)
	}

	// 这里应该实现基于规格的统计逻辑
	return 0, fmt.Errorf("not implemented")
}

// Exists 检查聚合根是否存在
func (r *BaseRepository[T]) Exists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("id cannot be empty")
	}

	_, err := r.FindByID(ctx, id)
	if err != nil {
		return false, nil
	}

	return true, nil
}

// Delete 删除聚合根
func (r *BaseRepository[T]) Delete(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("id cannot be empty")
	}

	entity, err := r.FindByID(ctx, id)
	if err != nil {
		return err
	}

	r.uow.RegisterDeleted(entity)
	return nil
}

// DeleteBySpecification 根据规格删除聚合根
func (r *BaseRepository[T]) DeleteBySpecification(ctx context.Context, spec domain.Specification[T]) error {
	if spec == nil {
		return fmt.Errorf("specification cannot be nil")
	}

	entities, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return err
	}

	for _, entity := range entities {
		r.uow.RegisterDeleted(entity)
	}

	return nil
}

// GetEntityType 获取实体类型
func (r *BaseRepository[T]) GetEntityType() reflect.Type {
	return r.entityType
}

// InMemoryRepository 内存仓储实现（用于测试）
type InMemoryRepository[T domain.AggregateRoot] struct {
	*BaseRepository[T]
	data map[string]T
}

// NewInMemoryRepository 创建内存仓储
func NewInMemoryRepository[T domain.AggregateRoot](uow UnitOfWork) *InMemoryRepository[T] {
	return &InMemoryRepository[T]{
		BaseRepository: NewBaseRepository[T](uow),
		data:           make(map[string]T),
	}
}

// Save 保存到内存
func (r *InMemoryRepository[T]) Save(ctx context.Context, aggregate T) error {
	if err := r.BaseRepository.Save(ctx, aggregate); err != nil {
		return err
	}

	r.data[aggregate.ID()] = aggregate
	return nil
}

// FindByID 从内存查找
func (r *InMemoryRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	entity, exists := r.data[id]
	if !exists {
		return zero, fmt.Errorf("entity with id '%s' not found", id)
	}

	return entity, nil
}

// FindAll 查找所有
func (r *InMemoryRepository[T]) FindAll(ctx context.Context) ([]T, error) {
	var results []T
	for _, entity := range r.data {
		if !entity.IsDeleted() {
			results = append(results, entity)
		}
	}
	return results, nil
}

// FindBySpecification 根据规格查找
func (r *InMemoryRepository[T]) FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	var results []T
	for _, entity := range r.data {
		if !entity.IsDeleted() && spec.IsSatisfiedBy(entity) {
			results = append(results, entity)
		}
	}

	return results, nil
}

// Count 统计数量
func (r *InMemoryRepository[T]) Count(ctx context.Context) (int64, error) {
	count := int64(0)
	for _, entity := range r.data {
		if !entity.IsDeleted() {
			count++
		}
	}
	return count, nil
}

// CountBySpecification 根据规格统计
func (r *InMemoryRepository[T]) CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error) {
	if spec == nil {
		return r.Count(ctx)
	}

	count := int64(0)
	for _, entity := range r.data {
		if !entity.IsDeleted() && spec.IsSatisfiedBy(entity) {
			count++
		}
	}

	return count, nil
}

// Delete 删除
func (r *InMemoryRepository[T]) Delete(ctx context.Context, id string) error {
	if err := r.BaseRepository.Delete(ctx, id); err != nil {
		return err
	}

	if entity, exists := r.data[id]; exists {
		entity.MarkAsDeleted()
		r.data[id] = entity
	}

	return nil
}

// Clear 清空数据（仅用于测试）
func (r *InMemoryRepository[T]) Clear() {
	r.data = make(map[string]T)
}
