package infrastructure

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

// Cache 缓存接口
type Cache interface {
	Get(ctx context.Context, key string) (any, error)
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	Clear(ctx context.Context) error
	Keys(ctx context.Context, pattern string) ([]string, error)
}

// TransactionManager 事务管理器接口
type TransactionManager interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	WithUnitOfWork(ctx context.Context, fn func(ctx context.Context, uow UnitOfWork) error) error
}
