package migration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// DragonflyMigration DragonflyDB迁移接口
type DragonflyMigration interface {
	ID() string
	Description() string
	Context() string
	Up(ctx context.Context, client *redis.Client) error
	Down(ctx context.Context, client *redis.Client) error
}

// DragonflyMigrationManager DragonflyDB迁移管理器
type DragonflyMigrationManager struct {
	client     *redis.Client
	migrations []DragonflyMigration
	keyPrefix  string
}

// NewDragonflyMigrationManager 创建DragonflyDB迁移管理器
func NewDragonflyMigrationManager(client *redis.Client) *DragonflyMigrationManager {
	return &DragonflyMigrationManager{
		client:     client,
		migrations: make([]DragonflyMigration, 0),
		keyPrefix:  "migration:dragonfly",
	}
}

// AddMigration 添加迁移
func (m *DragonflyMigrationManager) AddMigration(migration DragonflyMigration) {
	m.migrations = append(m.migrations, migration)
}

// Initialize 初始化迁移系统
func (m *DragonflyMigrationManager) Initialize(ctx context.Context) error {
	// 检查连接
	if err := m.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to connect to DragonflyDB: %w", err)
	}

	// 创建迁移记录键
	migrationKey := fmt.Sprintf("%s:applied", m.keyPrefix)
	exists, err := m.client.Exists(ctx, migrationKey).Result()
	if err != nil {
		return fmt.Errorf("failed to check migration key existence: %w", err)
	}

	if exists == 0 {
		// 初始化迁移记录集合
		if err := m.client.SAdd(ctx, migrationKey, "initialized").Err(); err != nil {
			return fmt.Errorf("failed to initialize migration tracking: %w", err)
		}
		// 移除初始化标记
		if err := m.client.SRem(ctx, migrationKey, "initialized").Err(); err != nil {
			return fmt.Errorf("failed to clean initialization marker: %w", err)
		}
	}

	return nil
}

// Migrate 执行所有待执行的迁移
func (m *DragonflyMigrationManager) Migrate(ctx context.Context) error {
	if err := m.Initialize(ctx); err != nil {
		return err
	}

	appliedMigrations, err := m.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	for _, migration := range m.migrations {
		if !appliedMigrations[migration.ID()] {
			if err := m.applyMigration(ctx, migration); err != nil {
				return fmt.Errorf("failed to apply migration %s: %w", migration.ID(), err)
			}
		}
	}

	return nil
}

// MigrateContext 执行指定上下文的迁移
func (m *DragonflyMigrationManager) MigrateContext(ctx context.Context, contextName string) error {
	if err := m.Initialize(ctx); err != nil {
		return err
	}

	appliedMigrations, err := m.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	for _, migration := range m.migrations {
		if migration.Context() == contextName && !appliedMigrations[migration.ID()] {
			if err := m.applyMigration(ctx, migration); err != nil {
				return fmt.Errorf("failed to apply migration %s: %w", migration.ID(), err)
			}
		}
	}

	return nil
}

// applyMigration 应用迁移
func (m *DragonflyMigrationManager) applyMigration(ctx context.Context, migration DragonflyMigration) error {
	// 使用事务确保原子性
	pipe := m.client.TxPipeline()

	// 执行迁移
	if err := migration.Up(ctx, m.client); err != nil {
		return fmt.Errorf("migration up failed: %w", err)
	}

	// 记录迁移
	migrationKey := fmt.Sprintf("%s:applied", m.keyPrefix)
	pipe.SAdd(ctx, migrationKey, migration.ID())

	// 记录迁移详情
	detailKey := fmt.Sprintf("%s:details:%s", m.keyPrefix, migration.ID())
	pipe.HSet(ctx, detailKey, map[string]interface{}{
		"id":          migration.ID(),
		"description": migration.Description(),
		"context":     migration.Context(),
		"applied_at":  time.Now().Unix(),
	})

	// 执行事务
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	fmt.Printf("Applied DragonflyDB migration: %s - %s\n", migration.ID(), migration.Description())
	return nil
}

