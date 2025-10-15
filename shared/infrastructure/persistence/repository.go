package persistence

import (
	"context"
	"time"

	"moeserver/shared/domain"
)

// Repository 通用仓储接口，支持泛型
type Repository[T domain.AggregateRoot] interface {
	// 基础CRUD操作
	Save(ctx context.Context, aggregate T) error
	FindByID(ctx context.Context, id string) (T, error)
	Delete(ctx context.Context, id string) error
	FindAll(ctx context.Context) ([]T, error)
	Count(ctx context.Context) (int64, error)
	Exists(ctx context.Context, id string) (bool, error)

	// 批量操作
	SaveBatch(ctx context.Context, aggregates []T) error
	DeleteBatch(ctx context.Context, ids []string) error

	// 查询支持
	FindByIDs(ctx context.Context, ids []string) ([]T, error)
	FindWithPagination(ctx context.Context, offset, limit int) ([]T, error)
}

// TransactionManager 事务管理器接口
type TransactionManager interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	WithUnitOfWork(ctx context.Context, fn func(ctx context.Context, uow UnitOfWork) error) error
}

// BaseRepository 基础仓储实现
type BaseRepository[T domain.AggregateRoot] struct {
	uow UnitOfWork
}

// NewBaseRepository 创建基础仓储
func NewBaseRepository[T domain.AggregateRoot](uow UnitOfWork) *BaseRepository[T] {
	return &BaseRepository[T]{
		uow: uow,
	}
}

// Save 保存聚合根
func (r *BaseRepository[T]) Save(ctx context.Context, aggregate T) error {
	if aggregate.IsNew() {
		r.uow.RegisterNew(aggregate)
	} else if aggregate.IsDirty() {
		r.uow.RegisterDirty(aggregate)
	} else {
		r.uow.RegisterClean(aggregate)
	}
	return nil
}

// Delete 删除聚合根
func (r *BaseRepository[T]) Delete(ctx context.Context, id string) error {
	// 这里需要先查找实体，然后标记为删除
	// 具体实现由子类提供
	return nil
}

// GetUnitOfWork 获取工作单元
func (r *BaseRepository[T]) GetUnitOfWork() UnitOfWork {
	return r.uow
}

// BaseUnitOfWork 基础工作单元实现
type BaseUnitOfWork struct {
	isActive        bool
	trackedEntities map[string]*TrackedEntity
}

// NewBaseUnitOfWork 创建新的基础工作单元
func NewBaseUnitOfWork() *BaseUnitOfWork {
	return &BaseUnitOfWork{
		isActive:        false,
		trackedEntities: make(map[string]*TrackedEntity),
	}
}

// Begin 开始工作单元
func (u *BaseUnitOfWork) Begin(ctx context.Context) error {
	if u.isActive {
		return domain.NewInvalidStateError("unit of work is already active")
	}

	u.isActive = true
	u.trackedEntities = make(map[string]*TrackedEntity)
	return nil
}

// Commit 提交工作单元
func (u *BaseUnitOfWork) Commit(ctx context.Context) error {
	if !u.isActive {
		return domain.NewInvalidStateError("unit of work is not active")
	}

	defer func() {
		u.isActive = false
		u.trackedEntities = make(map[string]*TrackedEntity)
	}()

	return nil
}

// Rollback 回滚工作单元
func (u *BaseUnitOfWork) Rollback(ctx context.Context) error {
	if !u.isActive {
		return domain.NewInvalidStateError("unit of work is not active")
	}

	defer func() {
		u.isActive = false
		u.trackedEntities = make(map[string]*TrackedEntity)
	}()

	return nil
}

// IsActive 检查工作单元是否活跃
func (u *BaseUnitOfWork) IsActive() bool {
	return u.isActive
}

// RegisterNew 注册新实体
func (u *BaseUnitOfWork) RegisterNew(entity domain.AggregateRoot) {
	u.trackedEntities[entity.ID()] = &TrackedEntity{
		Entity: entity,
		State:  EntityStateNew,
	}
}

// RegisterDirty 注册脏实体
func (u *BaseUnitOfWork) RegisterDirty(entity domain.AggregateRoot) {
	if tracked, exists := u.trackedEntities[entity.ID()]; exists {
		if tracked.State != EntityStateNew {
			tracked.State = EntityStateDirty
		}
	} else {
		u.trackedEntities[entity.ID()] = &TrackedEntity{
			Entity: entity,
			State:  EntityStateDirty,
		}
	}
}

// RegisterDeleted 注册删除实体
func (u *BaseUnitOfWork) RegisterDeleted(entity domain.AggregateRoot) {
	if tracked, exists := u.trackedEntities[entity.ID()]; exists {
		if tracked.State == EntityStateNew {
			delete(u.trackedEntities, entity.ID())
		} else {
			tracked.State = EntityStateDeleted
		}
	} else {
		u.trackedEntities[entity.ID()] = &TrackedEntity{
			Entity: entity,
			State:  EntityStateDeleted,
		}
	}
}

// RegisterClean 注册干净实体
func (u *BaseUnitOfWork) RegisterClean(entity domain.AggregateRoot) {
	u.trackedEntities[entity.ID()] = &TrackedEntity{
		Entity: entity,
		State:  EntityStateClean,
	}
}

// GetNewEntities 获取新实体
func (u *BaseUnitOfWork) GetNewEntities() []domain.AggregateRoot {
	var entities []domain.AggregateRoot
	for _, tracked := range u.trackedEntities {
		if tracked.State == EntityStateNew {
			entities = append(entities, tracked.Entity)
		}
	}
	return entities
}

// GetDirtyEntities 获取脏实体
func (u *BaseUnitOfWork) GetDirtyEntities() []domain.AggregateRoot {
	var entities []domain.AggregateRoot
	for _, tracked := range u.trackedEntities {
		if tracked.State == EntityStateDirty {
			entities = append(entities, tracked.Entity)
		}
	}
	return entities
}

// GetDeletedEntities 获取删除实体
func (u *BaseUnitOfWork) GetDeletedEntities() []domain.AggregateRoot {
	var entities []domain.AggregateRoot
	for _, tracked := range u.trackedEntities {
		if tracked.State == EntityStateDeleted {
			entities = append(entities, tracked.Entity)
		}
	}
	return entities
}

// Clear 清空跟踪的实体
func (u *BaseUnitOfWork) Clear() {
	u.trackedEntities = make(map[string]*TrackedEntity)
}