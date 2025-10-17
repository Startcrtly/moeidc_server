package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/logging"
)

// AuditService 审计服务实现
type AuditService struct {
	auditRepository    AuditRepository
	anomalyDetector    *AnomalyDetector
	alertManager       *AlertManager
	logger             logging.Logger
	config             *AuditConfig
}

// AuditConfig 审计配置
type AuditConfig struct {
	RetentionDays           int           `json:"retention_days"`
	BatchSize               int           `json:"batch_size"`
	FlushInterval           time.Duration `json:"flush_interval"`
	EnableAnomalyDetection  bool          `json:"enable_anomaly_detection"`
	EnableRealTimeAlerts    bool          `json:"enable_real_time_alerts"`
	SensitiveOperations     []string      `json:"sensitive_operations"`
	HighRiskIPThreshold     int           `json:"high_risk_ip_threshold"`
	SuspiciousPatterns      []string      `json:"suspicious_patterns"`
	AlertThresholds         AlertThresholds `json:"alert_thresholds"`
}

// AlertThresholds 告警阈值配置
type AlertThresholds struct {
	FailedAttemptsPerHour   int `json:"failed_attempts_per_hour"`
	SensitiveOpsPerHour     int `json:"sensitive_ops_per_hour"`
	UniqueIPsPerUser        int `json:"unique_ips_per_user"`
	DataAccessPerHour       int `json:"data_access_per_hour"`
	BulkOperationsPerHour   int `json:"bulk_operations_per_hour"`
}

// AuditRepository 审计仓储接口
type AuditRepository interface {
	SaveAuditLog(ctx context.Context, log *domain.AuditLog) error
	SaveAuditLogBatch(ctx context.Context, logs []*domain.AuditLog) error
	QueryAuditLogs(ctx context.Context, query domain.AuditLogQuery) ([]*domain.AuditLog, error)
	GetAuditStatistics(ctx context.Context, query domain.AuditStatisticsQuery) (*domain.AuditStatistics, error)
	GetSuspiciousActivities(ctx context.Context, query SuspiciousActivityQuery) ([]*SuspiciousActivity, error)
	CleanupOldLogs(ctx context.Context, retentionDays int) (int64, error)
}

// NewAuditService 创建审计服务
func NewAuditService(
	auditRepository AuditRepository,
	logger logging.Logger,
	config *AuditConfig,
) *AuditService {
	anomalyDetector := NewAnomalyDetector(config, logger)
	alertManager := NewAlertManager(config, logger)

	return &AuditService{
		auditRepository: auditRepository,
		anomalyDetector: anomalyDetector,
		alertManager:    alertManager,
		logger:          logger,
		config:          config,
	}
}

// LogEvent 记录审计事件
func (s *AuditService) LogEvent(ctx context.Context, event domain.AuditEvent) error {
	auditLog := &domain.AuditLog{
		ID:          generateAuditLogID(),
		EventType:   event.EventType,
		ActorID:     event.ActorID,
		ActorType:   event.ActorType,
		TargetID:    event.TargetID,
		Action:      event.Action,
		Details:     event.Details,
		IPAddress:   event.IPAddress,
		UserAgent:   event.UserAgent,
		Timestamp:   event.Timestamp,
		Success:     true, // 默认成功，可以通过Details传递失败信息
	}

	// 检查是否为敏感操作
	if s.isSensitiveOperation(event.Action) {
		auditLog.Sensitive = true
		s.logger.Info("Sensitive operation logged",
			logging.NewField("event_type", event.EventType),
			logging.NewField("actor_id", event.ActorID),
			logging.NewField("action", event.Action),
		)
	}

	// 保存审计日志
	if err := s.auditRepository.SaveAuditLog(ctx, auditLog); err != nil {
		s.logger.Error("Failed to save audit log",
			logging.NewField("error", err.Error()),
			logging.NewField("event_type", event.EventType),
		)
		return fmt.Errorf("failed to save audit log: %w", err)
	}

	// 异步处理异常检测和告警
	go s.processAuditEvent(ctx, auditLog)

	return nil
}

