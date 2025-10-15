package persistence

import (
	"context"
	"fmt"
	"reflect"

	"moeserver/internal/domain"

	"gorm.io/gorm"
)

// GormRepository GORM仓储实现
type GormRepository[T domain.AggregateRoot] struct {
	*BaseRepository[T]
	db        *gorm.DB
	tableName string
}

// NewGormRepository 创建GORM仓储
func NewGormRepository[T domain.AggregateRoot](db *gorm.DB, uow UnitOfWork, tableName string) *GormRepository[T] {
	return &GormRepository[T]{
		BaseRepository: NewBaseRepository[T](uow),
		db:             db,
		tableName:      tableName,
	}
}

// Save 保存聚合根
func (r *GormRepository[T]) Save(ctx context.Context, aggregate T) error {
	// 使用反射检查泛型类型是否为nil
	if reflect.ValueOf(aggregate).IsNil() {
		return fmt.Errorf("aggregate cannot be nil")
	}

	tx := r.getTransaction(ctx)

	// 检查是否存在
	var count int64
	if err := tx.WithContext(ctx).Model(aggregate).Where("id = ?", aggregate.ID()).Count(&count).Error; err != nil {
		return fmt.Errorf("failed to check existence: %w", err)
	}

	if count > 0 {
		// 更新
		if err := tx.WithContext(ctx).Save(aggregate).Error; err != nil {
			return fmt.Errorf("failed to update aggregate: %w", err)
		}
	} else {
		// 创建
		if err := tx.WithContext(ctx).Create(aggregate).Error; err != nil {
			return fmt.Errorf("failed to create aggregate: %w", err)
		}
	}

	// 发布领域事件
	if aggregate.HasDomainEvents() {
		events := aggregate.GetUncommittedEvents()
		for _, event := range events {
			// TODO: 实现事件发布逻辑
			_ = event
		}
		aggregate.MarkEventsAsCommitted()
	}

	return nil
}

// FindByID 根据ID查找
func (r *GormRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	var aggregate T
	tx := r.getTransaction(ctx)

	if err := tx.WithContext(ctx).Where("id = ? AND deleted = ?", id, false).First(&aggregate).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return zero, fmt.Errorf("aggregate with id '%s' not found", id)
		}
		return zero, fmt.Errorf("failed to find aggregate: %w", err)
	}

	return aggregate, nil
}

// FindByIDs 根据ID列表查找
func (r *GormRepository[T]) FindByIDs(ctx context.Context, ids []string) ([]T, error) {
	if len(ids) == 0 {
		return []T{}, nil
	}

	var aggregates []T
	tx := r.getTransaction(ctx)

	if err := tx.WithContext(ctx).Where("id IN ? AND deleted = ?", ids, false).Find(&aggregates).Error; err != nil {
		return nil, fmt.Errorf("failed to find aggregates: %w", err)
	}

	return aggregates, nil
}

// FindAll 查找所有
func (r *GormRepository[T]) FindAll(ctx context.Context) ([]T, error) {
	var aggregates []T
	tx := r.getTransaction(ctx)

	if err := tx.WithContext(ctx).Where("deleted = ?", false).Find(&aggregates).Error; err != nil {
		return nil, fmt.Errorf("failed to find all aggregates: %w", err)
	}

	return aggregates, nil
}

// FindBySpecification 根据规约查找
func (r *GormRepository[T]) FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	var aggregates []T
	tx := r.getTransaction(ctx)

	// 应用规约
	query := r.applySpecification(tx, spec)

	if err := query.WithContext(ctx).Find(&aggregates).Error; err != nil {
		return nil, fmt.Errorf("failed to find aggregates by specification: %w", err)
	}

	// 应用内存过滤
	var results []T
	for _, aggregate := range aggregates {
		if spec.IsSatisfiedBy(aggregate) {
			results = append(results, aggregate)
		}
	}

	return results, nil
}

// FindOneBySpecification 根据规约查找单个
func (r *GormRepository[T]) FindOneBySpecification(ctx context.Context, spec domain.Specification[T]) (T, error) {
	var zero T
	if spec == nil {
		return zero, fmt.Errorf("specification cannot be nil")
	}

	results, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return zero, err
	}

	if len(results) == 0 {
		return zero, fmt.Errorf("no aggregate found matching specification")
	}

	return results[0], nil
}

// Count 计数
func (r *GormRepository[T]) Count(ctx context.Context) (int64, error) {
	var count int64
	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	if err := tx.WithContext(ctx).Model(model).Where("deleted = ?", false).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count aggregates: %w", err)
	}

	return count, nil
}

// CountBySpecification 根据规约计数
func (r *GormRepository[T]) CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error) {
	if spec == nil {
		return r.Count(ctx)
	}

	var count int64
	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	// 应用规约
	query := r.applySpecification(tx, spec)

	if err := query.WithContext(ctx).Model(model).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count aggregates by specification: %w", err)
	}

	return count, nil
}

// Exists 检查是否存在
func (r *GormRepository[T]) Exists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("id cannot be empty")
	}

	var count int64
	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	if err := tx.WithContext(ctx).Model(model).Where("id = ? AND deleted = ?", id, false).Count(&count).Error; err != nil {
		return false, fmt.Errorf("failed to check existence: %w", err)
	}

	return count > 0, nil
}

// Delete 软删除
func (r *GormRepository[T]) Delete(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("id cannot be empty")
	}

	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	result := tx.WithContext(ctx).Model(model).Where("id = ?", id).Update("deleted", true)
	if result.Error != nil {
		return fmt.Errorf("failed to delete aggregate: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("aggregate with id '%s' not found", id)
	}

	return nil
}

// DeleteBySpecification 根据规约删除
func (r *GormRepository[T]) DeleteBySpecification(ctx context.Context, spec domain.Specification[T]) error {
	if spec == nil {
		return fmt.Errorf("specification cannot be nil")
	}

	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	// 应用规约
	query := r.applySpecification(tx, spec)

	if err := query.WithContext(ctx).Model(model).Update("deleted", true).Error; err != nil {
		return fmt.Errorf("failed to delete aggregates by specification: %w", err)
	}

	return nil
}

// HardDelete 硬删除
func (r *GormRepository[T]) HardDelete(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("id cannot be empty")
	}

	tx := r.getTransaction(ctx)

	// 创建一个零值实例来获取类型信息
	var zero T
	model := reflect.New(reflect.TypeOf(zero).Elem()).Interface()

	result := tx.WithContext(ctx).Where("id = ?", id).Delete(model)
	if result.Error != nil {
		return fmt.Errorf("failed to hard delete aggregate: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("aggregate with id '%s' not found", id)
	}

	return nil
}

// getTransaction 获取事务
func (r *GormRepository[T]) getTransaction(ctx context.Context) *gorm.DB {
	// TODO: 实现从上下文获取事务的逻辑
	return r.db
}

// applySpecification 应用规约
func (r *GormRepository[T]) applySpecification(query *gorm.DB, spec domain.Specification[T]) *gorm.DB {
	// 这里可以根据具体的规约类型来构建查询条件
	// 目前返回基础查询，实际实现中需要根据规约类型进行扩展
	return query.Where("deleted = ?", false)
}
