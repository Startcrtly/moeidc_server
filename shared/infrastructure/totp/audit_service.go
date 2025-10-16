package totp

import (
	"context"
	"fmt"
	"time"
)

// AuditService TOTP审计服务
type AuditService struct {
	repository TOTPRepository
}

// NewAuditService 创建审计服务
func NewAuditService(repository TOTPRepository) *AuditService {
	return &AuditService{
		repository: repository,
	}
}

// LogTOTPValidation 记录TOTP验证日志
func (s *AuditService) LogTOTPValidation(ctx context.Context, userID string, success bool, clientIP, userAgent, errorReason string) error {
	log := &TOTPValidationLog{
		UserID:         userID,
		ValidationType: string(ValidationTypeTOTPCode),
		Success:        success,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		ErrorReason:    errorReason,
		CreatedAt:      time.Now(),
	}

	return s.repository.LogValidation(ctx, log)
}

// LogRecoveryCodeValidation 记录恢复代码验证日志
func (s *AuditService) LogRecoveryCodeValidation(ctx context.Context, userID string, success bool, clientIP, userAgent, errorReason string) error {
	log := &TOTPValidationLog{
		UserID:         userID,
		ValidationType: string(ValidationTypeRecoveryCode),
		Success:        success,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		ErrorReason:    errorReason,
		CreatedAt:      time.Now(),
	}

	return s.repository.LogValidation(ctx, log)
}

// LogTOTPEnabled 记录TOTP启用事件
func (s *AuditService) LogTOTPEnabled(ctx context.Context, userID, clientIP, userAgent string) error {
	log := &TOTPValidationLog{
		UserID:         userID,
		ValidationType: "totp_enabled",
		Success:        true,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		ErrorReason:    "",
		CreatedAt:      time.Now(),
	}

	return s.repository.LogValidation(ctx, log)
}

// LogTOTPDisabled 记录TOTP禁用事件
func (s *AuditService) LogTOTPDisabled(ctx context.Context, userID, clientIP, userAgent string) error {
	log := &TOTPValidationLog{
		UserID:         userID,
		ValidationType: "totp_disabled",
		Success:        true,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		ErrorReason:    "",
		CreatedAt:      time.Now(),
	}

	return s.repository.LogValidation(ctx, log)
}

// LogRecoveryCodesGenerated 记录恢复代码生成事件
func (s *AuditService) LogRecoveryCodesGenerated(ctx context.Context, userID, clientIP, userAgent string, count int) error {
	log := &TOTPValidationLog{
		UserID:         userID,
		ValidationType: "recovery_codes_generated",
		Success:        true,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		ErrorReason:    fmt.Sprintf("generated %d recovery codes", count),
		CreatedAt:      time.Now(),
	}

	return s.repository.LogValidation(ctx, log)
}

// GetUserAuditLogs 获取用户审计日志
func (s *AuditService) GetUserAuditLogs(ctx context.Context, userID string, limit int) ([]TOTPValidationLog, error) {
	return s.repository.GetValidationLogs(ctx, userID, limit)
}

// GetFailedAttempts 获取失败尝试次数
func (s *AuditService) GetFailedAttempts(ctx context.Context, userID string, timeWindow time.Duration) (int, error) {
	since := time.Now().Add(-timeWindow).Unix()
	return s.repository.GetFailedValidationCount(ctx, userID, since)
}

// IsUserLocked 检查用户是否被锁定
func (s *AuditService) IsUserLocked(ctx context.Context, userID string, maxAttempts int, lockoutWindow time.Duration) (bool, error) {
	failedCount, err := s.GetFailedAttempts(ctx, userID, lockoutWindow)
	if err != nil {
		return false, err
	}

	return failedCount >= maxAttempts, nil
}

// GetSecuritySummary 获取安全摘要
func (s *AuditService) GetSecuritySummary(ctx context.Context, userID string, days int) (*SecuritySummary, error) {
	since := time.Now().AddDate(0, 0, -days)

	logs, err := s.repository.GetValidationLogs(ctx, userID, 1000) // 获取更多日志用于分析
	if err != nil {
		return nil, err
	}

	summary := &SecuritySummary{
		UserID:    userID,
		Period:    fmt.Sprintf("Last %d days", days),
		StartDate: since,
		EndDate:   time.Now(),
	}

	for _, log := range logs {
		if log.CreatedAt.Before(since) {
			continue
		}

		summary.TotalAttempts++

		if log.Success {
			summary.SuccessfulAttempts++
		} else {
			summary.FailedAttempts++
		}

		switch log.ValidationType {
		case string(ValidationTypeTOTPCode):
			summary.TOTPAttempts++
		case string(ValidationTypeRecoveryCode):
			summary.RecoveryCodeAttempts++
		}

		// 记录唯一IP地址
		if log.ClientIP != "" {
			if summary.UniqueIPs == nil {
				summary.UniqueIPs = make(map[string]int)
			}
			summary.UniqueIPs[log.ClientIP]++
		}
	}

	// 计算成功率
	if summary.TotalAttempts > 0 {
		summary.SuccessRate = float64(summary.SuccessfulAttempts) / float64(summary.TotalAttempts) * 100
	}

	return summary, nil
}