// LogIdentityVerificationSubmitted 记录实名认证提交
func (s *AuditService) LogIdentityVerificationSubmitted(ctx context.Context, event domain.IdentityVerificationSubmittedAuditEvent) error {
	return s.LogEvent(ctx, domain.AuditEvent{
		EventType: "identity_verification_submitted",
		ActorID:   event.UserID,
		ActorType: "user",
		TargetID:  event.VerificationID,
		Action:    "submit_verification",
		Details: map[string]interface{}{
			"verification_id": event.VerificationID,
			"submitted_at":    event.SubmittedAt,
		},
		IPAddress: event.IPAddress,
		UserAgent: event.UserAgent,
		Timestamp: event.SubmittedAt,
	})
}

// LogIdentityVerificationVerified 记录实名认证通过
func (s *AuditService) LogIdentityVerificationVerified(ctx context.Context, event domain.IdentityVerificationVerifiedAuditEvent) error {
	return s.LogEvent(ctx, domain.AuditEvent{
		EventType: "identity_verification_verified",
		ActorID:   event.VerifierID,
		ActorType: "admin",
		TargetID:  event.VerificationID,
		Action:    "verify_identity",
		Details: map[string]interface{}{
			"verification_id": event.VerificationID,
			"user_id":         event.UserID,
			"verified_at":     event.VerifiedAt,
		},
		IPAddress: event.IPAddress,
		UserAgent: event.UserAgent,
		Timestamp: event.VerifiedAt,
	})
}

// LogIdentityVerificationRejected 记录实名认证拒绝
func (s *AuditService) LogIdentityVerificationRejected(ctx context.Context, event domain.IdentityVerificationRejectedAuditEvent) error {
	return s.LogEvent(ctx, domain.AuditEvent{
		EventType: "identity_verification_rejected",
		ActorID:   event.VerifierID,
		ActorType: "admin",
		TargetID:  event.VerificationID,
		Action:    "reject_verification",
		Details: map[string]interface{}{
			"verification_id":   event.VerificationID,
			"user_id":           event.UserID,
			"rejection_reason":  event.RejectionReason,
			"rejected_at":       event.RejectedAt,
		},
		IPAddress: event.IPAddress,
		UserAgent: event.UserAgent,
		Timestamp: event.RejectedAt,
	})
}

// LogIdentityDataAccess 记录实名数据访问
func (s *AuditService) LogIdentityDataAccess(ctx context.Context, event domain.IdentityDataAccessAuditEvent) error {
	return s.LogEvent(ctx, domain.AuditEvent{
		EventType: "identity_data_access",
		ActorID:   event.AccessorID,
		ActorType: event.AccessorType,
		TargetID:  event.VerificationID,
		Action:    event.AccessType,
		Details: map[string]interface{}{
			"verification_id": event.VerificationID,
			"user_id":         event.UserID,
			"access_type":     event.AccessType,
			"accessed_at":     event.AccessedAt,
		},
		IPAddress: event.IPAddress,
		UserAgent: event.UserAgent,
		Timestamp: event.AccessedAt,
	})
}

// LogSensitiveOperation 记录敏感操作
func (s *AuditService) LogSensitiveOperation(ctx context.Context, event domain.SensitiveOperationAuditEvent) error {
	auditEvent := domain.AuditEvent{
		EventType: "sensitive_operation",
		ActorID:   event.OperatorID,
		ActorType: event.OperatorType,
		TargetID:  event.TargetResource,
		Action:    event.OperationType,
		Details: map[string]interface{}{
			"operation_type":  event.OperationType,
			"target_resource": event.TargetResource,
			"operated_at":     event.OperatedAt,
			"success":         event.Success,
		},
		IPAddress: event.IPAddress,
		UserAgent: event.UserAgent,
		Timestamp: event.OperatedAt,
	}

	if !event.Success {
		auditEvent.Details["error_message"] = event.ErrorMessage
	}

	return s.LogEvent(ctx, auditEvent)
}

