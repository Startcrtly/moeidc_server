package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"moeserver/contexts/rbac/application"

	"gorm.io/gorm"
)

// AuditLogModel 审计日志数据模型
type AuditLogModel struct {
	ID          string                 `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	EventType   string                 `gorm:"column:event_type;type:varchar(50);not null;index" json:"event_type"`
	UserID      string                 `gorm:"column:user_id;type:varchar(36);index" json:"user_id"`
	Permission  string                 `gorm:"column:permission;type:varchar(100);index" json:"permission"`
	Resource    string                 `gorm:"column:resource;type:varchar(50);index" json:"resource"`
	Action      string                 `gorm:"column:action;type:varchar(50);index" json:"action"`
	Result      bool                   `gorm:"column:result;not null;index" json:"result"`
	Reason      string                 `gorm:"column:reason;type:text" json:"reason"`
	Context     string                 `gorm:"column:context;type:json" json:"context"` // JSON字符串
	RequestID   string                 `gorm:"column:request_id;type:varchar(100);index" json:"request_id"`
	SessionID   string                 `gorm:"column:session_id;type:varchar(100);index" json:"session_id"`
	IPAddress   string                 `gorm:"column:ip_address;type:varchar(45);index" json:"ip_address"`
	UserAgent   string                 `gorm:"column:user_agent;type:text" json:"user_agent"`
	Timestamp   time.Time              `gorm:"column:timestamp;not null;index" json:"timestamp"`
	CreatedAt   time.Time              `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName 指定表名
func (AuditLogModel) TableName() string {
	return "rbac_audit_logs"
}

// SetContextData 设置上下文数据
func (a *AuditLogModel) SetContextData(context map[string]interface{}) error {
	if context == nil {
		a.Context = "{}"
		return nil
	}
	
	data, err := json.Marshal(context)
	if err != nil {
		return fmt.Errorf("failed to marshal context data: %w", err)
	}
	
	a.Context = string(data)
	return nil
}

// GetContextData 获取上下文数据
func (a *AuditLogModel) GetContextData() (map[string]interface{}, error) {
	if a.Context == "" || a.Context == "{}" {
		return make(map[string]interface{}), nil
	}
	
	var context map[string]interface{}
	err := json.Unmarshal([]byte(a.Context), &context)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal context data: %w", err)
	}
	
	return context, nil
}

// AuditRepository 审计日志仓储实现
type AuditRepository struct {
	db *gorm.DB
}

// 确保AuditRepository实现了application.AuditRepository接口
var _ application.AuditRepository = (*AuditRepository)(nil)

// NewAuditRepository 创建审计日志仓储
func NewAuditRepository(db *gorm.DB) *AuditRepository {
	return &AuditRepository{
		db: db,
	}
}

// SaveAuditLog 保存审计日志
func (r *AuditRepository) SaveAuditLog(ctx context.Context, log *application.AuditLog) error {
	model := &AuditLogModel{
		ID:        log.ID,
		EventType: log.EventType,
		UserID:    log.UserID,
		Permission: log.Permission,
		Resource:  log.Resource,
		Action:    log.Action,
		Result:    log.Result,
		Reason:    log.Reason,
		RequestID: log.RequestID,
		SessionID: log.SessionID,
		IPAddress: log.IPAddress,
		UserAgent: log.UserAgent,
		Timestamp: log.Timestamp,
	}

	if err := model.SetContextData(log.Context); err != nil {
		return fmt.Errorf("failed to set context data: %w", err)
	}

	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		return fmt.Errorf("failed to save audit log: %w", err)
	}

	return nil
}

