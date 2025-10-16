package totp

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
)

// MonitoringService TOTP监控服务
type MonitoringService struct {
	config     *TOTPConfig
	repository TOTPRepository
	cache      TOTPCache
	audit      *AuditService
	security   *SecurityService

	// 内存中的统计数据
	stats      *RuntimeStats
	statsMutex sync.RWMutex
}

// NewMonitoringService 创建监控服务
func NewMonitoringService(
	config *TOTPConfig,
	repository TOTPRepository,
	cache TOTPCache,
	audit *AuditService,
	security *SecurityService,
) *MonitoringService {
	return &MonitoringService{
		config:     config,
		repository: repository,
		cache:      cache,
		audit:      audit,
		security:   security,
		stats:      NewRuntimeStats(),
	}
}

// RecordValidationAttempt 记录验证尝试
func (m *MonitoringService) RecordValidationAttempt(ctx context.Context, userID string, success bool, validationType string) {
	m.statsMutex.Lock()
	defer m.statsMutex.Unlock()

	m.stats.TotalAttempts++

	if success {
		m.stats.SuccessfulAttempts++
	} else {
		m.stats.FailedAttempts++
	}

	switch validationType {
	case string(ValidationTypeTOTPCode):
		m.stats.TOTPAttempts++
	case string(ValidationTypeRecoveryCode):
		m.stats.RecoveryCodeAttempts++
	}

	// 更新用户统计
	if _, exists := m.stats.UserStats[userID]; !exists {
		m.stats.UserStats[userID] = &UserStats{}
	}

	userStats := m.stats.UserStats[userID]
	userStats.TotalAttempts++

	if success {
		userStats.SuccessfulAttempts++
		userStats.LastSuccessAt = time.Now()
	} else {
		userStats.FailedAttempts++
		userStats.LastFailureAt = time.Now()
	}

	// 更新每小时统计
	hour := time.Now().Hour()
	if _, exists := m.stats.HourlyStats[hour]; !exists {
		m.stats.HourlyStats[hour] = &HourlyStats{}
	}

	hourlyStats := m.stats.HourlyStats[hour]
	hourlyStats.TotalAttempts++

	if success {
		hourlyStats.SuccessfulAttempts++
	} else {
		hourlyStats.FailedAttempts++
	}
}

// GetRuntimeStats 获取运行时统计
func (m *MonitoringService) GetRuntimeStats() *RuntimeStats {
	m.statsMutex.RLock()
	defer m.statsMutex.RUnlock()

	// 深拷贝统计数据
	stats := &RuntimeStats{
		StartTime:            m.stats.StartTime,
		TotalAttempts:        m.stats.TotalAttempts,
		SuccessfulAttempts:   m.stats.SuccessfulAttempts,
		FailedAttempts:       m.stats.FailedAttempts,
		TOTPAttempts:         m.stats.TOTPAttempts,
		RecoveryCodeAttempts: m.stats.RecoveryCodeAttempts,
		UserStats:            make(map[string]*UserStats),
		HourlyStats:          make(map[int]*HourlyStats),
	}

	// 复制用户统计
	for userID, userStat := range m.stats.UserStats {
		stats.UserStats[userID] = &UserStats{
			TotalAttempts:      userStat.TotalAttempts,
			SuccessfulAttempts: userStat.SuccessfulAttempts,
			FailedAttempts:     userStat.FailedAttempts,
			LastSuccessAt:      userStat.LastSuccessAt,
			LastFailureAt:      userStat.LastFailureAt,
		}
	}

	// 复制每小时统计
	for hour, hourlyStat := range m.stats.HourlyStats {
		stats.HourlyStats[hour] = &HourlyStats{
			TotalAttempts:      hourlyStat.TotalAttempts,
			SuccessfulAttempts: hourlyStat.SuccessfulAttempts,
			FailedAttempts:     hourlyStat.FailedAttempts,
		}
	}

	// 计算成功率
	if stats.TotalAttempts > 0 {
		stats.SuccessRate = float64(stats.SuccessfulAttempts) / float64(stats.TotalAttempts) * 100
	}

	return stats
}

