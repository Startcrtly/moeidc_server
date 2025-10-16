package persistence

import (
	"context"
	"database/sql"
	"time"

	"moeserver/shared/domain"
)

// Database 数据库接口
type Database interface {
	// Connect 连接管理
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error
	IsConnected() bool

	// BeginTx 事务管理
	BeginTx(ctx context.Context) (Transaction, error)
	WithTransaction(ctx context.Context, fn func(tx Transaction) error) error

	// Exec 查询执行
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row

	// Stats 统计信息
	Stats() sql.DBStats
}

// Transaction 事务接口
type Transaction interface {
	Commit() error
	Rollback() error
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row
}

// QueryBuilder 查询构建器接口
type QueryBuilder interface {
	Select(columns ...string) QueryBuilder
	From(table string) QueryBuilder
	Where(condition string, args ...any) QueryBuilder
	Join(table, condition string) QueryBuilder
	LeftJoin(table, condition string) QueryBuilder
	OrderBy(column string, direction ...string) QueryBuilder
	Limit(limit int) QueryBuilder
	Offset(offset int) QueryBuilder
	GroupBy(columns ...string) QueryBuilder
	Having(condition string, args ...any) QueryBuilder
	Build() (string, []any)
	Count() QueryBuilder
}

// Repository 仓储接口
type Repository[T domain.AggregateRoot] interface {
	// 基础CRUD操作
	Save(ctx context.Context, aggregate T) error
	FindByID(ctx context.Context, id string) (T, error)
	Delete(ctx context.Context, id string) error
	FindAll(ctx context.Context) ([]T, error)
	Count(ctx context.Context) (int64, error)
	Exists(ctx context.Context, id string) (bool, error)

	// 规约模式支持
	FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error)
	CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error)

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

// TransactionManager 事务管理器接口
type TransactionManager interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	WithUnitOfWork(ctx context.Context, fn func(ctx context.Context, uow UnitOfWork) error) error
}

// ConnectionPool 连接池接口
type ConnectionPool interface {
	Get(ctx context.Context) (Connection, error)
	Put(conn Connection) error
	Close() error
	Stats() PoolStats
}

// Connection 数据库连接接口
type Connection interface {
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row
	Close() error
	IsValid() bool
}

// PoolStats 连接池统计信息
type PoolStats struct {
	OpenConnections   int           `json:"open_connections"`
	InUse             int           `json:"in_use"`
	Idle              int           `json:"idle"`
	WaitCount         int64         `json:"wait_count"`
	WaitDuration      time.Duration `json:"wait_duration"`
	MaxIdleClosed     int64         `json:"max_idle_closed"`
	MaxLifetimeClosed int64         `json:"max_lifetime_closed"`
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
