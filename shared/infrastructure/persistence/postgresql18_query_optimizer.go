package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// PostgreSQL18QueryOptimizer provides PostgreSQL 18 specific query optimizations
type PostgreSQL18QueryOptimizer struct {
	db       *gorm.DB
	sqlDB    *sql.DB
	config   *PostgreSQL18Config
	analyzer *IndexAnalyzer
}

// IndexAnalyzer analyzes existing indexes for skip scan optimization opportunities
type IndexAnalyzer struct {
	db *sql.DB
}

// IndexInfo represents information about a database index
type IndexInfo struct {
	SchemaName  string   `json:"schema_name"`
	TableName   string   `json:"table_name"`
	IndexName   string   `json:"index_name"`
	Columns     []string `json:"columns"`
	IsUnique    bool     `json:"is_unique"`
	IsPrimary   bool     `json:"is_primary"`
	IndexType   string   `json:"index_type"`
	CanSkipScan bool     `json:"can_skip_scan"`
}

// SkipScanCandidate represents a multicolumn index that can benefit from skip scan
type SkipScanCandidate struct {
	IndexInfo     *IndexInfo `json:"index_info"`
	MissingPrefix []string   `json:"missing_prefix"`
	QueryPattern  string     `json:"query_pattern"`
	Benefit       string     `json:"benefit"`
}

// NewPostgreSQL18QueryOptimizer creates a new PostgreSQL 18 query optimizer
func NewPostgreSQL18QueryOptimizer(db *gorm.DB, config *PostgreSQL18Config) (*PostgreSQL18QueryOptimizer, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	analyzer := &IndexAnalyzer{db: sqlDB}

	return &PostgreSQL18QueryOptimizer{
		db:       db,
		sqlDB:    sqlDB,
		config:   config,
		analyzer: analyzer,
	}, nil
}

// AnalyzeSkipScanOpportunities identifies existing B-tree indexes that can benefit from skip scan
func (o *PostgreSQL18QueryOptimizer) AnalyzeSkipScanOpportunities(ctx context.Context) ([]*SkipScanCandidate, error) {
	if !o.config.IsSkipScanEnabled() {
		return nil, fmt.Errorf("skip scan optimization is disabled in configuration")
	}

	// Get all multicolumn B-tree indexes
	indexes, err := o.analyzer.GetMultiColumnBTreeIndexes(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get multicolumn indexes: %w", err)
	}

	var candidates []*SkipScanCandidate
	for _, index := range indexes {
		if len(index.Columns) >= 2 {
			candidate := o.analyzeIndexForSkipScan(index)
			if candidate != nil {
				candidates = append(candidates, candidate)
			}
		}
	}

	return candidates, nil
}

// GetMultiColumnBTreeIndexes retrieves all multicolumn B-tree indexes from the database
func (a *IndexAnalyzer) GetMultiColumnBTreeIndexes(ctx context.Context) ([]*IndexInfo, error) {
	query := `
		SELECT 
			n.nspname as schema_name,
			t.relname as table_name,
			i.relname as index_name,
			array_agg(a.attname ORDER BY k.ordinality) as columns,
			ix.indisunique as is_unique,
			ix.indisprimary as is_primary,
			am.amname as index_type
		FROM pg_index ix
		JOIN pg_class i ON i.oid = ix.indexrelid
		JOIN pg_class t ON t.oid = ix.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_am am ON am.oid = i.relam
		JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY k(attnum, ordinality) ON true
		JOIN pg_attribute a ON a.attrelid = ix.indrelid AND a.attnum = k.attnum
		WHERE am.amname = 'btree'
		  AND n.nspname NOT IN ('information_schema', 'pg_catalog', 'pg_toast')
		  AND t.relkind = 'r'
		  AND array_length(ix.indkey, 1) > 1
		GROUP BY n.nspname, t.relname, i.relname, ix.indisunique, ix.indisprimary, am.amname
		ORDER BY n.nspname, t.relname, i.relname
	`

	rows, err := a.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query multicolumn indexes: %w", err)
	}
	defer rows.Close()

	var indexes []*IndexInfo
	for rows.Next() {
		var index IndexInfo
		var columnsArray string

		err := rows.Scan(
			&index.SchemaName,
			&index.TableName,
			&index.IndexName,
			&columnsArray,
			&index.IsUnique,
			&index.IsPrimary,
			&index.IndexType,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan index row: %w", err)
		}

		// Parse PostgreSQL array format {col1,col2,col3}
		columnsArray = strings.Trim(columnsArray, "{}")
		if columnsArray != "" {
			index.Columns = strings.Split(columnsArray, ",")
		}

		index.CanSkipScan = len(index.Columns) >= 2
		indexes = append(indexes, &index)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating index rows: %w", err)
	}

	return indexes, nil
}