// GetTOTPUsageStats 获取TOTP使用统计
func (m *MonitoringService) GetTOTPUsageStats(ctx context.Context, days int) (*TOTPUsageStats, error) {
	since := time.Now().AddDate(0, 0, -days).Unix()

	stats := &TOTPUsageStats{
		Period:    fmt.Sprintf("Last %d days", days),
		StartDate: time.Unix(since, 0),
		EndDate:   time.Now(),
	}

	// 获取总用户数
	totalUsers, err := m.repository.CountTOTPUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count TOTP users: %w", err)
	}
	stats.TotalTOTPUsers = int(totalUsers)

	// 获取启用TOTP的用户列表
	users, err := m.repository.GetTOTPUsers(ctx, 1000, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to get TOTP users: %w", err)
	}

	activeUsers := 0
	for _, user := range users {
		if user.Enabled {
			stats.EnabledUsers++

			// 检查是否在统计期间内有活动
			if user.LastUsedAt != nil && user.LastUsedAt.After(time.Unix(since, 0)) {
				activeUsers++
			}
		} else {
			stats.DisabledUsers++
		}
	}
	stats.ActiveUsers = activeUsers

	// 计算采用率
	if stats.TotalTOTPUsers > 0 {
		stats.AdoptionRate = float64(stats.EnabledUsers) / float64(stats.TotalTOTPUsers) * 100
	}

	return stats, nil
}

// GetSuccessRateMetrics 获取成功率指标
func (m *MonitoringService) GetSuccessRateMetrics(ctx context.Context, timeRange time.Duration) (*SuccessRateMetrics, error) {
	since := time.Now().Add(-timeRange).Unix()

	metrics := &SuccessRateMetrics{
		TimeRange: timeRange,
		StartTime: time.Unix(since, 0),
		EndTime:   time.Now(),
	}

	// 这里需要扩展repository接口来获取聚合统计
	// 暂时使用现有方法的组合

	// 获取所有用户的验证日志进行统计
	// 注意：这在生产环境中可能需要优化，使用数据库聚合查询

	return metrics, nil
}

// GenerateSecurityReport 生成安全报告
func (m *MonitoringService) GenerateSecurityReport(ctx context.Context, timeRange time.Duration) (*SecurityReport, error) {
	report := &SecurityReport{
		GeneratedAt: time.Now(),
		TimeRange:   timeRange,
		StartTime:   time.Now().Add(-timeRange),
		EndTime:     time.Now(),
	}

	// 获取安全指标
	securityMetrics, err := m.security.GetSecurityMetrics(ctx, timeRange)
	if err != nil {
		return nil, fmt.Errorf("failed to get security metrics: %w", err)
	}
	report.SecurityMetrics = securityMetrics

	// 获取运行时统计
	runtimeStats := m.GetRuntimeStats()
	report.RuntimeStats = runtimeStats

	// 分析趋势
	report.Trends = m.analyzeTrends(runtimeStats)

	// 生成建议
	report.Recommendations = m.generateRecommendations(securityMetrics, runtimeStats)

	return report, nil
}

