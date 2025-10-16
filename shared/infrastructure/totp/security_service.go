package totp

import (
	"context"
	"fmt"
	"time"
)

// SecurityService TOTP安全服务
type SecurityService struct {
	config     *TOTPConfig
	repository TOTPRepository
	cache      TOTPCache
	audit      *AuditService
}

// NewSecurityService 创建安全服务
func NewSecurityService(
	config *TOTPConfig,
	repository TOTPRepository,
	cache TOTPCache,
	audit *AuditService,
) *SecurityService {
	return &SecurityService{
		config:     config,
		repository: repository,
		cache:      cache,
		audit:      audit,
	}
}

// CheckRateLimit 检查速率限制
func (s *SecurityService) CheckRateLimit(ctx context.Context, userID string) error {
	// 检查用户是否被锁定
	locked, err := s.cache.IsUserLockedOut(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to check lockout status: %w", err)
	}

	if locked {
		return ErrAccountLocked
	}

	// 检查速率限制
	attempts, err := s.cache.GetAttempts(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get attempts: %w", err)
	}

	if attempts >= s.config.MaxAttemptsPerMinute {
		return ErrTOTPRateLimitExceeded
	}

	return nil
}

// RecordFailedAttempt 记录失败尝试
func (s *SecurityService) RecordFailedAttempt(ctx context.Context, userID string, reason string) error {
	clientInfo := GetClientInfo(ctx)

	// 增加尝试次数
	attempts, err := s.cache.IncrementAttempts(ctx, userID, time.Minute)
	if err != nil {
		return fmt.Errorf("failed to increment attempts: %w", err)
	}

	// 检查是否需要锁定账户
	if attempts >= s.config.MaxAttemptsPerMinute*2 { // 超过限制的2倍时锁定
		if err := s.lockAccount(ctx, userID); err != nil {
			// 记录锁定失败，但不返回错误
			s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("failed to lock account: %v", err))
		} else {
			// 记录账户锁定事件
			s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("account locked after %d failed attempts", attempts))
		}
	}

	// 检测异常行为
	if err := s.detectAnomalousActivity(ctx, userID, clientInfo.IP); err != nil {
		// 记录异常检测失败，但不影响主流程
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
			fmt.Sprintf("anomaly detection failed: %v", err))
	}

	return nil
}

// RecordSuccessfulAttempt 记录成功尝试
func (s *SecurityService) RecordSuccessfulAttempt(ctx context.Context, userID string) error {
	// 重置尝试次数
	if err := s.cache.ResetAttempts(ctx, userID); err != nil {
		return fmt.Errorf("failed to reset attempts: %w", err)
	}

	// 移除锁定状态（如果存在）
	if err := s.cache.RemoveUserLockout(ctx, userID); err != nil {
		// 记录但不返回错误
		clientInfo := GetClientInfo(ctx)
		s.audit.LogTOTPValidation(ctx, userID, true, clientInfo.IP, clientInfo.UserAgent,
			fmt.Sprintf("failed to remove lockout: %v", err))
	}

	return nil
}

// lockAccount 锁定账户
func (s *SecurityService) lockAccount(ctx context.Context, userID string) error {
	return s.cache.SetUserLockout(ctx, userID, s.config.LockoutDuration)
}

// UnlockAccount 解锁账户（管理员功能）
func (s *SecurityService) UnlockAccount(ctx context.Context, userID string) error {
	clientInfo := GetClientInfo(ctx)

	if err := s.cache.RemoveUserLockout(ctx, userID); err != nil {
		return fmt.Errorf("failed to unlock account: %w", err)
	}

	if err := s.cache.ResetAttempts(ctx, userID); err != nil {
		return fmt.Errorf("failed to reset attempts: %w", err)
	}

	// 记录解锁事件
	s.audit.LogTOTPValidation(ctx, userID, true, clientInfo.IP, clientInfo.UserAgent,
		"account unlocked by administrator")

	return nil
}

// IsAccountLocked 检查账户是否被锁定
func (s *SecurityService) IsAccountLocked(ctx context.Context, userID string) (bool, error) {
	return s.cache.IsUserLockedOut(ctx, userID)
}

