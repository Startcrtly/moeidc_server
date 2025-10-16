package database

import (
	"context"
)

// Database 数据库接口
type Database interface {
	// 基础操作
	Ping() error
	Close() error
	Stats() any
	
	// 迁移相关
	AutoMigrate(models ...any) error
	HasTable(model any) bool
	CreateTable(model any) error
	DropTable(model any) error
	
	// 索引相关
	HasIndex(model any, indexName string) bool
	CreateIndex(model any, indexName string) error
	DropIndex(model any, indexName string) error
	
	// 原生SQL执行
	Exec(ctx context.Context, sql string, args ...any) error
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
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

// Migration 数据库迁移接口
type Migration interface {
	// Version 返回迁移版本
	Version() string
	
	// Description 返回迁移描述
	Description() string
	
	// Up 执行向上迁移
	Up(ctx context.Context, db Database) error
	
	// Down 执行向下迁移
	Down(ctx context.Context, db Database) error
	
	// Validate 验证迁移
	Validate(ctx context.Context) error
}

// MigrationManager 迁移管理器接口
type MigrationManager interface {
	// RegisterMigration 注册迁移
	RegisterMigration(migration Migration)
	
	// RunMigrations 运行所有迁移
	RunMigrations(ctx context.Context) error
	
	// RollbackMigration 回滚指定迁移
	RollbackMigration(ctx context.Context, version string) error
	
	// GetAppliedMigrations 获取已应用的迁移
	GetAppliedMigrations(ctx context.Context) ([]string, error)
	
	// GetPendingMigrations 获取待应用的迁移
	GetPendingMigrations(ctx context.Context) ([]Migration, error)
}