// GetPrometheusMetrics 获取Prometheus格式的指标
func (m *MonitoringService) GetPrometheusMetrics(ctx context.Context) (string, error) {
	m.statsMutex.RLock()
	defer m.statsMutex.RUnlock()

	// 获取数据库统计信息
	dbStats, err := m.getDetailedDatabaseStats(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get database stats: %w", err)
	}

	// 获取安全指标
	securityMetrics, err := m.security.GetSecurityMetrics(ctx, time.Hour*24)
	if err != nil {
		return "", fmt.Errorf("failed to get security metrics: %w", err)
	}

	metrics := fmt.Sprintf(`# HELP totp_total_attempts_total Total number of TOTP validation attempts
# TYPE totp_total_attempts_total counter
totp_total_attempts_total %d

# HELP totp_successful_attempts_total Total number of successful TOTP validations
# TYPE totp_successful_attempts_total counter
totp_successful_attempts_total %d

# HELP totp_failed_attempts_total Total number of failed TOTP validations
# TYPE totp_failed_attempts_total counter
totp_failed_attempts_total %d

# HELP totp_success_rate Current TOTP validation success rate (percentage)
# TYPE totp_success_rate gauge
totp_success_rate %.2f

# HELP totp_active_users Number of users with TOTP enabled
# TYPE totp_active_users gauge
totp_active_users %d

# HELP totp_total_users Total number of users with TOTP configured
# TYPE totp_total_users gauge
totp_total_users %d

# HELP totp_enabled_users Number of users with TOTP enabled
# TYPE totp_enabled_users gauge
totp_enabled_users %d

# HELP totp_disabled_users Number of users with TOTP disabled
# TYPE totp_disabled_users gauge
totp_disabled_users %d

# HELP totp_uptime_seconds Service uptime in seconds
# TYPE totp_uptime_seconds gauge
totp_uptime_seconds %.0f

# HELP totp_recovery_codes_used_total Total number of recovery codes used
# TYPE totp_recovery_codes_used_total counter
totp_recovery_codes_used_total %d

# HELP totp_security_alerts_total Total number of security alerts
# TYPE totp_security_alerts_total counter
totp_security_alerts_total %d

# HELP totp_locked_accounts_total Total number of locked accounts
# TYPE totp_locked_accounts_total gauge
totp_locked_accounts_total %d

# HELP totp_validation_duration_seconds Average validation duration in seconds
# TYPE totp_validation_duration_seconds gauge
totp_validation_duration_seconds %.6f
`,
		m.stats.TotalAttempts,
		m.stats.SuccessfulAttempts,
		m.stats.FailedAttempts,
		m.calculateSuccessRate(),
		len(m.stats.UserStats),
		dbStats.TotalUsers,
		dbStats.EnabledUsers,
		dbStats.DisabledUsers,
		time.Since(m.stats.StartTime).Seconds(),
		m.stats.RecoveryCodeAttempts,
		securityMetrics.SecurityAlerts,
		securityMetrics.LockedAccounts,
		m.calculateAverageValidationDuration(),
	)

	// 添加每小时统计
	for hour, stats := range m.stats.HourlyStats {
		metrics += fmt.Sprintf(`
# HELP totp_hourly_attempts_total TOTP attempts by hour
# TYPE totp_hourly_attempts_total counter
totp_hourly_attempts_total{hour="%d"} %d

# HELP totp_hourly_success_rate Success rate by hour
# TYPE totp_hourly_success_rate gauge
totp_hourly_success_rate{hour="%d"} %.2f
`, hour, stats.TotalAttempts, hour, m.calculateHourlySuccessRate(stats))
	}

	// 添加验证类型统计
	metrics += fmt.Sprintf(`
# HELP totp_code_attempts_total TOTP code validation attempts
# TYPE totp_code_attempts_total counter
totp_code_attempts_total %d

# HELP totp_recovery_attempts_total Recovery code validation attempts
# TYPE totp_recovery_attempts_total counter
totp_recovery_attempts_total %d
`, m.stats.TOTPAttempts, m.stats.RecoveryCodeAttempts)

	// 添加用户活动指标
	activeUsers24h := m.countActiveUsers(24 * time.Hour)
	activeUsers7d := m.countActiveUsers(7 * 24 * time.Hour)

	metrics += fmt.Sprintf(`
# HELP totp_active_users_24h Users active in last 24 hours
# TYPE totp_active_users_24h gauge
totp_active_users_24h %d

# HELP totp_active_users_7d Users active in last 7 days
# TYPE totp_active_users_7d gauge
totp_active_users_7d %d
`, activeUsers24h, activeUsers7d)

	return metrics, nil
}

// StartPeriodicReporting 启动定期报告
func (m *MonitoringService) StartPeriodicReporting(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := m.generatePeriodicReport(ctx); err != nil {
				// 记录错误但继续运行
				fmt.Printf("Failed to generate periodic report: %v\n", err)
			}
		}
	}
}

// generatePeriodicReport 生成定期报告
func (m *MonitoringService) generatePeriodicReport(ctx context.Context) error {
	// 生成每小时报告
	report, err := m.GenerateSecurityReport(ctx, time.Hour)
	if err != nil {
		return fmt.Errorf("failed to generate security report: %w", err)
	}

	// 检查是否有需要关注的异常
	if report.SecurityMetrics.SecurityAlerts > 0 {
		// 触发告警
		alert := &SecurityAlert{
			Type:        "PERIODIC_SECURITY_ALERT",
			Severity:    "MEDIUM",
			Description: fmt.Sprintf("Found %d security alerts in the last hour", report.SecurityMetrics.SecurityAlerts),
			Timestamp:   time.Now(),
		}

		// 这里可以发送到外部告警系统
		_ = alert
	}

	// 清理过期数据
	if err := m.security.CleanupSecurityData(ctx); err != nil {
		return fmt.Errorf("failed to cleanup security data: %w", err)
	}

	return nil
}

