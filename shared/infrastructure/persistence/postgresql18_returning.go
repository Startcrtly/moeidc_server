package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ReturningResult represents the result of a RETURNING OLD/NEW query
type ReturningResult struct {
	OldValues    map[string]interface{} `json:"old_values"`
	NewValues    map[string]interface{} `json:"new_values"`
	RowsAffected int64                  `json:"rows_affected"`
	Operation    string                 `json:"operation"`
	TableName    string                 `json:"table_name"`
	Timestamp    time.Time              `json:"timestamp"`
}

// PostgreSQL18ReturningExecutor handles RETURNING OLD/NEW operations
type PostgreSQL18ReturningExecutor struct {
	db     *gorm.DB
	sqlDB  *sql.DB
	config *PostgreSQL18Config
}

// NewPostgreSQL18ReturningExecutor creates a new RETURNING executor
func NewPostgreSQL18ReturningExecutor(db *gorm.DB, config *PostgreSQL18Config) (*PostgreSQL18ReturningExecutor, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	return &PostgreSQL18ReturningExecutor{
		db:     db,
		sqlDB:  sqlDB,
		config: config,
	}, nil
}

// ExecuteInsertWithReturning executes INSERT with RETURNING NEW syntax
func (e *PostgreSQL18ReturningExecutor) ExecuteInsertWithReturning(ctx context.Context, tableName string, data map[string]interface{}, returningColumns []string) (*ReturningResult, error) {
	if !e.config.IsReturningOldNewEnabled() {
		return nil, fmt.Errorf("RETURNING OLD/NEW is disabled in configuration")
	}

	// Build INSERT query with RETURNING NEW
	columns := make([]string, 0, len(data))
	placeholders := make([]string, 0, len(data))
	values := make([]interface{}, 0, len(data))

	i := 1
	for col, val := range data {
		columns = append(columns, col)
		placeholders = append(placeholders, fmt.Sprintf("$%d", i))
		values = append(values, val)
		i++
	}

	returningClause := "NEW.*"
	if len(returningColumns) > 0 {
		returningClause = "NEW." + strings.Join(returningColumns, ", NEW.")
	}

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) RETURNING %s",
		tableName,
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
		returningClause,
	)

	rows, err := e.sqlDB.QueryContext(ctx, query, values...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute INSERT with RETURNING: %w", err)
	}
	defer rows.Close()

	result := &ReturningResult{
		OldValues:    nil, // INSERT doesn't have old values
		NewValues:    make(map[string]interface{}),
		RowsAffected: 0,
		Operation:    "INSERT",
		TableName:    tableName,
		Timestamp:    time.Now(),
	}

	// Get column names
	columnNames, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get column names: %w", err)
	}

	// Scan the returned values
	if rows.Next() {
		values := make([]interface{}, len(columnNames))
		valuePtrs := make([]interface{}, len(columnNames))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan returned values: %w", err)
		}

		for i, colName := range columnNames {
			result.NewValues[colName] = values[i]
		}
		result.RowsAffected = 1
	}

	return result, nil
}

