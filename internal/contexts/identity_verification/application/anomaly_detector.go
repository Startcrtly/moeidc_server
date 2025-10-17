package application

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/logging"
)

// AnomalyDetector 异常检测器
type AnomalyDetector struct {
	config *AuditConfig
	logger logging.Logger

	// 统计数据缓存
	userBehaviorCache   map[string]*UserBehaviorProfile
	ipBehaviorCache     map[string]*IPBehaviorProfile
	operationStatsCache map[string]*OperationStats
}

// UserBehaviorProfile 用户行为画像
type UserBehaviorProfile struct {
	UserID             string         `json:"user_id"`
	TypicalOperations  map[string]int `json:"typical_operations"`
	TypicalTimeRanges  []TimeWindow   `json:"typical_time_ranges"`
	TypicalIPAddresses map[string]int `json:"typical_ip_addresses"`
	TypicalUserAgents  map[string]int `json:"typical_user_agents"`
	AverageSessionTime time.Duration  `json:"average_session_time"`
	LastUpdated        time.Time      `json:"last_updated"`
	TotalOperations    int64          `json:"total_operations"`
	FailureRate        float64        `json:"failure_rate"`
	SensitiveOpCount   int64          `json:"sensitive_op_count"`
}

// IPBehaviorProfile IP行为画像
type IPBehaviorProfile struct {
	IPAddress          string         `json:"ip_address"`
	AssociatedUsers    map[string]int `json:"associated_users"`
	OperationFrequency map[string]int `json:"operation_frequency"`
	FailureRate        float64        `json:"failure_rate"`
	FirstSeen          time.Time      `json:"first_seen"`
	LastSeen           time.Time      `json:"last_seen"`
	TotalOperations    int64          `json:"total_operations"`
	SuspiciousScore    float64        `json:"suspicious_score"`
	GeoLocation        *GeoLocation   `json:"geo_location,omitempty"`
}

// OperationStats 操作统计
type OperationStats struct {
	OperationType    string        `json:"operation_type"`
	AverageFrequency float64       `json:"average_frequency"`
	PeakHours        []int         `json:"peak_hours"`
	TypicalDuration  time.Duration `json:"typical_duration"`
	FailureRate      float64       `json:"failure_rate"`
	LastUpdated      time.Time     `json:"last_updated"`
}

// TimeWindow 时间窗口
type TimeWindow struct {
	StartHour int `json:"start_hour"`
	EndHour   int `json:"end_hour"`
	Frequency int `json:"frequency"`
}

// GeoLocation 地理位置
type GeoLocation struct {
	Country string `json:"country"`
	Region  string `json:"region"`
	City    string `json:"city"`
}

// Anomaly 异常
type Anomaly struct {
	Type        string                 `json:"type"`
	Score       float64                `json:"score"`
	Severity    string                 `json:"severity"`
	Description string                 `json:"description"`
	Reasons     []string               `json:"reasons"`
	Details     map[string]interface{} `json:"details"`
	DetectedAt  time.Time              `json:"detected_at"`
}

// NewAnomalyDetector 创建异常检测器
func NewAnomalyDetector(config *AuditConfig, logger logging.Logger) *AnomalyDetector {
	return &AnomalyDetector{
		config:              config,
		logger:              logger,
		userBehaviorCache:   make(map[string]*UserBehaviorProfile),
		ipBehaviorCache:     make(map[string]*IPBehaviorProfile),
		operationStatsCache: make(map[string]*OperationStats),
	}
}

// DetectAnomaly 检测异常
func (d *AnomalyDetector) DetectAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	anomalies := []*Anomaly{}

	// 用户行为异常检测
	if userAnomaly := d.detectUserBehaviorAnomaly(ctx, auditLog); userAnomaly != nil {
		anomalies = append(anomalies, userAnomaly)
	}

	// IP行为异常检测
	if ipAnomaly := d.detectIPBehaviorAnomaly(ctx, auditLog); ipAnomaly != nil {
		anomalies = append(anomalies, ipAnomaly)
	}

	// 操作频率异常检测
	if freqAnomaly := d.detectOperationFrequencyAnomaly(ctx, auditLog); freqAnomaly != nil {
		anomalies = append(anomalies, freqAnomaly)
	}

	// 时间模式异常检测
	if timeAnomaly := d.detectTimePatternAnomaly(ctx, auditLog); timeAnomaly != nil {
		anomalies = append(anomalies, timeAnomaly)
	}

	// 敏感操作异常检测
	if sensitiveAnomaly := d.detectSensitiveOperationAnomaly(ctx, auditLog); sensitiveAnomaly != nil {
		anomalies = append(anomalies, sensitiveAnomaly)
	}

	// 返回最高分的异常
	if len(anomalies) > 0 {
		highestScoreAnomaly := anomalies[0]
		for _, anomaly := range anomalies[1:] {
			if anomaly.Score > highestScoreAnomaly.Score {
				highestScoreAnomaly = anomaly
			}
		}
		return highestScoreAnomaly
	}

	return nil
}

