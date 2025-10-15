package persistence

import (
	"context"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
)

// Migration 迁移接口
type Migration interface {
	ID() string
	Description() string
	Up(db *gorm.DB) error
	Down(db *gorm.DB) error
}

// MigrationRecord 迁移记录
type MigrationRecord struct {
	ID          string    `gorm:"primaryKey;column:id"`
	Description string    `gorm:"column:description"`
	AppliedAt   time.Time `gorm:"column:applied_at"`
	Version     int       `gorm:"column:version"`
}

// TableName 表名
func (MigrationRecord) TableName() string {
	return "schema_migrations"
}

// MigrationManager 迁移管理器
type MigrationManager struct {
	db         *gorm.DB
	migrations []Migration
}

// NewMigrationManager 创建迁移管理器
func NewMigrationManager(db *gorm.DB) *MigrationManager {
	return &MigrationManager{
		db:         db,
		migrations: make([]Migration, 0),
	}
}

// AddMigration 添加迁移
func (mm *MigrationManager) AddMigration(migration Migration) {
	mm.migrations = append(mm.migrations, migration)
}

// Initialize 初始化迁移表
func (mm *MigrationManager) Initialize(ctx context.Context) error {
	// 创建迁移记录表
	if err := mm.db.WithContext(ctx).AutoMigrate(&MigrationRecord{}); err != nil {
		return fmt.Errorf("failed to create migration table: %w", err)
	}

	return nil
}

// Migrate 执行迁移
func (mm *MigrationManager) Migrate(ctx context.Context) error {
	if err := mm.Initialize(ctx); err != nil {
		return err
	}

	// 获取已应用的迁移
	appliedMigrations, err := mm.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// 按ID排序迁移
	sort.Slice(mm.migrations, func(i, j int) bool {
		return mm.migrations[i].ID() < mm.migrations[j].ID()
	})

	// 执行未应用的迁移
	for _, migration := range mm.migrations {
		if _, applied := appliedMigrations[migration.ID()]; !applied {
			if err := mm.applyMigration(ctx, migration); err != nil {
				return fmt.Errorf("failed to apply migration %s: %w", migration.ID(), err)
			}
		}
	}

	return nil
}

// applyMigration 应用迁移
func (mm *MigrationManager) applyMigration(ctx context.Context, migration Migration) error {
	// 在事务中执行迁移
	return mm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 执行迁移
		if err := migration.Up(tx); err != nil {
			return fmt.Errorf("migration up failed: %w", err)
		}

		// 记录迁移
		record := MigrationRecord{
			ID:          migration.ID(),
			Description: migration.Description(),
			AppliedAt:   time.Now(),
			Version:     1,
		}

		if err := tx.Create(&record).Error; err != nil {
			return fmt.Errorf("failed to record migration: %w", err)
		}

		return nil
	})
}

// getAppliedMigrations 获取已应用的迁移
func (mm *MigrationManager) getAppliedMigrations(ctx context.Context) (map[string]MigrationRecord, error) {
	var records []MigrationRecord
	if err := mm.db.WithContext(ctx).Find(&records).Error; err != nil {
		return nil, err
	}

	appliedMigrations := make(map[string]MigrationRecord)
	for _, record := range records {
		appliedMigrations[record.ID] = record
	}

	return appliedMigrations, nil
}

// BaseMigration 基础迁移实现
type BaseMigration struct {
	id          string
	description string
}

// NewBaseMigration 创建基础迁移
func NewBaseMigration(id, description string) *BaseMigration {
	return &BaseMigration{
		id:          id,
		description: description,
	}
}

// ID 返回迁移ID
func (bm *BaseMigration) ID() string {
	return bm.id
}

// Description 返回迁移描述
func (bm *BaseMigration) Description() string {
	return bm.description
}

// Up 默认上迁移实现（需要子类重写）
func (bm *BaseMigration) Up(db *gorm.DB) error {
	return fmt.Errorf("up method not implemented for migration %s", bm.id)
}

// Down 默认下迁移实现（需要子类重写）
func (bm *BaseMigration) Down(db *gorm.DB) error {
	return fmt.Errorf("down method not implemented for migration %s", bm.id)
}