// QueryAuditLogs 查询审计日志
func (s *AuditService) QueryAuditLogs(ctx context.Context, query domain.AuditLogQuery) ([]*domain.AuditLog, error) {
	logs, err := s.auditRepository.QueryAuditLogs(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit logs: %w", err)
	}

	// 记录查询操作
	s.LogEvent(ctx, domain.AuditEvent{
		EventType: "audit_log_query",
		ActorID:   getActorIDFromContext(ctx),
		ActorType: "admin",
		Action:    "query_audit_logs",
		Details: map[string]interface{}{
			"query_params": map[string]interface{}{
				"user_id":    query.UserID,
				"actor_id":   query.ActorID,
				"event_type": query.EventType,
				"start_time": query.StartTime,
				"end_time":   query.EndTime,
				"limit":      query.Limit,
			},
			"result_count": len(logs),
		},
		Timestamp: time.Now(),
	})

	return logs, nil
}

// GetAuditStatistics 获取审计统计
func (s *AuditService) GetAuditStatistics(ctx context.Context, query domain.AuditStatisticsQuery) (*domain.AuditStatistics, error) {
	stats, err := s.auditRepository.GetAuditStatistics(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get audit statistics: %w", err)
	}

	// 记录统计查询操作
	s.LogEvent(ctx, domain.AuditEvent{
		EventType: "audit_statistics_query",
		ActorID:   getActorIDFromContext(ctx),
		ActorType: "admin",
		Action:    "query_audit_statistics",
		Details: map[string]interface{}{
			"query_params": map[string]interface{}{
				"start_time": query.StartTime,
				"end_time":   query.EndTime,
				"group_by":   query.GroupBy,
			},
			"total_events": stats.TotalEvents,
		},
		Timestamp: time.Now(),
	})

	return stats, nil
}

// DetectSuspiciousActivities 检测可疑活动
func (s *AuditService) DetectSuspiciousActivities(ctx context.Context, query SuspiciousActivityQuery) ([]*SuspiciousActivity, error) {
	activities, err := s.auditRepository.GetSuspiciousActivities(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to detect suspicious activities: %w", err)
	}

	// 使用异常检测器进一步分析
	if s.config.EnableAnomalyDetection {
		for _, activity := range activities {
			anomaly := s.anomalyDetector.AnalyzeActivity(ctx, activity)
			if anomaly != nil {
				activity.AnomalyScore = anomaly.Score
				activity.AnomalyReasons = anomaly.Reasons
			}
		}
	}

	// 记录可疑活动检测
	s.LogEvent(ctx, domain.AuditEvent{
		EventType: "suspicious_activity_detection",
		ActorID:   getActorIDFromContext(ctx),
		ActorType: "admin",
		Action:    "detect_suspicious_activities",
		Details: map[string]interface{}{
			"query_params":     query,
			"activities_found": len(activities),
		},
		Timestamp: time.Now(),
	})

	return activities, nil
}