// analyzeTrends 分析趋势
func (m *MonitoringService) analyzeTrends(stats *RuntimeStats) []string {
	trends := make([]string, 0)

	// 分析成功率趋势
	if stats.SuccessRate < 80 {
		trends = append(trends, "Low success rate detected - investigate authentication issues")
	}

	// 分析失败尝试趋势
	if stats.FailedAttempts > stats.SuccessfulAttempts {
		trends = append(trends, "High failure rate - possible security threat or user experience issues")
	}

	// 分析用户活动
	activeUsers := 0
	for _, userStat := range stats.UserStats {
		if !userStat.LastSuccessAt.IsZero() && time.Since(userStat.LastSuccessAt) < 24*time.Hour {
			activeUsers++
		}
	}

	if activeUsers < len(stats.UserStats)/2 {
		trends = append(trends, "Low user activity - consider user engagement strategies")
	}

	return trends
}

// generateRecommendations 生成建议
func (m *MonitoringService) generateRecommendations(securityMetrics *SecurityMetrics, runtimeStats *RuntimeStats) []string {
	recommendations := make([]string, 0)

	// 基于安全指标的建议
	if securityMetrics.SecurityAlerts > 10 {
		recommendations = append(recommendations, "High number of security alerts - review security policies")
	}

	if securityMetrics.LockedAccounts > 5 {
		recommendations = append(recommendations, "Multiple locked accounts - consider user education or policy adjustment")
	}

	// 基于运行时统计的建议
	if runtimeStats.SuccessRate < 90 {
		recommendations = append(recommendations, "Success rate below 90% - investigate user experience issues")
	}

	if len(runtimeStats.UserStats) > 0 {
		highFailureUsers := 0
		for _, userStat := range runtimeStats.UserStats {
			if userStat.FailedAttempts > userStat.SuccessfulAttempts*2 {
				highFailureUsers++
			}
		}

		if highFailureUsers > len(runtimeStats.UserStats)/10 {
			recommendations = append(recommendations, "Many users with high failure rates - consider additional user support")
		}
	}

	return recommendations
}

// calculateSuccessRate 计算成功率
func (m *MonitoringService) calculateSuccessRate() float64 {
	if m.stats.TotalAttempts == 0 {
		return 0
	}
	return float64(m.stats.SuccessfulAttempts) / float64(m.stats.TotalAttempts) * 100
}

// calculateHourlySuccessRate 计算每小时成功率
func (m *MonitoringService) calculateHourlySuccessRate(stats *HourlyStats) float64 {
	if stats.TotalAttempts == 0 {
		return 0
	}
	return float64(stats.SuccessfulAttempts) / float64(stats.TotalAttempts) * 100
}

// calculateAverageValidationDuration 计算平均验证时长
func (m *MonitoringService) calculateAverageValidationDuration() float64 {
	// 这里可以添加实际的验证时长统计
	// 暂时返回一个估算值
	return 0.05 // 50ms
}

// countActiveUsers 统计活跃用户数
func (m *MonitoringService) countActiveUsers(duration time.Duration) int {
	cutoff := time.Now().Add(-duration)
	activeCount := 0

	for _, userStat := range m.stats.UserStats {
		if !userStat.LastSuccessAt.IsZero() && userStat.LastSuccessAt.After(cutoff) {
			activeCount++
		}
	}

	return activeCount
}