// FindAuditLogs 查找审计日志
func (r *AuditRepository) FindAuditLogs(ctx context.Context, filter *application.AuditLogFilter) ([]*application.AuditLog, error) {
	query := r.db.WithContext(ctx).Model(&AuditLogModel{})

	// 应用过滤条件
	if filter.UserID != "" {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if filter.EventType != "" {
		query = query.Where("event_type = ?", filter.EventType)
	}
	if filter.Resource != "" {
		query = query.Where("resource = ?", filter.Resource)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Result != nil {
		query = query.Where("result = ?", *filter.Result)
	}
	if !filter.StartTime.IsZero() {
		query = query.Where("timestamp >= ?", filter.StartTime)
	}
	if !filter.EndTime.IsZero() {
		query = query.Where("timestamp <= ?", filter.EndTime)
	}
	if filter.IPAddress != "" {
		query = query.Where("ip_address = ?", filter.IPAddress)
	}
	if filter.SessionID != "" {
		query = query.Where("session_id = ?", filter.SessionID)
	}

	// 应用排序
	if filter.OrderBy != "" {
		query = query.Order(filter.OrderBy)
	} else {
		query = query.Order("timestamp DESC")
	}

	// 应用分页
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	var models []AuditLogModel
	if err := query.Find(&models).Error; err != nil {
		return nil, fmt.Errorf("failed to find audit logs: %w", err)
	}

	return r.modelsToAuditLogs(models)
}

// CountAuditLogs 统计审计日志数量
func (r *AuditRepository) CountAuditLogs(ctx context.Context, filter *application.AuditLogFilter) (int64, error) {
	query := r.db.WithContext(ctx).Model(&AuditLogModel{})

	// 应用过滤条件（与FindAuditLogs相同的逻辑）
	if filter.UserID != "" {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if filter.EventType != "" {
		query = query.Where("event_type = ?", filter.EventType)
	}
	if filter.Resource != "" {
		query = query.Where("resource = ?", filter.Resource)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Result != nil {
		query = query.Where("result = ?", *filter.Result)
	}
	if !filter.StartTime.IsZero() {
		query = query.Where("timestamp >= ?", filter.StartTime)
	}
	if !filter.EndTime.IsZero() {
		query = query.Where("timestamp <= ?", filter.EndTime)
	}
	if filter.IPAddress != "" {
		query = query.Where("ip_address = ?", filter.IPAddress)
	}
	if filter.SessionID != "" {
		query = query.Where("session_id = ?", filter.SessionID)
	}

	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count audit logs: %w", err)
	}

	return count, nil
}

// DeleteOldAuditLogs 删除旧的审计日志
func (r *AuditRepository) DeleteOldAuditLogs(ctx context.Context, before time.Time) (int64, error) {
	result := r.db.WithContext(ctx).Where("timestamp < ?", before).Delete(&AuditLogModel{})
	if result.Error != nil {
		return 0, fmt.Errorf("failed to delete old audit logs: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// GetAuditLogStats 获取审计日志统计信息
func (r *AuditRepository) GetAuditLogStats(ctx context.Context, startTime, endTime time.Time) (*application.AuditLogStats, error) {
	stats := &application.AuditLogStats{}

	// 总数统计
	if err := r.db.WithContext(ctx).Model(&AuditLogModel{}).
		Where("timestamp BETWEEN ? AND ?", startTime, endTime).
		Count(&stats.TotalCount).Error; err != nil {
		return nil, fmt.Errorf("failed to count total audit logs: %w", err)
	}

	// 成功/失败统计
	if err := r.db.WithContext(ctx).Model(&AuditLogModel{}).
		Where("timestamp BETWEEN ? AND ? AND result = ?", startTime, endTime, true).
		Count(&stats.SuccessCount).Error; err != nil {
		return nil, fmt.Errorf("failed to count successful audit logs: %w", err)
	}

	stats.FailureCount = stats.TotalCount - stats.SuccessCount

	// 按事件类型统计
	var eventTypeStats []struct {
		EventType string `json:"event_type"`
		Count     int64  `json:"count"`
	}
	if err := r.db.WithContext(ctx).Model(&AuditLogModel{}).
		Select("event_type, COUNT(*) as count").
		Where("timestamp BETWEEN ? AND ?", startTime, endTime).
		Group("event_type").
		Find(&eventTypeStats).Error; err != nil {
		return nil, fmt.Errorf("failed to get event type stats: %w", err)
	}

	stats.EventTypeStats = make(map[string]int64)
	for _, stat := range eventTypeStats {
		stats.EventTypeStats[stat.EventType] = stat.Count
	}

	// 按用户统计（前10名）
	var userStats []struct {
		UserID string `json:"user_id"`
		Count  int64  `json:"count"`
	}
	if err := r.db.WithContext(ctx).Model(&AuditLogModel{}).
		Select("user_id, COUNT(*) as count").
		Where("timestamp BETWEEN ? AND ? AND user_id != ''", startTime, endTime).
		Group("user_id").
		Order("count DESC").
		Limit(10).
		Find(&userStats).Error; err != nil {
		return nil, fmt.Errorf("failed to get user stats: %w", err)
	}

	stats.TopUsers = make(map[string]int64)
	for _, stat := range userStats {
		stats.TopUsers[stat.UserID] = stat.Count
	}

	return stats, nil
}

// modelsToAuditLogs 将数据模型列表转换为审计日志列表
func (r *AuditRepository) modelsToAuditLogs(models []AuditLogModel) ([]*application.AuditLog, error) {
	logs := make([]*application.AuditLog, len(models))
	for i, model := range models {
		log, err := r.modelToAuditLog(&model)
		if err != nil {
			return nil, err
		}
		logs[i] = log
	}
	return logs, nil
}

// modelToAuditLog 将数据模型转换为审计日志
func (r *AuditRepository) modelToAuditLog(model *AuditLogModel) (*application.AuditLog, error) {
	context, err := model.GetContextData()
	if err != nil {
		return nil, err
	}

	return &application.AuditLog{
		ID:         model.ID,
		EventType:  model.EventType,
		UserID:     model.UserID,
		Permission: model.Permission,
		Resource:   model.Resource,
		Action:     model.Action,
		Result:     model.Result,
		Reason:     model.Reason,
		Context:    context,
		RequestID:  model.RequestID,
		SessionID:  model.SessionID,
		IPAddress:  model.IPAddress,
		UserAgent:  model.UserAgent,
		Timestamp:  model.Timestamp,
		CreatedAt:  model.CreatedAt,
	}, nil
}