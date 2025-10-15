package persistence

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/domain"
)

// TimescaleDBRepository TimescaleDB仓储实现（基于PostgreSQL扩展）
type TimescaleDBRepository[T domain.AggregateRoot] struct {
	*PostgreSQLRepository[T]
	timeColumn string // 时间列名，用于分区
}

// NewTimescaleDBRepository 创建TimescaleDB仓储
func NewTimescaleDBRepository[T domain.AggregateRoot](connection DatabaseConnection, uow UnitOfWork, tableName, timeColumn string) *TimescaleDBRepository[T] {
	return &TimescaleDBRepository[T]{
		PostgreSQLRepository: NewPostgreSQLRepository[T](connection, uow, tableName),
		timeColumn:           timeColumn,
	}
}

// CreateHypertable 创建超表（时序表）
func (r *TimescaleDBRepository[T]) CreateHypertable(ctx context.Context, chunkTimeInterval string) error {
	query := fmt.Sprintf("SELECT create_hypertable('%s', '%s', chunk_time_interval => INTERVAL '%s')",
		r.tableName, r.timeColumn, chunkTimeInterval)

	_, err := r.connection.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to create hypertable: %w", err)
	}

	return nil
}

// FindByTimeRange 根据时间范围查找
func (r *TimescaleDBRepository[T]) FindByTimeRange(ctx context.Context, startTime, endTime time.Time) ([]T, error) {
	query := fmt.Sprintf("SELECT * FROM %s WHERE %s >= $1 AND %s <= $2 AND deleted = false ORDER BY %s",
		r.tableName, r.timeColumn, r.timeColumn, r.timeColumn)

	rows, err := r.connection.Query(ctx, query, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to query by time range: %w", err)
	}
	defer rows.Close()

	return r.scanRows(rows)
}

// FindLatest 查找最新的N条记录
func (r *TimescaleDBRepository[T]) FindLatest(ctx context.Context, limit int) ([]T, error) {
	query := fmt.Sprintf("SELECT * FROM %s WHERE deleted = false ORDER BY %s DESC LIMIT $1",
		r.tableName, r.timeColumn)

	rows, err := r.connection.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query latest records: %w", err)
	}
	defer rows.Close()

	return r.scanRows(rows)
}

// FindByTimeRangeAndSpecification 根据时间范围和规格查找
func (r *TimescaleDBRepository[T]) FindByTimeRangeAndSpecification(ctx context.Context, startTime, endTime time.Time, spec domain.Specification[T]) ([]T, error) {
	whereClause, args := spec.ToSQLWhere()

	var query string
	var queryArgs []interface{}

	if whereClause == "" {
		query = fmt.Sprintf("SELECT * FROM %s WHERE %s >= $1 AND %s <= $2 AND deleted = false ORDER BY %s",
			r.tableName, r.timeColumn, r.timeColumn, r.timeColumn)
		queryArgs = []interface{}{startTime, endTime}
	} else {
		query = fmt.Sprintf("SELECT * FROM %s WHERE %s >= $1 AND %s <= $2 AND deleted = false AND %s ORDER BY %s",
			r.tableName, r.timeColumn, r.timeColumn, whereClause, r.timeColumn)
		queryArgs = append([]interface{}{startTime, endTime}, args...)
	}

	rows, err := r.connection.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to query by time range and specification: %w", err)
	}
	defer rows.Close()

	return r.scanRows(rows)
}

// CountByTimeRange 根据时间范围统计
func (r *TimescaleDBRepository[T]) CountByTimeRange(ctx context.Context, startTime, endTime time.Time) (int64, error) {
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s >= $1 AND %s <= $2 AND deleted = false",
		r.tableName, r.timeColumn, r.timeColumn)

	row := r.connection.QueryRow(ctx, query, startTime, endTime)

	var count int64
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count by time range: %w", err)
	}

	return count, nil
}

// GetTimeSeriesStats 获取时序统计信息
func (r *TimescaleDBRepository[T]) GetTimeSeriesStats(ctx context.Context, startTime, endTime time.Time, interval string) ([]TimeSeriesPoint, error) {
	query := fmt.Sprintf(`
		SELECT time_bucket('%s', %s) as bucket, COUNT(*) as count
		FROM %s 
		WHERE %s >= $1 AND %s <= $2 AND deleted = false
		GROUP BY bucket 
		ORDER BY bucket`,
		interval, r.timeColumn, r.tableName, r.timeColumn, r.timeColumn)

	rows, err := r.connection.Query(ctx, query, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get time series stats: %w", err)
	}
	defer rows.Close()

	var points []TimeSeriesPoint
	for rows.Next() {
		var point TimeSeriesPoint
		if err := rows.Scan(&point.Time, &point.Count); err != nil {
			return nil, fmt.Errorf("failed to scan time series point: %w", err)
		}
		points = append(points, point)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading time series stats: %w", err)
	}

	return points, nil
}

// DeleteOldData 删除旧数据（数据保留策略）
func (r *TimescaleDBRepository[T]) DeleteOldData(ctx context.Context, olderThan time.Time) (int64, error) {
	query := fmt.Sprintf("DELETE FROM %s WHERE %s < $1", r.tableName, r.timeColumn)

	result, err := r.connection.Exec(ctx, query, olderThan)
	if err != nil {
		return 0, fmt.Errorf("failed to delete old data: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to get rows affected: %w", err)
	}

	return rowsAffected, nil
}

// AddRetentionPolicy 添加数据保留策略
func (r *TimescaleDBRepository[T]) AddRetentionPolicy(ctx context.Context, retentionInterval string) error {
	query := fmt.Sprintf("SELECT add_retention_policy('%s', INTERVAL '%s')", r.tableName, retentionInterval)

	_, err := r.connection.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to add retention policy: %w", err)
	}

	return nil
}

// RemoveRetentionPolicy 移除数据保留策略
func (r *TimescaleDBRepository[T]) RemoveRetentionPolicy(ctx context.Context) error {
	query := fmt.Sprintf("SELECT remove_retention_policy('%s')", r.tableName)

	_, err := r.connection.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to remove retention policy: %w", err)
	}

	return nil
}

// CreateContinuousAggregate 创建连续聚合视图
func (r *TimescaleDBRepository[T]) CreateContinuousAggregate(ctx context.Context, viewName, interval, query string) error {
	createQuery := fmt.Sprintf(`
		CREATE MATERIALIZED VIEW %s
		WITH (timescaledb.continuous) AS
		%s
		WITH NO DATA`, viewName, query)

	_, err := r.connection.Exec(ctx, createQuery)
	if err != nil {
		return fmt.Errorf("failed to create continuous aggregate: %w", err)
	}

	// 添加刷新策略
	refreshQuery := fmt.Sprintf("SELECT add_continuous_aggregate_policy('%s', start_offset => INTERVAL '1 month', end_offset => INTERVAL '1 hour', schedule_interval => INTERVAL '%s')",
		viewName, interval)

	_, err = r.connection.Exec(ctx, refreshQuery)
	if err != nil {
		return fmt.Errorf("failed to add refresh policy: %w", err)
	}

	return nil
}

// TimeSeriesPoint 时序数据点
type TimeSeriesPoint struct {
	Time  time.Time `json:"time"`
	Count int64     `json:"count"`
	Value float64   `json:"value,omitempty"`
}