// GetLockoutInfo 获取锁定信息
func (s *SecurityService) GetLockoutInfo(ctx context.Context, userID string) (*LockoutInfo, error) {
	locked, err := s.cache.IsUserLockedOut(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check lockout status: %w", err)
	}

	attempts, err := s.cache.GetAttempts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get attempts: %w", err)
	}

	info := &LockoutInfo{
		UserID:          userID,
		IsLocked:        locked,
		FailedAttempts:  attempts,
		MaxAttempts:     s.config.MaxAttemptsPerMinute,
		LockoutDuration: s.config.LockoutDuration,
	}

	return info, nil
}

// detectAnomalousActivity 检测异常活动
func (s *SecurityService) detectAnomalousActivity(ctx context.Context, userID, clientIP string) error {
	// 检查短时间内的大量失败尝试
	recentFailures, err := s.repository.GetFailedValidationCount(ctx, userID, time.Now().Add(-time.Hour).Unix())
	if err != nil {
		return fmt.Errorf("failed to get recent failures: %w", err)
	}

	if recentFailures > 20 {
		// 触发暴力破解警报
		alert := &SecurityAlert{
			Type:        "BRUTE_FORCE_ATTEMPT",
			Severity:    "CRITICAL",
			Description: fmt.Sprintf("User %s has %d failed attempts in the last hour", userID, recentFailures),
			Timestamp:   time.Now(),
		}

		if err := s.triggerSecurityAlert(ctx, userID, alert); err != nil {
			return fmt.Errorf("failed to trigger security alert: %w", err)
		}
	}

	// 检查来自多个IP的尝试
	if clientIP != "" {
		ipFailures, err := s.repository.GetFailedAttemptsFromIP(ctx, clientIP, 60) // 最近60分钟
		if err != nil {
			return fmt.Errorf("failed to get IP failures: %w", err)
		}

		if ipFailures > 50 {
			// 触发IP异常警报
			alert := &SecurityAlert{
				Type:        "SUSPICIOUS_IP_ACTIVITY",
				Severity:    "HIGH",
				Description: fmt.Sprintf("IP %s has %d failed attempts in the last hour", clientIP, ipFailures),
				Timestamp:   time.Now(),
			}

			if err := s.triggerSecurityAlert(ctx, userID, alert); err != nil {
				return fmt.Errorf("failed to trigger IP alert: %w", err)
			}
		}
	}

	return nil
}

// triggerSecurityAlert 触发安全警报
func (s *SecurityService) triggerSecurityAlert(ctx context.Context, userID string, alert *SecurityAlert) error {
	clientInfo := GetClientInfo(ctx)

	// 记录安全事件
	s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
		fmt.Sprintf("SECURITY_ALERT: %s - %s", alert.Type, alert.Description))

	// 这里可以集成到外部告警系统
	// 例如：发送邮件、Slack通知、写入监控系统等

	return nil
}

// GetSecurityMetrics 获取安全指标
func (s *SecurityService) GetSecurityMetrics(ctx context.Context, timeRange time.Duration) (*SecurityMetrics, error) {
	since := time.Now().Add(-timeRange).Unix()

	metrics := &SecurityMetrics{
		TimeRange: timeRange,
		StartTime: time.Unix(since, 0),
		EndTime:   time.Now(),
	}

	// 这里需要扩展repository接口来获取聚合数据
	// 暂时返回基础指标

	return metrics, nil
}

// AnalyzeUserBehavior 分析用户行为
func (s *SecurityService) AnalyzeUserBehavior(ctx context.Context, userID string, days int) (*UserBehaviorAnalysis, error) {
	// 获取用户最近的验证日志
	logs, err := s.repository.GetValidationLogs(ctx, userID, 1000)
	if err != nil {
		return nil, fmt.Errorf("failed to get validation logs: %w", err)
	}

	analysis := &UserBehaviorAnalysis{
		UserID:    userID,
		Period:    fmt.Sprintf("Last %d days", days),
		Timestamp: time.Now(),
	}

	cutoff := time.Now().AddDate(0, 0, -days)
	ipMap := make(map[string]int)
	hourlyPattern := make(map[int]int) // 小时 -> 尝试次数

	for _, log := range logs {
		if log.CreatedAt.Before(cutoff) {
			continue
		}

		analysis.TotalAttempts++

		if log.Success {
			analysis.SuccessfulAttempts++
		} else {
			analysis.FailedAttempts++
		}

		// 统计IP分布
		if log.ClientIP != "" {
			ipMap[log.ClientIP]++
		}

		// 统计时间模式
		hour := log.CreatedAt.Hour()
		hourlyPattern[hour]++
	}

	analysis.UniqueIPs = len(ipMap)
	analysis.HourlyPattern = hourlyPattern

	if analysis.TotalAttempts > 0 {
		analysis.SuccessRate = float64(analysis.SuccessfulAttempts) / float64(analysis.TotalAttempts) * 100
	}

	// 计算风险评分
	analysis.RiskScore = s.calculateUserRiskScore(analysis)

	return analysis, nil
}

