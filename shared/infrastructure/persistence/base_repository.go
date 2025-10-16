package persistence

import (
	"context"
	"fmt"
	"reflect"

	"moeserver/shared/domain"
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

// SaveBatch 批量保存聚合根
func (r *BaseRepository[T]) SaveBatch(ctx context.Context, aggregates []T) error {
	for _, aggregate := range aggregates {
		if err := r.Save(ctx, aggregate); err != nil {
			return err
		}
	}
	return nil
}

// DeleteBatch 批量删除聚合根
func (r *BaseRepository[T]) DeleteBatch(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := r.Delete(ctx, id); err != nil {
			return err
		}
	}
	return nil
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

// FindWithPagination 分页查找聚合根
func (r *BaseRepository[T]) FindWithPagination(ctx context.Context, offset, limit int) ([]T, error) {
	// 这里应该实现分页查询逻辑
	return []T{}, fmt.Errorf("not implemented")
}

// GetUnitOfWork 获取工作单元
func (r *BaseRepository[T]) GetUnitOfWork() UnitOfWork {
	return r.uow
}