// ExecuteUpdateWithReturning executes UPDATE with RETURNING OLD, NEW syntax
func (e *PostgreSQL18ReturningExecutor) ExecuteUpdateWithReturning(ctx context.Context, tableName string, updates map[string]interface{}, whereClause string, whereArgs []interface{}, returningColumns []string) (*ReturningResult, error) {
	if !e.config.IsReturningOldNewEnabled() {
		return nil, fmt.Errorf("RETURNING OLD/NEW is disabled in configuration")
	}

	// Build UPDATE query with RETURNING OLD, NEW
	setClauses := make([]string, 0, len(updates))
	values := make([]interface{}, 0, len(updates)+len(whereArgs))

	i := 1
	for col, val := range updates {
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", col, i))
		values = append(values, val)
		i++
	}

	// Add WHERE clause parameters
	values = append(values, whereArgs...)

	returningClause := "OLD.*, NEW.*"
	if len(returningColumns) > 0 {
		oldCols := make([]string, len(returningColumns))
		newCols := make([]string, len(returningColumns))
		for j, col := range returningColumns {
			oldCols[j] = "OLD." + col
			newCols[j] = "NEW." + col
		}
		returningClause = strings.Join(oldCols, ", ") + ", " + strings.Join(newCols, ", ")
	}

	query := fmt.Sprintf(
		"UPDATE %s SET %s WHERE %s RETURNING %s",
		tableName,
		strings.Join(setClauses, ", "),
		whereClause,
		returningClause,
	)

	rows, err := e.sqlDB.QueryContext(ctx, query, values...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute UPDATE with RETURNING: %w", err)
	}
	defer rows.Close()

	result := &ReturningResult{
		OldValues:    make(map[string]interface{}),
		NewValues:    make(map[string]interface{}),
		RowsAffected: 0,
		Operation:    "UPDATE",
		TableName:    tableName,
		Timestamp:    time.Now(),
	}

	// Get column names
	columnNames, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get column names: %w", err)
	}

	// Process returned rows
	rowCount := int64(0)
	for rows.Next() {
		values := make([]interface{}, len(columnNames))
		valuePtrs := make([]interface{}, len(columnNames))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan returned values: %w", err)
		}

		// Split columns into OLD and NEW
		halfLen := len(columnNames) / 2
		for i, colName := range columnNames {
			if i < halfLen {
				// OLD values
				result.OldValues[strings.TrimPrefix(colName, "old_")] = values[i]
			} else {
				// NEW values
				result.NewValues[strings.TrimPrefix(colName, "new_")] = values[i]
			}
		}
		rowCount++
	}

	result.RowsAffected = rowCount
	return result, nil
}

// ExecuteDeleteWithReturning executes DELETE with RETURNING OLD syntax
func (e *PostgreSQL18ReturningExecutor) ExecuteDeleteWithReturning(ctx context.Context, tableName string, whereClause string, whereArgs []interface{}, returningColumns []string) (*ReturningResult, error) {
	if !e.config.IsReturningOldNewEnabled() {
		return nil, fmt.Errorf("RETURNING OLD/NEW is disabled in configuration")
	}

	returningClause := "OLD.*"
	if len(returningColumns) > 0 {
		returningClause = "OLD." + strings.Join(returningColumns, ", OLD.")
	}

	query := fmt.Sprintf(
		"DELETE FROM %s WHERE %s RETURNING %s",
		tableName,
		whereClause,
		returningClause,
	)

	rows, err := e.sqlDB.QueryContext(ctx, query, whereArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute DELETE with RETURNING: %w", err)
	}
	defer rows.Close()

	result := &ReturningResult{
		OldValues:    make(map[string]interface{}),
		NewValues:    nil, // DELETE doesn't have new values
		RowsAffected: 0,
		Operation:    "DELETE",
		TableName:    tableName,
		Timestamp:    time.Now(),
	}

	// Get column names
	columnNames, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get column names: %w", err)
	}

	// Process returned rows
	rowCount := int64(0)
	for rows.Next() {
		values := make([]interface{}, len(columnNames))
		valuePtrs := make([]interface{}, len(columnNames))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan returned values: %w", err)
		}

		for i, colName := range columnNames {
			result.OldValues[colName] = values[i]
		}
		rowCount++
	}

	result.RowsAffected = rowCount
	return result, nil
}

// AuditLogger provides audit logging functionality using RETURNING OLD/NEW
type AuditLogger struct {
	executor *PostgreSQL18ReturningExecutor
	auditDB  *gorm.DB
}