// GenerateSecurityReport 生成安全报告
func (s *AuditService) GenerateSecurityReport(ctx context.Context, reportType string, timeRange TimeRange) (*SecurityReport, error) {
	report := &SecurityReport{
		ReportType:  reportType,
		TimeRange:   timeRange,
		GeneratedAt: time.Now(),
		GeneratedBy: getActorIDFromContext(ctx),
	}

	// 获取基础统计
	statsQuery := domain.AuditStatisticsQuery{
		StartTime: &timeRange.StartTime,
		EndTime:   &timeRange.EndTime,
	}
	
	stats, err := s.auditRepository.GetAuditStatistics(ctx, statsQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to get statistics for report: %w", err)
	}
	
	report.Statistics = stats

	// 检测可疑活动
	suspiciousQuery := SuspiciousActivityQuery{
		StartTime: timeRange.StartTime,
		EndTime:   timeRange.EndTime,
		Limit:     100,
	}
	
	suspicious, err := s.DetectSuspiciousActivities(ctx, suspiciousQuery)
	if err != nil {
		s.logger.Error("Failed to get suspicious activities for report",
			logging.NewField("error", err.Error()),
		)
	} else {
		report.SuspiciousActivities = suspicious
	}

	// 生成风险评估
	report.RiskAssessment = s.generateRiskAssessment(stats, suspicious)

	// 生成建议
	report.Recommendations = s.generateRecommendations(stats, suspicious)

	// 记录报告生成
	s.LogEvent(ctx, domain.AuditEvent{
		EventType: "security_report_generated",
		ActorID:   getActorIDFromContext(ctx),
		ActorType: "admin",
		Action:    "generate_security_report",
		Details: map[string]interface{}{
			"report_type":           reportType,
			"time_range":            timeRange,
			"total_events":          stats.TotalEvents,
			"suspicious_activities": len(suspicious),
			"risk_level":            report.RiskAssessment.OverallRiskLevel,
		},
		Timestamp: time.Now(),
	})

	return report, nil
}

// processAuditEvent 处理审计事件（异步）
func (s *AuditService) processAuditEvent(ctx context.Context, auditLog *domain.AuditLog) {
	// 异常检测
	if s.config.EnableAnomalyDetection {
		if anomaly := s.anomalyDetector.DetectAnomaly(ctx, auditLog); anomaly != nil {
			s.logger.Info("Anomaly detected",
				logging.NewField("anomaly_type", anomaly.Type),
				logging.NewField("score", anomaly.Score),
				logging.NewField("event_id", auditLog.ID),
			)

			// 发送告警
			if s.config.EnableRealTimeAlerts {
				s.alertManager.SendAnomalyAlert(ctx, anomaly, auditLog)
			}
		}
	}

	// 实时告警检查
	if s.config.EnableRealTimeAlerts {
		s.checkRealTimeAlerts(ctx, auditLog)
	}
}

// checkRealTimeAlerts 检查实时告警
func (s *AuditService) checkRealTimeAlerts(ctx context.Context, auditLog *domain.AuditLog) {
	// 检查失败尝试次数
	if strings.Contains(auditLog.Action, "failed") || strings.Contains(auditLog.EventType, "failed") {
		count := s.getRecentFailedAttempts(ctx, auditLog.ActorID, time.Hour)
		if count >= s.config.AlertThresholds.FailedAttemptsPerHour {
			s.alertManager.SendFailedAttemptsAlert(ctx, auditLog.ActorID, count)
		}
	}

	// 检查敏感操作频率
	if auditLog.Sensitive {
		count := s.getRecentSensitiveOperations(ctx, auditLog.ActorID, time.Hour)
		if count >= s.config.AlertThresholds.SensitiveOpsPerHour {
			s.alertManager.SendSensitiveOperationsAlert(ctx, auditLog.ActorID, count)
		}
	}

	// 检查数据访问频率
	if auditLog.EventType == "identity_data_access" {
		count := s.getRecentDataAccess(ctx, auditLog.ActorID, time.Hour)
		if count >= s.config.AlertThresholds.DataAccessPerHour {
			s.alertManager.SendDataAccessAlert(ctx, auditLog.ActorID, count)
		}
	}
}

// 辅助方法
func (s *AuditService) isSensitiveOperation(action string) bool {
	for _, sensitiveOp := range s.config.SensitiveOperations {
		if action == sensitiveOp {
			return true
		}
	}
	return false
}

func (s *AuditService) getRecentFailedAttempts(ctx context.Context, actorID string, duration time.Duration) int {
	// 这里应该查询数据库获取最近的失败尝试次数
	// 为了演示，返回模拟数据
	return 0
}