// calculateUserRiskScore 计算用户风险评分
func (s *SecurityService) calculateUserRiskScore(analysis *UserBehaviorAnalysis) int {
	score := 0

	// 基于失败率评分
	if analysis.SuccessRate < 50 {
		score += 30
	} else if analysis.SuccessRate < 80 {
		score += 15
	}

	// 基于IP数量评分
	if analysis.UniqueIPs > 10 {
		score += 25
	} else if analysis.UniqueIPs > 5 {
		score += 10
	}

	// 基于尝试次数评分
	if analysis.TotalAttempts > 100 {
		score += 20
	} else if analysis.TotalAttempts > 50 {
		score += 10
	}

	// 基于失败次数评分
	if analysis.FailedAttempts > 50 {
		score += 25
	} else if analysis.FailedAttempts > 20 {
		score += 10
	}

	if score > 100 {
		score = 100
	}

	return score
}

// CleanupSecurityData 清理安全数据
func (s *SecurityService) CleanupSecurityData(ctx context.Context) error {
	// 清理过期的验证日志
	retentionDays := s.config.GetAuditRetentionDays()
	deleted, err := s.repository.CleanupOldLogs(ctx, retentionDays)
	if err != nil {
		return fmt.Errorf("failed to cleanup old logs: %w", err)
	}

	if deleted > 0 {
		// 记录清理事件
		s.audit.LogTOTPValidation(ctx, "system", true, "", "",
			fmt.Sprintf("cleaned up %d old validation logs", deleted))
	}

	return nil
}

// DetectSuspiciousActivity 检测可疑活动
func (s *SecurityService) DetectSuspiciousActivity(ctx context.Context, userID string) (*SuspiciousActivityReport, error) {
	return s.audit.DetectSuspiciousActivity(ctx, userID)
}

// AnalyzeIPBehavior 分析IP行为
func (s *SecurityService) AnalyzeIPBehavior(ctx context.Context, clientIP string) (*IPBehaviorAnalysis, error) {
	return s.audit.AnalyzeIPBehavior(ctx, clientIP)
}

// LockoutInfo 锁定信息
type LockoutInfo struct {
	UserID          string        `json:"user_id"`
	IsLocked        bool          `json:"is_locked"`
	FailedAttempts  int           `json:"failed_attempts"`
	MaxAttempts     int           `json:"max_attempts"`
	LockoutDuration time.Duration `json:"lockout_duration"`
}

// SecurityMetrics 安全指标
type SecurityMetrics struct {
	TimeRange          time.Duration `json:"time_range"`
	StartTime          time.Time     `json:"start_time"`
	EndTime            time.Time     `json:"end_time"`
	TotalAttempts      int           `json:"total_attempts"`
	SuccessfulAttempts int           `json:"successful_attempts"`
	FailedAttempts     int           `json:"failed_attempts"`
	UniqueUsers        int           `json:"unique_users"`
	UniqueIPs          int           `json:"unique_ips"`
	LockedAccounts     int           `json:"locked_accounts"`
	SecurityAlerts     int           `json:"security_alerts"`
	AverageSuccessRate float64       `json:"average_success_rate"`
}

// UserBehaviorAnalysis 用户行为分析
type UserBehaviorAnalysis struct {
	UserID             string      `json:"user_id"`
	Period             string      `json:"period"`
	Timestamp          time.Time   `json:"timestamp"`
	TotalAttempts      int         `json:"total_attempts"`
	SuccessfulAttempts int         `json:"successful_attempts"`
	FailedAttempts     int         `json:"failed_attempts"`
	UniqueIPs          int         `json:"unique_ips"`
	SuccessRate        float64     `json:"success_rate"`
	RiskScore          int         `json:"risk_score"`
	HourlyPattern      map[int]int `json:"hourly_pattern"`
}
