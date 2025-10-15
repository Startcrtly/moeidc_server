package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// DatabaseConnection 数据库连接接口
type DatabaseConnection interface {
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) Row
	Exec(ctx context.Context, query string, args ...any) (Result, error)
	Begin(ctx context.Context) (Transaction, error)
	Close() error
	Ping(ctx context.Context) error
	Stats() ConnectionStats
}

// Transaction 事务接口
type Transaction interface {
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) Row
	Exec(ctx context.Context, query string, args ...any) (Result, error)
	Commit() error
	Rollback() error
}

// Rows 查询结果集接口
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
	Err() error
	Columns() ([]string, error)
}

// Row 单行查询结果接口
type Row interface {
	Scan(dest ...any) error
}

// Result 执行结果接口
type Result interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

// ConnectionStats 连接统计信息
type ConnectionStats struct {
	OpenConnections     int           `json:"open_connections"`
	InUse              int           `json:"in_use"`
	Idle               int           `json:"idle"`
	WaitCount          int64         `json:"wait_count"`
	WaitDuration       time.Duration `json:"wait_duration"`
	MaxIdleClosed      int64         `json:"max_idle_closed"`
	MaxIdleTimeClosed  int64         `json:"max_idle_time_closed"`
	MaxLifetimeClosed  int64         `json:"max_lifetime_closed"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver          string        `yaml:"driver" json:"driver"`
	Host            string        `yaml:"host" json:"host"`
	Port            int           `yaml:"port" json:"port"`
	Database        string        `yaml:"database" json:"database"`
	Username        string        `yaml:"username" json:"username"`
	Password        string        `yaml:"password" json:"password"`
	SSLMode         string        `yaml:"ssl_mode" json:"ssl_mode"`
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" json:"conn_max_idle_time"`
}

// GetDSN 获取数据源名称
func (c *DatabaseConfig) GetDSN() string {
	switch c.Driver {
	case "postgres":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			c.Host, c.Port, c.Username, c.Password, c.Database, c.SSLMode)
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			c.Username, c.Password, c.Host, c.Port, c.Database)
	default:
		return ""
	}
}

// DefaultDatabaseConnection 默认数据库连接实现
type DefaultDatabaseConnection struct {
	db     *sql.DB
	config *DatabaseConfig
}

// NewDefaultDatabaseConnection 创建默认数据库连接
func NewDefaultDatabaseConnection(config *DatabaseConfig) (*DefaultDatabaseConnection, error) {
	db, err := sql.Open(config.Driver, config.GetDSN())
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	
	// 设置连接池参数
	if config.MaxOpenConns > 0 {
		db.SetMaxOpenConns(config.MaxOpenConns)
	}
	if config.MaxIdleConns > 0 {
		db.SetMaxIdleConns(config.MaxIdleConns)
	}
	if config.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(config.ConnMaxLifetime)
	}
	if config.ConnMaxIdleTime > 0 {
		db.SetConnMaxIdleTime(config.ConnMaxIdleTime)
	}
	
	return &DefaultDatabaseConnection{
		db:     db,
		config: config,
	}, nil
}

// Query 执行查询
func (c *DefaultDatabaseConnection) Query(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := c.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &DefaultRows{rows: rows}, nil
}

// QueryRow 执行单行查询
func (c *DefaultDatabaseConnection) QueryRow(ctx context.Context, query string, args ...any) Row {
	row := c.db.QueryRowContext(ctx, query, args...)
	return &DefaultRow{row: row}
}

// Exec 执行命令
func (c *DefaultDatabaseConnection) Exec(ctx context.Context, query string, args ...any) (Result, error) {
	result, err := c.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &DefaultResult{result: result}, nil
}

// Begin 开始事务
func (c *DefaultDatabaseConnection) Begin(ctx context.Context) (Transaction, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &DefaultTransaction{tx: tx}, nil
}

// Close 关闭连接
func (c *DefaultDatabaseConnection) Close() error {
	return c.db.Close()
}

// Ping 测试连接
func (c *DefaultDatabaseConnection) Ping(ctx context.Context) error {
	return c.db.PingContext(ctx)
}