// getDetailedDatabaseStats 获取详细的数据库统计信息
func (m *MonitoringService) getDetailedDatabaseStats(ctx context.Context) (*DatabaseStats, error) {
	totalUsers, err := m.repository.CountTOTPUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to count total users: %w", err)
	}

	users, err := m.repository.GetTOTPUsers(ctx, 10000, 0) // 获取所有用户
	if err != nil {
		return nil, fmt.Errorf("failed to get TOTP users: %w", err)
	}

	enabledUsers := 0
	disabledUsers := 0

	for _, user := range users {
		if user.Enabled {
			enabledUsers++
		} else {
			disabledUsers++
		}
	}

	return &DatabaseStats{
		TotalUsers:    int(totalUsers),
		EnabledUsers:  enabledUsers,
		DisabledUsers: disabledUsers,
	}, nil
}

// ResetStats 重置统计数据
func (m *MonitoringService) ResetStats() {
	m.statsMutex.Lock()
	defer m.statsMutex.Unlock()

	m.stats = NewRuntimeStats()
}

// RuntimeStats 运行时统计
type RuntimeStats struct {
	StartTime            time.Time             `json:"start_time"`
	TotalAttempts        int                   `json:"total_attempts"`
	SuccessfulAttempts   int                   `json:"successful_attempts"`
	FailedAttempts       int                   `json:"failed_attempts"`
	TOTPAttempts         int                   `json:"totp_attempts"`
	RecoveryCodeAttempts int                   `json:"recovery_code_attempts"`
	SuccessRate          float64               `json:"success_rate"`
	UserStats            map[string]*UserStats `json:"user_stats"`
	HourlyStats          map[int]*HourlyStats  `json:"hourly_stats"`
}

// UserStats 用户统计
type UserStats struct {
	TotalAttempts      int       `json:"total_attempts"`
	SuccessfulAttempts int       `json:"successful_attempts"`
	FailedAttempts     int       `json:"failed_attempts"`
	LastSuccessAt      time.Time `json:"last_success_at"`
	LastFailureAt      time.Time `json:"last_failure_at"`
}

// HourlyStats 每小时统计
type HourlyStats struct {
	TotalAttempts      int `json:"total_attempts"`
	SuccessfulAttempts int `json:"successful_attempts"`
	FailedAttempts     int `json:"failed_attempts"`
}

// TOTPUsageStats TOTP使用统计
type TOTPUsageStats struct {
	Period         string    `json:"period"`
	StartDate      time.Time `json:"start_date"`
	EndDate        time.Time `json:"end_date"`
	TotalTOTPUsers int       `json:"total_totp_users"`
	EnabledUsers   int       `json:"enabled_users"`
	DisabledUsers  int       `json:"disabled_users"`
	ActiveUsers    int       `json:"active_users"`
	AdoptionRate   float64   `json:"adoption_rate"`
}

// SuccessRateMetrics 成功率指标
type SuccessRateMetrics struct {
	TimeRange           time.Duration `json:"time_range"`
	StartTime           time.Time     `json:"start_time"`
	EndTime             time.Time     `json:"end_time"`
	OverallSuccessRate  float64       `json:"overall_success_rate"`
	TOTPSuccessRate     float64       `json:"totp_success_rate"`
	RecoverySuccessRate float64       `json:"recovery_success_rate"`
	TrendDirection      string        `json:"trend_direction"` // "up", "down", "stable"
}

// SecurityReport 安全报告
type SecurityReport struct {
	GeneratedAt     time.Time        `json:"generated_at"`
	TimeRange       time.Duration    `json:"time_range"`
	StartTime       time.Time        `json:"start_time"`
	EndTime         time.Time        `json:"end_time"`
	SecurityMetrics *SecurityMetrics `json:"security_metrics"`
	RuntimeStats    *RuntimeStats    `json:"runtime_stats"`
	Trends          []string         `json:"trends"`
	Recommendations []string         `json:"recommendations"`
}

// NewRuntimeStats 创建新的运行时统计
func NewRuntimeStats() *RuntimeStats {
	return &RuntimeStats{
		StartTime:   time.Now(),
		UserStats:   make(map[string]*UserStats),
		HourlyStats: make(map[int]*HourlyStats),
	}
}

// DatabaseStats 数据库统计信息
type DatabaseStats struct {
	TotalUsers    int `json:"total_users"`
	EnabledUsers  int `json:"enabled_users"`
	DisabledUsers int `json:"disabled_users"`
}