// AnalyzeActivity 分析可疑活动
func (d *AnomalyDetector) AnalyzeActivity(ctx context.Context, activity *SuspiciousActivity) *Anomaly {
	score := 0.0
	reasons := []string{}

	// 基于活动频率计算分数
	if activity.Frequency > 10 {
		score += 0.3
		reasons = append(reasons, "High frequency activity")
	}

	// 基于风险级别计算分数
	switch activity.RiskLevel {
	case "HIGH":
		score += 0.5
	case "MEDIUM":
		score += 0.3
	case "LOW":
		score += 0.1
	}

	// 基于活动类型计算分数
	if d.isSensitiveActivityType(activity.ActivityType) {
		score += 0.2
		reasons = append(reasons, "Sensitive activity type")
	}

	if score > 0.5 {
		return &Anomaly{
			Type:        "suspicious_activity",
			Score:       score,
			Severity:    d.calculateSeverity(score),
			Description: fmt.Sprintf("Suspicious activity detected: %s", activity.Description),
			Reasons:     reasons,
			Details: map[string]interface{}{
				"activity_id":   activity.ID,
				"activity_type": activity.ActivityType,
				"frequency":     activity.Frequency,
			},
			DetectedAt: time.Now(),
		}
	}

	return nil
}

// detectUserBehaviorAnomaly 检测用户行为异常
func (d *AnomalyDetector) detectUserBehaviorAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	profile := d.getUserBehaviorProfile(auditLog.ActorID)
	if profile == nil {
		// 新用户，创建基础画像
		d.createUserBehaviorProfile(auditLog)
		return nil
	}

	score := 0.0
	reasons := []string{}

	// 检查操作类型异常
	if !d.isTypicalOperation(profile, auditLog.Action) {
		score += 0.3
		reasons = append(reasons, "Unusual operation type for user")
	}

	// 检查IP地址异常
	if !d.isTypicalIP(profile, auditLog.IPAddress) {
		score += 0.4
		reasons = append(reasons, "Unusual IP address for user")
	}

	// 检查User-Agent异常
	if !d.isTypicalUserAgent(profile, auditLog.UserAgent) {
		score += 0.2
		reasons = append(reasons, "Unusual user agent for user")
	}

	// 检查时间模式异常
	if !d.isTypicalTimeRange(profile, auditLog.Timestamp) {
		score += 0.3
		reasons = append(reasons, "Unusual time pattern for user")
	}

	// 更新用户画像
	d.updateUserBehaviorProfile(profile, auditLog)

	if score > 0.5 {
		return &Anomaly{
			Type:        "user_behavior",
			Score:       score,
			Severity:    d.calculateSeverity(score),
			Description: "User behavior anomaly detected",
			Reasons:     reasons,
			Details: map[string]interface{}{
				"user_id":    auditLog.ActorID,
				"action":     auditLog.Action,
				"ip_address": auditLog.IPAddress,
			},
			DetectedAt: time.Now(),
		}
	}

	return nil
}

// detectIPBehaviorAnomaly 检测IP行为异常
func (d *AnomalyDetector) detectIPBehaviorAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	profile := d.getIPBehaviorProfile(auditLog.IPAddress)
	if profile == nil {
		// 新IP，创建基础画像
		d.createIPBehaviorProfile(auditLog)
		return nil
	}

	score := 0.0
	reasons := []string{}

	// 检查用户关联异常（一个IP关联过多用户）
	if len(profile.AssociatedUsers) > d.config.HighRiskIPThreshold {
		score += 0.5
		reasons = append(reasons, "IP associated with too many users")
	}

	// 检查操作频率异常
	recentOps := d.getRecentOperationsFromIP(profile, time.Hour)
	if recentOps > 100 { // 阈值可配置
		score += 0.4
		reasons = append(reasons, "High operation frequency from IP")
	}

	// 检查失败率异常
	if profile.FailureRate > 0.3 {
		score += 0.3
		reasons = append(reasons, "High failure rate from IP")
	}

	// 更新IP画像
	d.updateIPBehaviorProfile(profile, auditLog)

	if score > 0.5 {
		return &Anomaly{
			Type:        "ip_behavior",
			Score:       score,
			Severity:    d.calculateSeverity(score),
			Description: "IP behavior anomaly detected",
			Reasons:     reasons,
			Details: map[string]interface{}{
				"ip_address":       auditLog.IPAddress,
				"associated_users": len(profile.AssociatedUsers),
				"failure_rate":     profile.FailureRate,
			},
			DetectedAt: time.Now(),
		}
	}

	return nil
}