// Stats 获取连接统计
func (c *DefaultDatabaseConnection) Stats() ConnectionStats {
	stats := c.db.Stats()
	return ConnectionStats{
		OpenConnections:    stats.OpenConnections,
		InUse:             stats.InUse,
		Idle:              stats.Idle,
		WaitCount:         stats.WaitCount,
		WaitDuration:      stats.WaitDuration,
		MaxIdleClosed:     stats.MaxIdleClosed,
		MaxIdleTimeClosed: stats.MaxIdleTimeClosed,
		MaxLifetimeClosed: stats.MaxLifetimeClosed,
	}
}

// DefaultTransaction 默认事务实现
type DefaultTransaction struct {
	tx *sql.Tx
}

func (t *DefaultTransaction) Query(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := t.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &DefaultRows{rows: rows}, nil
}

func (t *DefaultTransaction) QueryRow(ctx context.Context, query string, args ...any) Row {
	row := t.tx.QueryRowContext(ctx, query, args...)
	return &DefaultRow{row: row}
}

func (t *DefaultTransaction) Exec(ctx context.Context, query string, args ...any) (Result, error) {
	result, err := t.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &DefaultResult{result: result}, nil
}

func (t *DefaultTransaction) Commit() error {
	return t.tx.Commit()
}

func (t *DefaultTransaction) Rollback() error {
	return t.tx.Rollback()
}

// DefaultRows 默认查询结果集实现
type DefaultRows struct {
	rows *sql.Rows
}

func (r *DefaultRows) Next() bool {
	return r.rows.Next()
}

func (r *DefaultRows) Scan(dest ...any) error {
	return r.rows.Scan(dest...)
}

func (r *DefaultRows) Close() error {
	return r.rows.Close()
}

func (r *DefaultRows) Err() error {
	return r.rows.Err()
}

func (r *DefaultRows) Columns() ([]string, error) {
	return r.rows.Columns()
}

// DefaultRow 默认单行查询结果实现
type DefaultRow struct {
	row *sql.Row
}

func (r *DefaultRow) Scan(dest ...any) error {
	return r.row.Scan(dest...)
}

// DefaultResult 默认执行结果实现
type DefaultResult struct {
	result sql.Result
}

func (r *DefaultResult) LastInsertId() (int64, error) {
	return r.result.LastInsertId()
}

func (r *DefaultResult) RowsAffected() (int64, error) {
	return r.result.RowsAffected()
}

// DatabaseUnitOfWork 数据库工作单元
type DatabaseUnitOfWork struct {
	*BaseUnitOfWork
	connection DatabaseConnection
	tx         Transaction
}

// NewDatabaseUnitOfWork 创建数据库工作单元
func NewDatabaseUnitOfWork(connection DatabaseConnection) *DatabaseUnitOfWork {
	return &DatabaseUnitOfWork{
		BaseUnitOfWork: NewBaseUnitOfWork(),
		connection:     connection,
	}
}

// Begin 开始数据库事务
func (u *DatabaseUnitOfWork) Begin(ctx context.Context) error {
	if err := u.BaseUnitOfWork.Begin(ctx); err != nil {
		return err
	}
	
	tx, err := u.connection.Begin(ctx)
	if err != nil {
		u.BaseUnitOfWork.Rollback(ctx)
		return fmt.Errorf("failed to begin database transaction: %w", err)
	}
	
	u.tx = tx
	return nil
}

// Commit 提交数据库事务
func (u *DatabaseUnitOfWork) Commit(ctx context.Context) error {
	if u.tx != nil {
		if err := u.tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit database transaction: %w", err)
		}
		u.tx = nil
	}
	
	return u.BaseUnitOfWork.Commit(ctx)
}

// Rollback 回滚数据库事务
func (u *DatabaseUnitOfWork) Rollback(ctx context.Context) error {
	if u.tx != nil {
		if err := u.tx.Rollback(); err != nil {
			return fmt.Errorf("failed to rollback database transaction: %w", err)
		}
		u.tx = nil
	}
	
	return u.BaseUnitOfWork.Rollback(ctx)
}

// GetTransaction 获取当前事务
func (u *DatabaseUnitOfWork) GetTransaction() Transaction {
	return u.tx
}

// GetConnection 获取数据库连接
func (u *DatabaseUnitOfWork) GetConnection() DatabaseConnection {
	return u.connection
}