// MetricsSnapshot 指标快照
type MetricsSnapshot struct {
	Timestamp       time.Time        `json:"timestamp"`
	RuntimeStats    *RuntimeStats    `json:"runtime_stats"`
	DatabaseStats   *DatabaseStats   `json:"database_stats"`
	SecurityMetrics *SecurityMetrics `json:"security_metrics"`
	SystemMetrics   *SystemMetrics   `json:"system_metrics"`
}

// SystemMetrics 系统指标
type SystemMetrics struct {
	MemoryUsageMB   uint64  `json:"memory_usage_mb"`
	GoroutineCount  int     `json:"goroutine_count"`
	GCPauseMs       float64 `json:"gc_pause_ms"`
	CPUUsagePercent float64 `json:"cpu_usage_percent"`
}

// AlertRule 告警规则
type AlertRule struct {
	Name        string                      `json:"name"`
	Description string                      `json:"description"`
	Condition   func(*MetricsSnapshot) bool `json:"-"`
	Severity    AlertSeverity               `json:"severity"`
	Enabled     bool                        `json:"enabled"`
}

// AlertSeverity 告警严重程度
type AlertSeverity string

const (
	AlertSeverityLow      AlertSeverity = "low"
	AlertSeverityMedium   AlertSeverity = "medium"
	AlertSeverityHigh     AlertSeverity = "high"
	AlertSeverityCritical AlertSeverity = "critical"
)

// AlertManager 告警管理器
type AlertManager struct {
	config     *TOTPConfig
	monitoring *MonitoringService
	channels   []AlertChannel
}

// AlertChannel 告警通道接口
type AlertChannel interface {
	SendAlert(ctx context.Context, alert *SecurityAlert) error
	GetChannelType() string
}

// NewAlertManager 创建告警管理器
func NewAlertManager(config *TOTPConfig, monitoring *MonitoringService) *AlertManager {
	return &AlertManager{
		config:     config,
		monitoring: monitoring,
		channels:   make([]AlertChannel, 0),
	}
}

// AddChannel 添加告警通道
func (am *AlertManager) AddChannel(channel AlertChannel) {
	am.channels = append(am.channels, channel)
}

// SendAlert 发送告警
func (am *AlertManager) SendAlert(ctx context.Context, alert *SecurityAlert) error {
	for _, channel := range am.channels {
		if err := channel.SendAlert(ctx, alert); err != nil {
			// 记录错误但继续尝试其他通道
			fmt.Printf("Failed to send alert via %s: %v\n", channel.GetChannelType(), err)
		}
	}
	return nil
}

// LogAlertChannel 日志告警通道
type LogAlertChannel struct{}

// SendAlert 发送告警到日志
func (lac *LogAlertChannel) SendAlert(ctx context.Context, alert *SecurityAlert) error {
	fmt.Printf("[SECURITY_ALERT] %s - %s: %s\n",
		alert.Severity, alert.Type, alert.Description)
	return nil
}

// GetChannelType 获取通道类型
func (lac *LogAlertChannel) GetChannelType() string {
	return "log"
}

// GetMetricsSnapshot 获取指标快照
func (m *MonitoringService) GetMetricsSnapshot(ctx context.Context) (*MetricsSnapshot, error) {
	runtimeStats := m.GetRuntimeStats()

	dbStats, err := m.getDetailedDatabaseStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get database stats: %w", err)
	}

	securityMetrics, err := m.security.GetSecurityMetrics(ctx, time.Hour*24)
	if err != nil {
		return nil, fmt.Errorf("failed to get security metrics: %w", err)
	}

	systemMetrics := m.getSystemMetrics()

	return &MetricsSnapshot{
		Timestamp:       time.Now(),
		RuntimeStats:    runtimeStats,
		DatabaseStats:   dbStats,
		SecurityMetrics: securityMetrics,
		SystemMetrics:   systemMetrics,
	}, nil
}

// getSystemMetrics 获取系统指标
func (m *MonitoringService) getSystemMetrics() *SystemMetrics {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	return &SystemMetrics{
		MemoryUsageMB:   memStats.Alloc / 1024 / 1024,
		GoroutineCount:  runtime.NumGoroutine(),
		GCPauseMs:       float64(memStats.PauseNs[(memStats.NumGC+255)%256]) / 1000000,
		CPUUsagePercent: 0, // 需要额外的CPU监控库来实现
	}
}