// detectOperationFrequencyAnomaly 检测操作频率异常
func (d *AnomalyDetector) detectOperationFrequencyAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	stats := d.getOperationStats(auditLog.Action)
	if stats == nil {
		// 新操作类型，创建统计
		d.createOperationStats(auditLog)
		return nil
	}

	// 计算当前小时的操作频率
	currentFreq := d.getCurrentHourOperationFrequency(auditLog.ActorID, auditLog.Action)

	// 使用标准差检测异常
	if currentFreq > stats.AverageFrequency+2*d.calculateStandardDeviation(stats) {
		score := math.Min(0.8, (currentFreq-stats.AverageFrequency)/stats.AverageFrequency)

		return &Anomaly{
			Type:        "operation_frequency",
			Score:       score,
			Severity:    d.calculateSeverity(score),
			Description: "Operation frequency anomaly detected",
			Reasons:     []string{"Operation frequency significantly higher than normal"},
			Details: map[string]interface{}{
				"operation":         auditLog.Action,
				"current_frequency": currentFreq,
				"average_frequency": stats.AverageFrequency,
			},
			DetectedAt: time.Now(),
		}
	}

	// 更新操作统计
	d.updateOperationStats(stats, auditLog)

	return nil
}

// detectTimePatternAnomaly 检测时间模式异常
func (d *AnomalyDetector) detectTimePatternAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	hour := auditLog.Timestamp.Hour()

	// 检查是否在非工作时间进行敏感操作
	if d.isSensitiveOperation(auditLog.Action) && (hour < 8 || hour > 18) {
		return &Anomaly{
			Type:        "time_pattern",
			Score:       0.6,
			Severity:    "MEDIUM",
			Description: "Sensitive operation performed outside business hours",
			Reasons:     []string{"Sensitive operation outside business hours"},
			Details: map[string]interface{}{
				"operation": auditLog.Action,
				"hour":      hour,
			},
			DetectedAt: time.Now(),
		}
	}

	// 检查周末敏感操作
	weekday := auditLog.Timestamp.Weekday()
	if d.isSensitiveOperation(auditLog.Action) && (weekday == time.Saturday || weekday == time.Sunday) {
		return &Anomaly{
			Type:        "time_pattern",
			Score:       0.5,
			Severity:    "MEDIUM",
			Description: "Sensitive operation performed on weekend",
			Reasons:     []string{"Sensitive operation on weekend"},
			Details: map[string]interface{}{
				"operation": auditLog.Action,
				"weekday":   weekday.String(),
			},
			DetectedAt: time.Now(),
		}
	}

	return nil
}

// detectSensitiveOperationAnomaly 检测敏感操作异常
func (d *AnomalyDetector) detectSensitiveOperationAnomaly(ctx context.Context, auditLog *domain.AuditLog) *Anomaly {
	if !d.isSensitiveOperation(auditLog.Action) {
		return nil
	}

	// 检查敏感操作频率
	recentSensitiveOps := d.getRecentSensitiveOperations(auditLog.ActorID, time.Hour)
	if recentSensitiveOps > 5 { // 阈值可配置
		return &Anomaly{
			Type:        "sensitive_operation",
			Score:       0.7,
			Severity:    "HIGH",
			Description: "High frequency of sensitive operations",
			Reasons:     []string{"Too many sensitive operations in short time"},
			Details: map[string]interface{}{
				"operation":              auditLog.Action,
				"recent_sensitive_count": recentSensitiveOps,
			},
			DetectedAt: time.Now(),
		}
	}

	return nil
}

// 辅助方法

func (d *AnomalyDetector) getUserBehaviorProfile(userID string) *UserBehaviorProfile {
	return d.userBehaviorCache[userID]
}

func (d *AnomalyDetector) getIPBehaviorProfile(ipAddress string) *IPBehaviorProfile {
	return d.ipBehaviorCache[ipAddress]
}

func (d *AnomalyDetector) getOperationStats(operation string) *OperationStats {
	return d.operationStatsCache[operation]
}

func (d *AnomalyDetector) createUserBehaviorProfile(auditLog *domain.AuditLog) {
	profile := &UserBehaviorProfile{
		UserID:             auditLog.ActorID,
		TypicalOperations:  make(map[string]int),
		TypicalIPAddresses: make(map[string]int),
		TypicalUserAgents:  make(map[string]int),
		LastUpdated:        time.Now(),
		TotalOperations:    1,
	}

	profile.TypicalOperations[auditLog.Action] = 1
	profile.TypicalIPAddresses[auditLog.IPAddress] = 1
	profile.TypicalUserAgents[auditLog.UserAgent] = 1

	d.userBehaviorCache[auditLog.ActorID] = profile
}