// analyzeIndexForSkipScan analyzes an index to determine skip scan optimization potential
func (o *PostgreSQL18QueryOptimizer) analyzeIndexForSkipScan(index *IndexInfo) *SkipScanCandidate {
	if len(index.Columns) < 2 {
		return nil
	}

	// Identify common skip scan patterns based on existing indexes
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Analyze based on table and column patterns
	switch index.TableName {
	case "auth_sessions":
		candidate = o.analyzeAuthSessionsIndex(index)
	case "rbac_role_permissions":
		candidate = o.analyzeRBACRolePermissionsIndex(index)
	case "rbac_user_roles":
		candidate = o.analyzeRBACUserRolesIndex(index)
	case "users":
		candidate = o.analyzeUsersIndex(index)
	case "token_blacklist":
		candidate = o.analyzeTokenBlacklistIndex(index)
	default:
		candidate = o.analyzeGenericIndex(index)
	}

	// Only return candidates that have actual skip scan potential
	if candidate != nil && (len(candidate.MissingPrefix) > 0 || candidate.QueryPattern != "") {
		return candidate
	}

	return nil
}

// analyzeAuthSessionsIndex analyzes auth_sessions table indexes for skip scan opportunities
func (o *PostgreSQL18QueryOptimizer) analyzeAuthSessionsIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Check for user_id, is_active, expires_at pattern
	if len(index.Columns) >= 3 &&
		index.Columns[0] == "user_id" &&
		index.Columns[1] == "is_active" &&
		index.Columns[2] == "expires_at" {

		candidate.MissingPrefix = []string{"is_active"}
		candidate.QueryPattern = "SELECT * FROM auth_sessions WHERE user_id = ? AND expires_at > NOW()"
		candidate.Benefit = "Skip scan can optimize queries that filter by user_id and expires_at without specifying is_active"
	}

	return candidate
}

// analyzeRBACRolePermissionsIndex analyzes RBAC role permissions indexes
func (o *PostgreSQL18QueryOptimizer) analyzeRBACRolePermissionsIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Check for role_id, permission_id pattern
	if len(index.Columns) >= 2 &&
		index.Columns[0] == "role_id" &&
		index.Columns[1] == "permission_id" {

		candidate.QueryPattern = "SELECT * FROM rbac_role_permissions WHERE permission_id = ?"
		candidate.Benefit = "Skip scan can optimize permission lookup queries without specifying role_id"
	}

	return candidate
}

// analyzeRBACUserRolesIndex analyzes RBAC user roles indexes
func (o *PostgreSQL18QueryOptimizer) analyzeRBACUserRolesIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Check for user_id, role_id, expires_at pattern
	if len(index.Columns) >= 3 &&
		index.Columns[0] == "user_id" &&
		index.Columns[1] == "role_id" &&
		index.Columns[2] == "expires_at" {

		candidate.MissingPrefix = []string{"role_id"}
		candidate.QueryPattern = "SELECT * FROM rbac_user_roles WHERE user_id = ? AND expires_at > NOW()"
		candidate.Benefit = "Skip scan can optimize user role queries without specifying specific role_id"
	}

	return candidate
}