// GetDetailedUsageStats 获取详细使用统计
func (m *MonitoringService) GetDetailedUsageStats(ctx context.Context, timeRange time.Duration) (*DetailedUsageStats, error) {
	since := time.Now().Add(-timeRange)

	stats := &DetailedUsageStats{
		TimeRange: timeRange,
		StartTime: since,
		EndTime:   time.Now(),
	}

	// 获取总体统计
	runtimeStats := m.GetRuntimeStats()
	stats.TotalAttempts = runtimeStats.TotalAttempts
	stats.SuccessfulAttempts = runtimeStats.SuccessfulAttempts
	stats.FailedAttempts = runtimeStats.FailedAttempts
	stats.SuccessRate = runtimeStats.SuccessRate

	// 获取用户分布统计
	stats.UserDistribution = m.getUserDistributionStats(runtimeStats)

	// 获取时间分布统计
	stats.TimeDistribution = m.getTimeDistributionStats(runtimeStats)

	// 获取验证类型分布
	stats.ValidationTypeDistribution = map[string]int{
		"totp_code":     runtimeStats.TOTPAttempts,
		"recovery_code": runtimeStats.RecoveryCodeAttempts,
	}

	return stats, nil
}

// getUserDistributionStats 获取用户分布统计
func (m *MonitoringService) getUserDistributionStats(runtimeStats *RuntimeStats) map[string]int {
	distribution := map[string]int{
		"high_activity":   0, // >10 attempts
		"medium_activity": 0, // 3-10 attempts
		"low_activity":    0, // 1-2 attempts
		"no_activity":     0, // 0 attempts
	}

	for _, userStat := range runtimeStats.UserStats {
		switch {
		case userStat.TotalAttempts > 10:
			distribution["high_activity"]++
		case userStat.TotalAttempts >= 3:
			distribution["medium_activity"]++
		case userStat.TotalAttempts > 0:
			distribution["low_activity"]++
		default:
			distribution["no_activity"]++
		}
	}

	return distribution
}

// getTimeDistributionStats 获取时间分布统计
func (m *MonitoringService) getTimeDistributionStats(runtimeStats *RuntimeStats) map[string]int {
	distribution := make(map[string]int)

	for hour, stats := range runtimeStats.HourlyStats {
		timeSlot := fmt.Sprintf("%02d:00", hour)
		distribution[timeSlot] = stats.TotalAttempts
	}

	return distribution
}

// StartAlertMonitoring 启动告警监控
func (m *MonitoringService) StartAlertMonitoring(ctx context.Context, interval time.Duration) {
	alertManager := NewAlertManager(m.config, m)

	// 添加默认告警通道
	alertManager.AddChannel(&LogAlertChannel{})

	// 定义告警规则
	rules := m.getDefaultAlertRules()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			snapshot, err := m.GetMetricsSnapshot(ctx)
			if err != nil {
				fmt.Printf("Failed to get metrics snapshot: %v\n", err)
				continue
			}

			// 检查告警规则
			for _, rule := range rules {
				if rule.Enabled && rule.Condition(snapshot) {
					alert := &SecurityAlert{
						Type:        rule.Name,
						Severity:    string(rule.Severity),
						Description: rule.Description,
						Timestamp:   time.Now(),
						Metadata: map[string]interface{}{
							"snapshot": snapshot,
						},
					}

					if err := alertManager.SendAlert(ctx, alert); err != nil {
						fmt.Printf("Failed to send alert: %v\n", err)
					}
				}
			}
		}
	}
}