// AuditEntry represents an audit log entry
type AuditEntry struct {
	ID          string                 `json:"id" gorm:"primaryKey;type:varchar(36)"`
	Table       string                 `json:"table_name" gorm:"column:table_name;type:varchar(100);not null"`
	Operation   string                 `json:"operation" gorm:"type:varchar(10);not null"`
	OldValues   map[string]interface{} `json:"old_values" gorm:"type:jsonb"`
	NewValues   map[string]interface{} `json:"new_values" gorm:"type:jsonb"`
	UserID      string                 `json:"user_id" gorm:"type:varchar(36)"`
	IPAddress   string                 `json:"ip_address" gorm:"type:varchar(45)"`
	UserAgent   string                 `json:"user_agent" gorm:"type:text"`
	Timestamp   time.Time              `json:"timestamp" gorm:"autoCreateTime"`
	ChangeCount int                    `json:"change_count" gorm:"default:0"`
}

// TableName specifies the table name for audit entries
func (AuditEntry) TableName() string {
	return "audit_log"
}

// NewAuditLogger creates a new audit logger
func NewAuditLogger(executor *PostgreSQL18ReturningExecutor, auditDB *gorm.DB) *AuditLogger {
	return &AuditLogger{
		executor: executor,
		auditDB:  auditDB,
	}
}

// LogInsert logs an INSERT operation with audit trail
func (a *AuditLogger) LogInsert(ctx context.Context, tableName string, data map[string]interface{}, userID, ipAddress, userAgent string) (*ReturningResult, error) {
	// Execute INSERT with RETURNING
	result, err := a.executor.ExecuteInsertWithReturning(ctx, tableName, data, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to execute INSERT with audit: %w", err)
	}

	// Create audit entry
	auditEntry := &AuditEntry{
		ID:          generateAuditID(),
		Table:       tableName,
		Operation:   "INSERT",
		OldValues:   nil,
		NewValues:   result.NewValues,
		UserID:      userID,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Timestamp:   time.Now(),
		ChangeCount: len(result.NewValues),
	}

	// Save audit entry
	if err := a.auditDB.WithContext(ctx).Create(auditEntry).Error; err != nil {
		// Log error but don't fail the operation
		fmt.Printf("Warning: failed to create audit entry: %v\n", err)
	}

	return result, nil
}

// LogUpdate logs an UPDATE operation with audit trail
func (a *AuditLogger) LogUpdate(ctx context.Context, tableName string, updates map[string]interface{}, whereClause string, whereArgs []interface{}, userID, ipAddress, userAgent string) (*ReturningResult, error) {
	// Execute UPDATE with RETURNING OLD, NEW
	result, err := a.executor.ExecuteUpdateWithReturning(ctx, tableName, updates, whereClause, whereArgs, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to execute UPDATE with audit: %w", err)
	}

	// Calculate actual changes
	changeCount := 0
	for key, newVal := range result.NewValues {
		if oldVal, exists := result.OldValues[key]; !exists || !reflect.DeepEqual(oldVal, newVal) {
			changeCount++
		}
	}

	// Create audit entry
	auditEntry := &AuditEntry{
		ID:          generateAuditID(),
		Table:       tableName,
		Operation:   "UPDATE",
		OldValues:   result.OldValues,
		NewValues:   result.NewValues,
		UserID:      userID,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Timestamp:   time.Now(),
		ChangeCount: changeCount,
	}

	// Save audit entry
	if err := a.auditDB.WithContext(ctx).Create(auditEntry).Error; err != nil {
		// Log error but don't fail the operation
		fmt.Printf("Warning: failed to create audit entry: %v\n", err)
	}

	return result, nil
}