// DetectSuspiciousActivity 检测可疑活动
func (s *AuditService) DetectSuspiciousActivity(ctx context.Context, userID string) (*SuspiciousActivityReport, error) {
	report := &SuspiciousActivityReport{
		UserID:    userID,
		Timestamp: time.Now(),
		Alerts:    make([]SecurityAlert, 0),
	}

	// 检查最近24小时的可疑活动
	suspiciousLogs, err := s.repository.GetSuspiciousActivities(ctx, userID, 24)
	if err != nil {
		return nil, err
	}

	// 分析失败模式
	if len(suspiciousLogs) > 10 {
		report.Alerts = append(report.Alerts, SecurityAlert{
			Type:        "HIGH_FAILURE_RATE",
			Severity:    "HIGH",
			Description: fmt.Sprintf("User has %d failed authentication attempts in the last 24 hours", len(suspiciousLogs)),
			Timestamp:   time.Now(),
		})
	}

	// 检查来自多个IP的尝试
	ipMap := make(map[string]int)
	for _, log := range suspiciousLogs {
		if log.ClientIP != "" {
			ipMap[log.ClientIP]++
		}
	}

	if len(ipMap) > 5 {
		report.Alerts = append(report.Alerts, SecurityAlert{
			Type:        "MULTIPLE_IP_ATTEMPTS",
			Severity:    "MEDIUM",
			Description: fmt.Sprintf("Failed attempts from %d different IP addresses", len(ipMap)),
			Timestamp:   time.Now(),
		})
	}

	// 检查短时间内的大量尝试
	recentFailures, err := s.repository.GetFailedValidationCount(ctx, userID, time.Now().Add(-time.Hour).Unix())
	if err == nil && recentFailures > 20 {
		report.Alerts = append(report.Alerts, SecurityAlert{
			Type:        "BRUTE_FORCE_ATTEMPT",
			Severity:    "CRITICAL",
			Description: fmt.Sprintf("%d failed attempts in the last hour", recentFailures),
			Timestamp:   time.Now(),
		})
	}

	report.RiskScore = s.calculateRiskScore(report.Alerts)
	return report, nil
}

// AnalyzeIPBehavior 分析IP行为
func (s *AuditService) AnalyzeIPBehavior(ctx context.Context, clientIP string) (*IPBehaviorAnalysis, error) {
	analysis := &IPBehaviorAnalysis{
		ClientIP:  clientIP,
		Timestamp: time.Now(),
	}

	// 获取最近24小时的活动
	logs, err := s.repository.GetValidationsByIP(ctx, clientIP, 24)
	if err != nil {
		return nil, err
	}

	analysis.TotalAttempts = len(logs)

	userMap := make(map[string]int)
	for _, log := range logs {
		if log.Success {
			analysis.SuccessfulAttempts++
		} else {
			analysis.FailedAttempts++
		}
		userMap[log.UserID]++
	}

	analysis.AffectedUsers = len(userMap)

	if analysis.TotalAttempts > 0 {
		analysis.SuccessRate = float64(analysis.SuccessfulAttempts) / float64(analysis.TotalAttempts) * 100
	}

	// 计算风险评分
	if analysis.FailedAttempts > 50 {
		analysis.RiskLevel = "HIGH"
	} else if analysis.FailedAttempts > 20 {
		analysis.RiskLevel = "MEDIUM"
	} else {
		analysis.RiskLevel = "LOW"
	}

	return analysis, nil
}

// calculateRiskScore 计算风险评分
func (s *AuditService) calculateRiskScore(alerts []SecurityAlert) int {
	score := 0
	for _, alert := range alerts {
		switch alert.Severity {
		case "CRITICAL":
			score += 50
		case "HIGH":
			score += 30
		case "MEDIUM":
			score += 15
		case "LOW":
			score += 5
		}
	}

	if score > 100 {
		score = 100
	}

	return score
}

// SuspiciousActivityReport 可疑活动报告
type SuspiciousActivityReport struct {
	UserID    string          `json:"user_id"`
	Timestamp time.Time       `json:"timestamp"`
	Alerts    []SecurityAlert `json:"alerts"`
	RiskScore int             `json:"risk_score"`
}