// getDefaultAlertRules 获取默认告警规则
func (m *MonitoringService) getDefaultAlertRules() []*AlertRule {
	return []*AlertRule{
		{
			Name:        "LOW_SUCCESS_RATE",
			Description: "TOTP validation success rate is below 80%",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.RuntimeStats.SuccessRate < 80 && snapshot.RuntimeStats.TotalAttempts > 10
			},
			Severity: AlertSeverityMedium,
			Enabled:  true,
		},
		{
			Name:        "HIGH_FAILURE_RATE",
			Description: "High number of failed TOTP validation attempts",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.RuntimeStats.FailedAttempts > snapshot.RuntimeStats.SuccessfulAttempts*2 &&
					snapshot.RuntimeStats.TotalAttempts > 20
			},
			Severity: AlertSeverityHigh,
			Enabled:  true,
		},
		{
			Name:        "SECURITY_ALERTS_SPIKE",
			Description: "Unusual number of security alerts detected",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.SecurityMetrics.SecurityAlerts > 50
			},
			Severity: AlertSeverityCritical,
			Enabled:  true,
		},
		{
			Name:        "MULTIPLE_LOCKED_ACCOUNTS",
			Description: "Multiple user accounts are locked due to failed attempts",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.SecurityMetrics.LockedAccounts > 10
			},
			Severity: AlertSeverityHigh,
			Enabled:  true,
		},
		{
			Name:        "HIGH_MEMORY_USAGE",
			Description: "TOTP service memory usage is high",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.SystemMetrics.MemoryUsageMB > 500 // 500MB threshold
			},
			Severity: AlertSeverityMedium,
			Enabled:  true,
		},
		{
			Name:        "GOROUTINE_LEAK",
			Description: "Potential goroutine leak detected",
			Condition: func(snapshot *MetricsSnapshot) bool {
				return snapshot.SystemMetrics.GoroutineCount > 1000
			},
			Severity: AlertSeverityHigh,
			Enabled:  true,
		},
	}
}

// GetHealthStatus 获取健康状态
func (m *MonitoringService) GetHealthStatus(ctx context.Context) (*HealthStatus, error) {
	snapshot, err := m.GetMetricsSnapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get metrics snapshot: %w", err)
	}

	status := &HealthStatus{
		Status:    "healthy",
		Timestamp: time.Now(),
		Checks:    make(map[string]string),
	}

	// 检查成功率
	if snapshot.RuntimeStats.SuccessRate < 90 && snapshot.RuntimeStats.TotalAttempts > 10 {
		status.Status = "warning"
		status.Checks["success_rate"] = fmt.Sprintf("Success rate is %.2f%%, below 90%%", snapshot.RuntimeStats.SuccessRate)
	} else {
		status.Checks["success_rate"] = "OK"
	}

	// 检查安全告警
	if snapshot.SecurityMetrics.SecurityAlerts > 20 {
		status.Status = "unhealthy"
		status.Checks["security_alerts"] = fmt.Sprintf("High number of security alerts: %d", snapshot.SecurityMetrics.SecurityAlerts)
	} else {
		status.Checks["security_alerts"] = "OK"
	}

	// 检查锁定账户
	if snapshot.SecurityMetrics.LockedAccounts > 5 {
		if status.Status == "healthy" {
			status.Status = "warning"
		}
		status.Checks["locked_accounts"] = fmt.Sprintf("Multiple locked accounts: %d", snapshot.SecurityMetrics.LockedAccounts)
	} else {
		status.Checks["locked_accounts"] = "OK"
	}

	// 检查内存使用
	if snapshot.SystemMetrics.MemoryUsageMB > 1000 {
		status.Status = "unhealthy"
		status.Checks["memory_usage"] = fmt.Sprintf("High memory usage: %d MB", snapshot.SystemMetrics.MemoryUsageMB)
	} else {
		status.Checks["memory_usage"] = "OK"
	}

	return status, nil
}

// DetailedUsageStats 详细使用统计
type DetailedUsageStats struct {
	TimeRange                  time.Duration  `json:"time_range"`
	StartTime                  time.Time      `json:"start_time"`
	EndTime                    time.Time      `json:"end_time"`
	TotalAttempts              int            `json:"total_attempts"`
	SuccessfulAttempts         int            `json:"successful_attempts"`
	FailedAttempts             int            `json:"failed_attempts"`
	SuccessRate                float64        `json:"success_rate"`
	UserDistribution           map[string]int `json:"user_distribution"`
	TimeDistribution           map[string]int `json:"time_distribution"`
	ValidationTypeDistribution map[string]int `json:"validation_type_distribution"`
}

// HealthStatus 健康状态
type HealthStatus struct {
	Status    string            `json:"status"`
	Timestamp time.Time         `json:"timestamp"`
	Checks    map[string]string `json:"checks"`
}