// LogDelete logs a DELETE operation with audit trail
func (a *AuditLogger) LogDelete(ctx context.Context, tableName string, whereClause string, whereArgs []interface{}, userID, ipAddress, userAgent string) (*ReturningResult, error) {
	// Execute DELETE with RETURNING OLD
	result, err := a.executor.ExecuteDeleteWithReturning(ctx, tableName, whereClause, whereArgs, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to execute DELETE with audit: %w", err)
	}

	// Create audit entry
	auditEntry := &AuditEntry{
		ID:          generateAuditID(),
		Table:       tableName,
		Operation:   "DELETE",
		OldValues:   result.OldValues,
		NewValues:   nil,
		UserID:      userID,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Timestamp:   time.Now(),
		ChangeCount: len(result.OldValues),
	}

	// Save audit entry
	if err := a.auditDB.WithContext(ctx).Create(auditEntry).Error; err != nil {
		// Log error but don't fail the operation
		fmt.Printf("Warning: failed to create audit entry: %v\n", err)
	}

	return result, nil
}

// GetAuditHistory retrieves audit history for a specific table and record
func (a *AuditLogger) GetAuditHistory(ctx context.Context, tableName string, recordID string) ([]*AuditEntry, error) {
	var entries []*AuditEntry

	// Query audit entries where either old or new values contain the record ID
	err := a.auditDB.WithContext(ctx).
		Where("table_name = ?", tableName).
		Where("(old_values->>'id' = ? OR new_values->>'id' = ?)", recordID, recordID).
		Order("timestamp DESC").
		Find(&entries).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get audit history: %w", err)
	}

	return entries, nil
}

// GetAuditStatistics retrieves audit statistics
func (a *AuditLogger) GetAuditStatistics(ctx context.Context, since time.Time) (map[string]interface{}, error) {
	var stats []struct {
		TableName string `json:"table_name"`
		Operation string `json:"operation"`
		Count     int64  `json:"count"`
	}

	err := a.auditDB.WithContext(ctx).
		Model(&AuditEntry{}).
		Select("table_name, operation, COUNT(*) as count").
		Where("timestamp >= ?", since).
		Group("table_name, operation").
		Find(&stats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get audit statistics: %w", err)
	}

	result := make(map[string]interface{})
	result["statistics"] = stats
	result["period_start"] = since
	result["period_end"] = time.Now()

	return result, nil
}

// generateAuditID generates a unique audit ID
func generateAuditID() string {
	return fmt.Sprintf("audit_%d", time.Now().UnixNano())
}

// DataModificationTracker tracks data modifications using RETURNING OLD/NEW
type DataModificationTracker struct {
	executor *PostgreSQL18ReturningExecutor
	logger   *AuditLogger
}

// NewDataModificationTracker creates a new data modification tracker
func NewDataModificationTracker(executor *PostgreSQL18ReturningExecutor, logger *AuditLogger) *DataModificationTracker {
	return &DataModificationTracker{
		executor: executor,
		logger:   logger,
	}
}

// TrackInsert tracks an INSERT operation
func (t *DataModificationTracker) TrackInsert(ctx context.Context, tableName string, data map[string]interface{}, userContext map[string]string) (*ReturningResult, error) {
	userID := userContext["user_id"]
	ipAddress := userContext["ip_address"]
	userAgent := userContext["user_agent"]

	return t.logger.LogInsert(ctx, tableName, data, userID, ipAddress, userAgent)
}

// TrackUpdate tracks an UPDATE operation
func (t *DataModificationTracker) TrackUpdate(ctx context.Context, tableName string, updates map[string]interface{}, whereClause string, whereArgs []interface{}, userContext map[string]string) (*ReturningResult, error) {
	userID := userContext["user_id"]
	ipAddress := userContext["ip_address"]
	userAgent := userContext["user_agent"]

	return t.logger.LogUpdate(ctx, tableName, updates, whereClause, whereArgs, userID, ipAddress, userAgent)
}

// TrackDelete tracks a DELETE operation
func (t *DataModificationTracker) TrackDelete(ctx context.Context, tableName string, whereClause string, whereArgs []interface{}, userContext map[string]string) (*ReturningResult, error) {
	userID := userContext["user_id"]
	ipAddress := userContext["ip_address"]
	userAgent := userContext["user_agent"]

	return t.logger.LogDelete(ctx, tableName, whereClause, whereArgs, userID, ipAddress, userAgent)
}