// getAppliedMigrations 获取已应用的迁移
func (m *DragonflyMigrationManager) getAppliedMigrations(ctx context.Context) (map[string]bool, error) {
	migrationKey := fmt.Sprintf("%s:applied", m.keyPrefix)
	members, err := m.client.SMembers(ctx, migrationKey).Result()
	if err != nil {
		return nil, err
	}

	appliedMigrations := make(map[string]bool)
	for _, member := range members {
		appliedMigrations[member] = true
	}

	return appliedMigrations, nil
}

// GetPendingMigrations 获取待执行的迁移
func (m *DragonflyMigrationManager) GetPendingMigrations(ctx context.Context) ([]DragonflyMigration, error) {
	appliedMigrations, err := m.getAppliedMigrations(ctx)
	if err != nil {
		return nil, err
	}

	var pendingMigrations []DragonflyMigration
	for _, migration := range m.migrations {
		if !appliedMigrations[migration.ID()] {
			pendingMigrations = append(pendingMigrations, migration)
		}
	}

	return pendingMigrations, nil
}

// GetMigrationStatus 获取迁移状态
func (m *DragonflyMigrationManager) GetMigrationStatus(ctx context.Context) (map[string]interface{}, error) {
	appliedMigrations, err := m.getAppliedMigrations(ctx)
	if err != nil {
		return nil, err
	}

	pendingMigrations, err := m.GetPendingMigrations(ctx)
	if err != nil {
		return nil, err
	}

	status := map[string]interface{}{
		"total_migrations":   len(m.migrations),
		"applied_count":      len(appliedMigrations),
		"pending_count":      len(pendingMigrations),
		"pending_migrations": make([]string, 0),
	}

	// 获取待执行迁移列表
	pendingList := make([]string, 0, len(pendingMigrations))
	for _, migration := range pendingMigrations {
		pendingList = append(pendingList, fmt.Sprintf("%s: %s", migration.ID(), migration.Description()))
	}
	status["pending_migrations"] = pendingList

	return status, nil
}

// ValidateCache 验证缓存结构
func (m *DragonflyMigrationManager) ValidateCache(ctx context.Context) error {
	// 检查关键的键模式是否存在相关配置
	keyPatterns := []string{
		"auth:*",
		"user:*",
		"rbac:*",
		"index:*",
		"stats:*",
	}

	for _, pattern := range keyPatterns {
		keys, err := m.client.Keys(ctx, pattern).Result()
		if err != nil {
			return fmt.Errorf("failed to check key pattern %s: %w", pattern, err)
		}
		fmt.Printf("Key pattern %s: %d keys found\n", pattern, len(keys))
	}

	return nil
}

// BaseDragonflyMigration 基础DragonflyDB迁移实现
type BaseDragonflyMigration struct {
	id          string
	description string
	context     string
}

// NewBaseDragonflyMigration 创建基础DragonflyDB迁移
func NewBaseDragonflyMigration(id, description, context string) *BaseDragonflyMigration {
	return &BaseDragonflyMigration{
		id:          id,
		description: description,
		context:     context,
	}
}

// ID 返回迁移ID
func (m *BaseDragonflyMigration) ID() string {
	return m.id
}

// Description 返回迁移描述
func (m *BaseDragonflyMigration) Description() string {
	return m.description
}

// Context 返回迁移上下文
func (m *BaseDragonflyMigration) Context() string {
	return m.context
}

// Up 默认上迁移实现（需要子类重写）
func (m *BaseDragonflyMigration) Up(ctx context.Context, client *redis.Client) error {
	return fmt.Errorf("up method not implemented for migration %s", m.id)
}

// Down 默认下迁移实现（需要子类重写）
func (m *BaseDragonflyMigration) Down(ctx context.Context, client *redis.Client) error {
	return fmt.Errorf("down method not implemented for migration %s", m.id)
}