// analyzeUsersIndex analyzes users table indexes
func (o *PostgreSQL18QueryOptimizer) analyzeUsersIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Check for is_active, created_at pattern
	if len(index.Columns) >= 2 &&
		index.Columns[0] == "is_active" &&
		index.Columns[1] == "created_at" {

		candidate.MissingPrefix = []string{"is_active"}
		candidate.QueryPattern = "SELECT * FROM users WHERE created_at > ? ORDER BY created_at"
		candidate.Benefit = "Skip scan can optimize time-based user queries without filtering by is_active"
	}

	return candidate
}

// analyzeTokenBlacklistIndex analyzes token blacklist indexes
func (o *PostgreSQL18QueryOptimizer) analyzeTokenBlacklistIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Check for token_hash, expires_at pattern
	if len(index.Columns) >= 2 &&
		index.Columns[0] == "token_hash" &&
		index.Columns[1] == "expires_at" {

		candidate.QueryPattern = "SELECT * FROM token_blacklist WHERE expires_at > NOW()"
		candidate.Benefit = "Skip scan can optimize cleanup queries without specifying token_hash"
	}

	return candidate
}

// analyzeGenericIndex provides generic skip scan analysis
func (o *PostgreSQL18QueryOptimizer) analyzeGenericIndex(index *IndexInfo) *SkipScanCandidate {
	candidate := &SkipScanCandidate{
		IndexInfo: index,
	}

	// Generic pattern: if index has timestamp columns, suggest skip scan for time-based queries
	for i, col := range index.Columns {
		if strings.Contains(strings.ToLower(col), "time") ||
			strings.Contains(strings.ToLower(col), "date") ||
			strings.HasSuffix(strings.ToLower(col), "_at") {

			if i > 0 {
				candidate.MissingPrefix = index.Columns[:i]
				candidate.QueryPattern = fmt.Sprintf("SELECT * FROM %s WHERE %s > ?", index.TableName, col)
				candidate.Benefit = fmt.Sprintf("Skip scan can optimize time-based queries on %s without specifying %s",
					index.TableName, strings.Join(candidate.MissingPrefix, ", "))
				break
			}
		}
	}

	return candidate
}

// OptimizeORConditions 优化OR条件查询以使用跳跃扫描索引
func (o *PostgreSQL18QueryOptimizer) OptimizeORConditions(ctx context.Context, tableName string, conditions []string) (string, error) {
	if !o.config.IsSkipScanEnabled() {
		return "", fmt.Errorf("跳跃扫描优化已禁用")
	}

	// 使用优化后的索引结构构建查询，PostgreSQL 18会自动应用跳跃扫描
	optimizedQuery := o.buildOptimizedORQuery(tableName, conditions)

	return optimizedQuery, nil
}

// buildOptimizedORQuery 构建可以使用跳跃扫描的优化OR查询
func (o *PostgreSQL18QueryOptimizer) buildOptimizedORQuery(tableName string, conditions []string) string {
	// PostgreSQL 18会自动对优化后的多列索引应用跳跃扫描
	// 我们只需要构建标准查询，数据库会处理优化

	var optimizedConditions []string
	for _, condition := range conditions {
		// 为可能受益于跳跃扫描的条件添加提示
		if o.canUseSkipScanForCondition(condition) {
			optimizedConditions = append(optimizedConditions, condition+" /* 跳跃扫描候选 */")
		} else {
			optimizedConditions = append(optimizedConditions, condition)
		}
	}

	return fmt.Sprintf("SELECT * FROM %s WHERE %s", tableName, strings.Join(optimizedConditions, " OR "))
}