func (s *AuditService) getRecentSensitiveOperations(ctx context.Context, actorID string, duration time.Duration) int {
	// 这里应该查询数据库获取最近的敏感操作次数
	return 0
}

func (s *AuditService) getRecentDataAccess(ctx context.Context, actorID string, duration time.Duration) int {
	// 这里应该查询数据库获取最近的数据访问次数
	return 0
}

func (s *AuditService) generateRiskAssessment(stats *domain.AuditStatistics, suspicious []*SuspiciousActivity) *RiskAssessment {
	riskLevel := "LOW"
	
	if len(suspicious) > 10 {
		riskLevel = "HIGH"
	} else if len(suspicious) > 5 {
		riskLevel = "MEDIUM"
	}

	return &RiskAssessment{
		OverallRiskLevel:    riskLevel,
		SuspiciousCount:     len(suspicious),
		FailedOperations:    stats.FailedOperations,
		SensitiveOperations: stats.SensitiveOperations,
		RiskFactors: []string{
			fmt.Sprintf("%d suspicious activities detected", len(suspicious)),
			fmt.Sprintf("%d failed operations", stats.FailedOperations),
		},
	}
}

func (s *AuditService) generateRecommendations(stats *domain.AuditStatistics, suspicious []*SuspiciousActivity) []string {
	recommendations := []string{}

	if len(suspicious) > 5 {
		recommendations = append(recommendations, "Review and investigate suspicious activities")
	}

	if stats.FailedOperations > 100 {
		recommendations = append(recommendations, "Investigate high number of failed operations")
	}

	if len(recommendations) == 0 {
		recommendations = append(recommendations, "No immediate security concerns detected")
	}

	return recommendations
}

func getActorIDFromContext(ctx context.Context) string {
	if actorID, ok := ctx.Value("actor_id").(string); ok {
		return actorID
	}
	return "system"
}

func generateAuditLogID() string {
	return fmt.Sprintf("audit_%d", time.Now().UnixNano())
}

// 数据结构定义

// SuspiciousActivityQuery 可疑活动查询
type SuspiciousActivityQuery struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	ActorID   string    `json:"actor_id,omitempty"`
	IPAddress string    `json:"ip_address,omitempty"`
	Limit     int       `json:"limit"`
}

// SuspiciousActivity 可疑活动
type SuspiciousActivity struct {
	ID              string                 `json:"id"`
	ActorID         string                 `json:"actor_id"`
	ActivityType    string                 `json:"activity_type"`
	Description     string                 `json:"description"`
	RiskLevel       string                 `json:"risk_level"`
	AnomalyScore    float64                `json:"anomaly_score"`
	AnomalyReasons  []string               `json:"anomaly_reasons"`
	FirstOccurrence time.Time              `json:"first_occurrence"`
	LastOccurrence  time.Time              `json:"last_occurrence"`
	Frequency       int                    `json:"frequency"`
	Details         map[string]interface{} `json:"details"`
}

// TimeRange 时间范围
type TimeRange struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
}

// SecurityReport 安全报告
type SecurityReport struct {
	ReportType           string                `json:"report_type"`
	TimeRange            TimeRange             `json:"time_range"`
	GeneratedAt          time.Time             `json:"generated_at"`
	GeneratedBy          string                `json:"generated_by"`
	Statistics           *domain.AuditStatistics `json:"statistics"`
	SuspiciousActivities []*SuspiciousActivity `json:"suspicious_activities"`
	RiskAssessment       *RiskAssessment       `json:"risk_assessment"`
	Recommendations      []string              `json:"recommendations"`
}

// RiskAssessment 风险评估
type RiskAssessment struct {
	OverallRiskLevel    string   `json:"overall_risk_level"`
	SuspiciousCount     int      `json:"suspicious_count"`
	FailedOperations    int64    `json:"failed_operations"`
	SensitiveOperations int64    `json:"sensitive_operations"`
	RiskFactors         []string `json:"risk_factors"`
}