// SecurityAlert 安全警报
type SecurityAlert struct {
	Type        string                 `json:"type"`
	Severity    string                 `json:"severity"`
	Description string                 `json:"description"`
	Timestamp   time.Time              `json:"timestamp"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// IPBehaviorAnalysis IP行为分析
type IPBehaviorAnalysis struct {
	ClientIP           string    `json:"client_ip"`
	Timestamp          time.Time `json:"timestamp"`
	TotalAttempts      int       `json:"total_attempts"`
	SuccessfulAttempts int       `json:"successful_attempts"`
	FailedAttempts     int       `json:"failed_attempts"`
	AffectedUsers      int       `json:"affected_users"`
	SuccessRate        float64   `json:"success_rate"`
	RiskLevel          string    `json:"risk_level"`
}

// SecuritySummary 安全摘要
type SecuritySummary struct {
	UserID               string         `json:"user_id"`
	Period               string         `json:"period"`
	StartDate            time.Time      `json:"start_date"`
	EndDate              time.Time      `json:"end_date"`
	TotalAttempts        int            `json:"total_attempts"`
	SuccessfulAttempts   int            `json:"successful_attempts"`
	FailedAttempts       int            `json:"failed_attempts"`
	TOTPAttempts         int            `json:"totp_attempts"`
	RecoveryCodeAttempts int            `json:"recovery_code_attempts"`
	SuccessRate          float64        `json:"success_rate"`
	UniqueIPs            map[string]int `json:"unique_ips"`
}

// AuditEvent 审计事件接口
type AuditEvent interface {
	GetUserID() string
	GetEventType() string
	GetTimestamp() time.Time
	GetClientInfo() (string, string) // IP, UserAgent
	GetDetails() map[string]interface{}
}

// TOTPEnabledEvent TOTP启用事件
type TOTPEnabledEvent struct {
	UserID    string    `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
	ClientIP  string    `json:"client_ip"`
	UserAgent string    `json:"user_agent"`
}

func (e *TOTPEnabledEvent) GetUserID() string               { return e.UserID }
func (e *TOTPEnabledEvent) GetEventType() string            { return "totp_enabled" }
func (e *TOTPEnabledEvent) GetTimestamp() time.Time         { return e.Timestamp }
func (e *TOTPEnabledEvent) GetClientInfo() (string, string) { return e.ClientIP, e.UserAgent }
func (e *TOTPEnabledEvent) GetDetails() map[string]interface{} {
	return map[string]interface{}{
		"action": "TOTP enabled for user",
	}
}

// TOTPDisabledEvent TOTP禁用事件
type TOTPDisabledEvent struct {
	UserID    string    `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
	ClientIP  string    `json:"client_ip"`
	UserAgent string    `json:"user_agent"`
}

func (e *TOTPDisabledEvent) GetUserID() string               { return e.UserID }
func (e *TOTPDisabledEvent) GetEventType() string            { return "totp_disabled" }
func (e *TOTPDisabledEvent) GetTimestamp() time.Time         { return e.Timestamp }
func (e *TOTPDisabledEvent) GetClientInfo() (string, string) { return e.ClientIP, e.UserAgent }
func (e *TOTPDisabledEvent) GetDetails() map[string]interface{} {
	return map[string]interface{}{
		"action": "TOTP disabled for user",
	}
}

// TOTPValidationEvent TOTP验证事件
type TOTPValidationEvent struct {
	UserID         string    `json:"user_id"`
	Timestamp      time.Time `json:"timestamp"`
	ClientIP       string    `json:"client_ip"`
	UserAgent      string    `json:"user_agent"`
	ValidationType string    `json:"validation_type"`
	Success        bool      `json:"success"`
	ErrorReason    string    `json:"error_reason,omitempty"`
}

func (e *TOTPValidationEvent) GetUserID() string               { return e.UserID }
func (e *TOTPValidationEvent) GetEventType() string            { return "totp_validation" }
func (e *TOTPValidationEvent) GetTimestamp() time.Time         { return e.Timestamp }
func (e *TOTPValidationEvent) GetClientInfo() (string, string) { return e.ClientIP, e.UserAgent }
func (e *TOTPValidationEvent) GetDetails() map[string]interface{} {
	details := map[string]interface{}{
		"validation_type": e.ValidationType,
		"success":         e.Success,
	}
	if e.ErrorReason != "" {
		details["error_reason"] = e.ErrorReason
	}
	return details
}

// LogAuditEvent 记录审计事件
func (s *AuditService) LogAuditEvent(ctx context.Context, event AuditEvent) error {
	clientIP, userAgent := event.GetClientInfo()

	log := &TOTPValidationLog{
		UserID:         event.GetUserID(),
		ValidationType: event.GetEventType(),
		Success:        true, // 审计事件默认为成功
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		CreatedAt:      event.GetTimestamp(),
	}

	// 如果是验证事件，设置具体的成功状态
	if validationEvent, ok := event.(*TOTPValidationEvent); ok {
		log.Success = validationEvent.Success
		log.ErrorReason = validationEvent.ErrorReason
	}

	return s.repository.LogValidation(ctx, log)
}