func (d *AnomalyDetector) createIPBehaviorProfile(auditLog *domain.AuditLog) {
	profile := &IPBehaviorProfile{
		IPAddress:          auditLog.IPAddress,
		AssociatedUsers:    make(map[string]int),
		OperationFrequency: make(map[string]int),
		FirstSeen:          time.Now(),
		LastSeen:           time.Now(),
		TotalOperations:    1,
	}

	profile.AssociatedUsers[auditLog.ActorID] = 1
	profile.OperationFrequency[auditLog.Action] = 1

	d.ipBehaviorCache[auditLog.IPAddress] = profile
}

func (d *AnomalyDetector) createOperationStats(auditLog *domain.AuditLog) {
	stats := &OperationStats{
		OperationType:    auditLog.Action,
		AverageFrequency: 1.0,
		LastUpdated:      time.Now(),
	}

	d.operationStatsCache[auditLog.Action] = stats
}

func (d *AnomalyDetector) updateUserBehaviorProfile(profile *UserBehaviorProfile, auditLog *domain.AuditLog) {
	profile.TypicalOperations[auditLog.Action]++
	profile.TypicalIPAddresses[auditLog.IPAddress]++
	profile.TypicalUserAgents[auditLog.UserAgent]++
	profile.TotalOperations++
	profile.LastUpdated = time.Now()
}

func (d *AnomalyDetector) updateIPBehaviorProfile(profile *IPBehaviorProfile, auditLog *domain.AuditLog) {
	profile.AssociatedUsers[auditLog.ActorID]++
	profile.OperationFrequency[auditLog.Action]++
	profile.TotalOperations++
	profile.LastSeen = time.Now()
}

func (d *AnomalyDetector) updateOperationStats(stats *OperationStats, auditLog *domain.AuditLog) {
	// 简化的更新逻辑，实际应该基于历史数据计算
	stats.LastUpdated = time.Now()
}

func (d *AnomalyDetector) isTypicalOperation(profile *UserBehaviorProfile, operation string) bool {
	count, exists := profile.TypicalOperations[operation]
	return exists && count > 0
}

func (d *AnomalyDetector) isTypicalIP(profile *UserBehaviorProfile, ipAddress string) bool {
	count, exists := profile.TypicalIPAddresses[ipAddress]
	return exists && count > 0
}

func (d *AnomalyDetector) isTypicalUserAgent(profile *UserBehaviorProfile, userAgent string) bool {
	count, exists := profile.TypicalUserAgents[userAgent]
	return exists && count > 0
}

func (d *AnomalyDetector) isTypicalTimeRange(profile *UserBehaviorProfile, timestamp time.Time) bool {
	hour := timestamp.Hour()
	for _, window := range profile.TypicalTimeRanges {
		if hour >= window.StartHour && hour <= window.EndHour {
			return true
		}
	}
	return len(profile.TypicalTimeRanges) == 0 // 新用户默认允许
}

func (d *AnomalyDetector) isSensitiveOperation(action string) bool {
	for _, sensitiveOp := range d.config.SensitiveOperations {
		if action == sensitiveOp {
			return true
		}
	}
	return false
}

func (d *AnomalyDetector) isSensitiveActivityType(activityType string) bool {
	sensitiveTypes := []string{
		"data_access",
		"privilege_escalation",
		"bulk_operation",
		"system_modification",
	}

	for _, sensitiveType := range sensitiveTypes {
		if strings.Contains(activityType, sensitiveType) {
			return true
		}
	}
	return false
}

func (d *AnomalyDetector) calculateSeverity(score float64) string {
	if score >= 0.8 {
		return "CRITICAL"
	} else if score >= 0.6 {
		return "HIGH"
	} else if score >= 0.4 {
		return "MEDIUM"
	} else {
		return "LOW"
	}
}

func (d *AnomalyDetector) calculateStandardDeviation(stats *OperationStats) float64 {
	// 简化实现，实际应该基于历史数据计算
	return stats.AverageFrequency * 0.2
}

func (d *AnomalyDetector) getCurrentHourOperationFrequency(userID, operation string) float64 {
	// 这里应该查询数据库获取当前小时的操作频率
	// 为了演示，返回模拟数据
	return 1.0
}

func (d *AnomalyDetector) getRecentOperationsFromIP(profile *IPBehaviorProfile, duration time.Duration) int {
	// 这里应该基于时间窗口计算最近的操作数量
	// 为了演示，返回模拟数据
	return int(profile.TotalOperations)
}

func (d *AnomalyDetector) getRecentSensitiveOperations(userID string, duration time.Duration) int {
	// 这里应该查询数据库获取最近的敏感操作数量
	// 为了演示，返回模拟数据
	return 0
}
