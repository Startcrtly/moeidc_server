package persistence

import (
	"context"
	"fmt"
	"sync"

	"moeserver/internal/domain"
)

// UnitOfWork 工作单元接口
type UnitOfWork interface {
	Begin(ctx context.Context) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
	IsActive() bool
	RegisterNew(entity domain.AggregateRoot)
	RegisterDirty(entity domain.AggregateRoot)
	RegisterDeleted(entity domain.AggregateRoot)
	RegisterClean(entity domain.AggregateRoot)
	GetNewEntities() []domain.AggregateRoot
	GetDirtyEntities() []domain.AggregateRoot
	GetDeletedEntities() []domain.AggregateRoot
	Clear()
}

// TransactionManager 事务管理器接口
type TransactionManager interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	WithUnitOfWork(ctx context.Context, fn func(ctx context.Context, uow UnitOfWork) error) error
}

// EntityState 实体状态
type EntityState int

const (
	EntityStateNew EntityState = iota
	EntityStateDirty
	EntityStateDeleted
	EntityStateClean
)

// TrackedEntity 被跟踪的实体
type TrackedEntity struct {
	Entity domain.AggregateRoot
	State  EntityState
}

// BaseUnitOfWork 工作单元基类
type BaseUnitOfWork struct {
	isActive        bool
	trackedEntities map[string]*TrackedEntity
	mutex           sync.RWMutex
}

// NewBaseUnitOfWork 创建新的基础工作单元
func NewBaseUnitOfWork() *BaseUnitOfWork {
	return &BaseUnitOfWork{
		isActive:        false,
		trackedEntities: make(map[string]*TrackedEntity),
		mutex:           sync.RWMutex{},
	}
}

// Begin 开始工作单元
func (u *BaseUnitOfWork) Begin(ctx context.Context) error {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	if u.isActive {
		// 如果已经激活，先回滚再重新开始
		u.isActive = false
		u.trackedEntities = make(map[string]*TrackedEntity)
	}

	u.isActive = true
	u.trackedEntities = make(map[string]*TrackedEntity)
	return nil
}

// Commit 提交工作单元
func (u *BaseUnitOfWork) Commit(ctx context.Context) error {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	if !u.isActive {
		return fmt.Errorf("unit of work is not active")
	}

	// 这里应该实现实际的提交逻辑
	// 在具体实现中，会遍历所有跟踪的实体并执行相应的数据库操作

	u.isActive = false
	u.trackedEntities = make(map[string]*TrackedEntity)
	return nil
}

// Rollback 回滚工作单元
func (u *BaseUnitOfWork) Rollback(ctx context.Context) error {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	if !u.isActive {
		return fmt.Errorf("unit of work is not active")
	}

	u.isActive = false
	u.trackedEntities = make(map[string]*TrackedEntity)
	return nil
}

// IsActive 检查工作单元是否活跃
func (u *BaseUnitOfWork) IsActive() bool {
	u.mutex.RLock()
	defer u.mutex.RUnlock()
	return u.isActive
}

// RegisterNew 注册新实体
func (u *BaseUnitOfWork) RegisterNew(entity domain.AggregateRoot) {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	u.trackedEntities[entity.ID()] = &TrackedEntity{
		Entity: entity,
		State:  EntityStateNew,
	}
}

// RegisterDirty 注册脏实体
func (u *BaseUnitOfWork) RegisterDirty(entity domain.AggregateRoot) {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	if tracked, exists := u.trackedEntities[entity.ID()]; exists {
		// 如果已经是新实体，保持新状态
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
	u.mutex.Lock()
	defer u.mutex.Unlock()

	if tracked, exists := u.trackedEntities[entity.ID()]; exists {
		// 如果是新实体，直接移除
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
	u.mutex.Lock()
	defer u.mutex.Unlock()

	u.trackedEntities[entity.ID()] = &TrackedEntity{
		Entity: entity,
		State:  EntityStateClean,
	}
}

// GetNewEntities 获取新实体
func (u *BaseUnitOfWork) GetNewEntities() []domain.AggregateRoot {
	u.mutex.RLock()
	defer u.mutex.RUnlock()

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
	u.mutex.RLock()
	defer u.mutex.RUnlock()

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
	u.mutex.RLock()
	defer u.mutex.RUnlock()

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
	u.mutex.Lock()
	defer u.mutex.Unlock()

	u.trackedEntities = make(map[string]*TrackedEntity)
}

// DefaultTransactionManager 默认事务管理器
type DefaultTransactionManager struct {
	uowFactory func() UnitOfWork
}

// NewDefaultTransactionManager 创建默认事务管理器
func NewDefaultTransactionManager(uowFactory func() UnitOfWork) *DefaultTransactionManager {
	return &DefaultTransactionManager{
		uowFactory: uowFactory,
	}
}

// WithTransaction 在事务中执行函数
func (tm *DefaultTransactionManager) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	// 这里应该实现实际的事务逻辑
	// 在具体实现中，会开始数据库事务，执行函数，然后提交或回滚
	return fn(ctx)
}

// WithUnitOfWork 在工作单元中执行函数
func (tm *DefaultTransactionManager) WithUnitOfWork(ctx context.Context, fn func(ctx context.Context, uow UnitOfWork) error) error {
	uow := tm.uowFactory()

	if err := uow.Begin(ctx); err != nil {
		return fmt.Errorf("failed to begin unit of work: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			uow.Rollback(ctx)
			panic(r)
		}
	}()

	if err := fn(ctx, uow); err != nil {
		if rollbackErr := uow.Rollback(ctx); rollbackErr != nil {
			return fmt.Errorf("failed to rollback unit of work: %w (original error: %v)", rollbackErr, err)
		}
		return err
	}

	if err := uow.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit unit of work: %w", err)
	}

	return nil
}