// canUseSkipScanForCondition 判断条件是否可以受益于跳跃扫描
func (o *PostgreSQL18QueryOptimizer) canUseSkipScanForCondition(condition string) bool {
	// 简单启发式：如果条件包含对索引非首列的等值查询
	return strings.Contains(condition, "=") &&
		(strings.Contains(condition, "expires_at") ||
			strings.Contains(condition, "permission_id") ||
			strings.Contains(condition, "created_at"))
}

// EnableSkipScanForTable enables skip scan optimization for a specific table
func (o *PostgreSQL18QueryOptimizer) EnableSkipScanForTable(ctx context.Context, tableName string) error {
	if !o.config.IsSkipScanEnabled() {
		return fmt.Errorf("skip scan optimization is disabled in configuration")
	}

	// PostgreSQL 18 skip scan is enabled by default, but we can set table-specific parameters
	query := fmt.Sprintf("ALTER TABLE %s SET (enable_skip_scan = on)", tableName)

	_, err := o.sqlDB.ExecContext(ctx, query)
	if err != nil {
		// If the parameter doesn't exist, it's likely an older PostgreSQL version
		// or the feature is already enabled by default
		return fmt.Errorf("failed to enable skip scan for table %s: %w", tableName, err)
	}

	return nil
}

// GetSkipScanStatistics retrieves skip scan usage statistics
func (o *PostgreSQL18QueryOptimizer) GetSkipScanStatistics(ctx context.Context) (map[string]interface{}, error) {
	// Query pg_stat_user_indexes for skip scan statistics
	query := `
		SELECT 
			schemaname,
			tablename,
			indexname,
			idx_scan,
			idx_tup_read,
			idx_tup_fetch
		FROM pg_stat_user_indexes 
		WHERE idx_scan > 0
		ORDER BY idx_scan DESC
	`

	rows, err := o.sqlDB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get skip scan statistics: %w", err)
	}
	defer rows.Close()

	stats := make(map[string]interface{})
	var indexStats []map[string]interface{}

	for rows.Next() {
		var schemaName, tableName, indexName string
		var idxScan, idxTupRead, idxTupFetch int64

		err := rows.Scan(&schemaName, &tableName, &indexName, &idxScan, &idxTupRead, &idxTupFetch)
		if err != nil {
			return nil, fmt.Errorf("failed to scan statistics row: %w", err)
		}

		indexStat := map[string]interface{}{
			"schema_name":  schemaName,
			"table_name":   tableName,
			"index_name":   indexName,
			"scans":        idxScan,
			"tuples_read":  idxTupRead,
			"tuples_fetch": idxTupFetch,
			"efficiency":   float64(idxTupFetch) / float64(idxTupRead) * 100,
		}

		indexStats = append(indexStats, indexStat)
	}

	stats["index_statistics"] = indexStats
	stats["total_indexes"] = len(indexStats)
	stats["timestamp"] = time.Now()

	return stats, nil
}

// RecommendSkipScanIndexes recommends new indexes that would benefit from skip scan
func (o *PostgreSQL18QueryOptimizer) RecommendSkipScanIndexes(ctx context.Context) ([]string, error) {
	var recommendations []string

	// Analyze query patterns and recommend indexes
	// This is a simplified implementation - in production, you'd analyze actual query logs

	// Recommendation for auth_sessions table
	recommendations = append(recommendations,
		"CREATE INDEX CONCURRENTLY idx_auth_sessions_skip_scan ON auth_sessions(user_id, expires_at, is_active) WHERE expires_at > NOW()")

	// Recommendation for rbac_user_roles table
	recommendations = append(recommendations,
		"CREATE INDEX CONCURRENTLY idx_rbac_user_roles_skip_scan ON rbac_user_roles(user_id, expires_at, role_id) WHERE expires_at IS NULL OR expires_at > NOW()")

	// Recommendation for token_blacklist table
	recommendations = append(recommendations,
		"CREATE INDEX CONCURRENTLY idx_token_blacklist_skip_scan ON token_blacklist(expires_at, token_hash) WHERE expires_at > NOW()")

	return recommendations, nil
}
