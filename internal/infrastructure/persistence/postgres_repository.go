package persistence

import (
	"context"
	"fmt"

	"moeserver/internal/domain"
)

// PostgreSQLRepository PostgreSQL仓储实现
type PostgreSQLRepository[T domain.AggregateRoot] struct {
	*BaseRepository[T]
	connection DatabaseConnection
	tableName  string
}

// NewPostgreSQLRepository 创建PostgreSQL仓储
func NewPostgreSQLRepository[T domain.AggregateRoot](connection DatabaseConnection, uow UnitOfWork, tableName string) *PostgreSQLRepository[T] {
	return &PostgreSQLRepository[T]{
		BaseRepository: NewBaseRepository[T](uow),
		connection:     connection,
		tableName:      tableName,
	}
}

// Save 保存到PostgreSQL
func (r *PostgreSQLRepository[T]) Save(ctx context.Context, aggregate T) error {
	if err := r.BaseRepository.Save(ctx, aggregate); err != nil {
		return err
	}

	// 检查是否为新实体
	if aggregate.IsTransient() {
		return r.insert(ctx, aggregate)
	} else {
		return r.update(ctx, aggregate)
	}
}

// FindByID 从PostgreSQL查找
func (r *PostgreSQLRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	query := fmt.Sprintf("SELECT * FROM %s WHERE id = $1 AND deleted = false", r.tableName)
	row := r.connection.QueryRow(ctx, query, id)

	entity, err := r.scanRow(row)
	if err != nil {
		return zero, fmt.Errorf("entity with id '%s' not found: %w", id, err)
	}

	return entity, nil
}

// FindAll 查找所有
func (r *PostgreSQLRepository[T]) FindAll(ctx context.Context) ([]T, error) {
	query := fmt.Sprintf("SELECT * FROM %s WHERE deleted = false", r.tableName)
	rows, err := r.connection.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query all entities: %w", err)
	}
	defer rows.Close()

	return r.scanRows(rows)
}

// FindBySpecification 根据规格查找
func (r *PostgreSQLRepository[T]) FindBySpecification(ctx context.Context, spec domain.Specification[T]) ([]T, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	whereClause, args := spec.ToSQLWhere()
	if whereClause == "" {
		return r.FindAll(ctx)
	}

	query := fmt.Sprintf("SELECT * FROM %s WHERE deleted = false AND %s", r.tableName, whereClause)
	rows, err := r.connection.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query entities by specification: %w", err)
	}
	defer rows.Close()

	return r.scanRows(rows)
}

// Count 统计数量
func (r *PostgreSQLRepository[T]) Count(ctx context.Context) (int64, error) {
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE deleted = false", r.tableName)
	row := r.connection.QueryRow(ctx, query)

	var count int64
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count entities: %w", err)
	}

	return count, nil
}

// CountBySpecification 根据规格统计
func (r *PostgreSQLRepository[T]) CountBySpecification(ctx context.Context, spec domain.Specification[T]) (int64, error) {
	if spec == nil {
		return r.Count(ctx)
	}

	whereClause, args := spec.ToSQLWhere()
	if whereClause == "" {
		return r.Count(ctx)
	}

	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE deleted = false AND %s", r.tableName, whereClause)
	row := r.connection.QueryRow(ctx, query, args...)

	var count int64
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count entities by specification: %w", err)
	}

	return count, nil
}

// Delete 软删除
func (r *PostgreSQLRepository[T]) Delete(ctx context.Context, id string) error {
	if err := r.BaseRepository.Delete(ctx, id); err != nil {
		return err
	}

	query := fmt.Sprintf("UPDATE %s SET deleted = true, updated_at = NOW() WHERE id = $1", r.tableName)
	_, err := r.connection.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete entity: %w", err)
	}

	return nil
}

// insert 插入新实体
func (r *PostgreSQLRepository[T]) insert(ctx context.Context, aggregate T) error {
	// 这里应该根据实体结构生成INSERT语句
	// 为了简化，这里使用占位符实现
	query := fmt.Sprintf("INSERT INTO %s (id, created_at, updated_at, deleted) VALUES ($1, NOW(), NOW(), $2)", r.tableName)
	_, err := r.connection.Exec(ctx, query,
		aggregate.ID(),
		aggregate.IsDeleted())

	if err != nil {
		return fmt.Errorf("failed to insert entity: %w", err)
	}

	return nil
}

// update 更新实体
func (r *PostgreSQLRepository[T]) update(ctx context.Context, aggregate T) error {
	// 这里应该根据实体结构生成UPDATE语句
	// 为了简化，这里使用占位符实现
	query := fmt.Sprintf("UPDATE %s SET updated_at = NOW() WHERE id = $1", r.tableName)
	_, err := r.connection.Exec(ctx, query, aggregate.ID())

	if err != nil {
		return fmt.Errorf("failed to update entity: %w", err)
	}

	return nil
}

// scanRow 扫描单行数据
func (r *PostgreSQLRepository[T]) scanRow(row Row) (T, error) {
	var zero T
	// 这里应该根据实体结构进行扫描
	// 为了简化，这里返回零值
	return zero, fmt.Errorf("scanRow not implemented")
}

// scanRows 扫描多行数据
func (r *PostgreSQLRepository[T]) scanRows(rows Rows) ([]T, error) {
	var results []T

	for rows.Next() {
		// 这里应该扫描每一行数据
		// 为了简化，这里跳过实际扫描
		var zero T
		results = append(results, zero)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error scanning rows: %w", err)
	}

	return results, nil
}
