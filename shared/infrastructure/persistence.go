package infrastructure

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

// Migration 数据库迁移接口
type Migration interface {
	Version() string
	Description() string
	Up(ctx context.Context, db Database) error
	Down(ctx context.Context, db Database) error
}

// MigrationManager 迁移管理器接口
type MigrationManager interface {
	RegisterMigration(migration Migration)
	Migrate(ctx context.Context) error
	MigrateUp(ctx context.Context, steps int) error
	MigrateDown(ctx context.Context, steps int) error
	GetAppliedMigrations(ctx context.Context) ([]string, error)
	GetPendingMigrations(ctx context.Context) ([]Migration, error)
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

// BaseRepository 基础仓储实现
type BaseRepository[T domain.AggregateRoot] struct {
	db    Database
	table string
}

// NewBaseRepository 创建基础仓储
func NewBaseRepository[T domain.AggregateRoot](db Database, table string) *BaseRepository[T] {
	return &BaseRepository[T]{
		db:    db,
		table: table,
	}
}

// GetDatabase 获取数据库实例
func (r *BaseRepository[T]) GetDatabase() Database {
	return r.db
}

// GetTable 获取表名
func (r *BaseRepository[T]) GetTable() string {
	return r.table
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
	db              Database
	tx              Transaction
	isActive        bool
	trackedEntities map[string]*TrackedEntity
}

// NewBaseUnitOfWork 创建新的基础工作单元
func NewBaseUnitOfWork(db Database) *BaseUnitOfWork {
	return &BaseUnitOfWork{
		db:              db,
		isActive:        false,
		trackedEntities: make(map[string]*TrackedEntity),
	}
}

// Begin 开始工作单元
func (u *BaseUnitOfWork) Begin(ctx context.Context) error {
	if u.isActive {
		return domain.NewInvalidStateError("unit of work is already active")
	}

	tx, err := u.db.BeginTx(ctx)
	if err != nil {
		return err
	}

	u.tx = tx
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
		u.tx = nil
		u.trackedEntities = make(map[string]*TrackedEntity)
	}()

	return u.tx.Commit()
}

// Rollback 回滚工作单元
func (u *BaseUnitOfWork) Rollback(ctx context.Context) error {
	if !u.isActive {
		return domain.NewInvalidStateError("unit of work is not active")
	}

	defer func() {
		u.isActive = false
		u.tx = nil
		u.trackedEntities = make(map[string]*TrackedEntity)
	}()

	return u.tx.Rollback()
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