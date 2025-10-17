package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/logging"
)

// AlertManager 告警管理器
type AlertManager struct {
	config         *AuditConfig
	logger         logging.Logger
	alertChannels  map[string]AlertChannel
	alertRules     []*AlertRule
	alertHistory   map[string]*AlertHistory
}

// AlertChannel 告警通道接口
type AlertChannel interface {
	SendAlert(ctx context.Context, alert *Alert) error
	GetChannelType() string
	IsEnabled() bool
}

// AlertRule 告警规则
type AlertRule struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Condition   AlertCondition         `json:"condition"`
	Severity    string                 `json:"severity"`
	Enabled     bool                   `json:"enabled"`
	Channels    []string               `json:"channels"`
	Throttle    time.Duration          `json:"throttle"`
	Metadata    map[string]interface{} `json:"metadata"`
}

// AlertCondition 告警条件
type AlertCondition struct {
	Type      string                 `json:"type"`
	Threshold interface{}            `json:"threshold"`
	TimeWindow time.Duration         `json:"time_window"`
	Filters   map[string]interface{} `json:"filters"`
}

// Alert 告警
type Alert struct {
	ID          string                 `json:"id"`
	RuleID      string                 `json:"rule_id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Severity    string                 `json:"severity"`
	Source      string                 `json:"source"`
	Details     map[string]interface{} `json:"details"`
	CreatedAt   time.Time              `json:"created_at"`
	Status      string                 `json:"status"`
	AckedBy     string                 `json:"acked_by,omitempty"`
	AckedAt     *time.Time             `json:"acked_at,omitempty"`
}

// AlertHistory 告警历史
type AlertHistory struct {
	RuleID      string    `json:"rule_id"`
	LastAlert   time.Time `json:"last_alert"`
	AlertCount  int       `json:"alert_count"`
	LastThrottle time.Time `json:"last_throttle"`
}

// NewAlertManager 创建告警管理器
func NewAlertManager(config *AuditConfig, logger logging.Logger) *AlertManager {
	manager := &AlertManager{
		config:        config,
		logger:        logger,
		alertChannels: make(map[string]AlertChannel),
		alertHistory:  make(map[string]*AlertHistory),
	}

	// 初始化默认告警规则
	manager.initializeDefaultRules()

	// 初始化告警通道
	manager.initializeAlertChannels()

	return manager
}

// initializeDefaultRules 初始化默认告警规则
func (am *AlertManager) initializeDefaultRules() {
	am.alertRules = []*AlertRule{
		{
			ID:          "failed_attempts_high",
			Name:        "High Failed Attempts",
			Description: "Too many failed authentication attempts",
			Condition: AlertCondition{
				Type:       "threshold",
				Threshold:  am.config.AlertThresholds.FailedAttemptsPerHour,
				TimeWindow: time.Hour,
			},
			Severity: "HIGH",
			Enabled:  true,
			Channels: []string{"log", "email"},
			Throttle: 15 * time.Minute,
		},
		{
			ID:          "sensitive_ops_high",
			Name:        "High Sensitive Operations",
			Description: "Too many sensitive operations in short time",
			Condition: AlertCondition{
				Type:       "threshold",
				Threshold:  am.config.AlertThresholds.SensitiveOpsPerHour,
				TimeWindow: time.Hour,
			},
			Severity: "CRITICAL",
			Enabled:  true,
			Channels: []string{"log", "email", "sms"},
			Throttle: 10 * time.Minute,
		},
		{
			ID:          "data_access_high",
			Name:        "High Data Access Frequency",
			Description: "Unusual high frequency of data access",
			Condition: AlertCondition{
				Type:       "threshold",
				Threshold:  am.config.AlertThresholds.DataAccessPerHour,
				TimeWindow: time.Hour,
			},
			Severity: "MEDIUM",
			Enabled:  true,
			Channels: []string{"log"},
			Throttle: 30 * time.Minute,
		},
		{
			ID:          "anomaly_detected",
			Name:        "Anomaly Detected",
			Description: "Behavioral anomaly detected",
			Condition: AlertCondition{
				Type:      "anomaly",
				Threshold: 0.7, // 异常分数阈值
			},
			Severity: "HIGH",
			Enabled:  true,
			Channels: []string{"log", "email"},
			Throttle: 5 * time.Minute,
		},
	}
}

// initializeAlertChannels 初始化告警通道
func (am *AlertManager) initializeAlertChannels() {
	// 日志通道
	am.alertChannels["log"] = &LogAlertChannel{
		logger: am.logger,
	}

	// 邮件通道（模拟实现）
	am.alertChannels["email"] = &EmailAlertChannel{
		enabled: true,
		logger:  am.logger,
	}

	// 短信通道（模拟实现）
	am.alertChannels["sms"] = &SMSAlertChannel{
		enabled: false, // 默认禁用
		logger:  am.logger,
	}
}

// SendAnomalyAlert 发送异常告警
func (am *AlertManager) SendAnomalyAlert(ctx context.Context, anomaly *Anomaly, auditLog *domain.AuditLog) {
	rule := am.findRuleByID("anomaly_detected")
	if rule == nil || !rule.Enabled {
		return
	}

	// 检查是否需要限流
	if am.shouldThrottle(rule.ID, rule.Throttle) {
		return
	}

	alert := &Alert{
		ID:          generateAlertID(),
		RuleID:      rule.ID,
		Title:       "Behavioral Anomaly Detected",
		Description: anomaly.Description,
		Severity:    anomaly.Severity,
		Source:      "anomaly_detector",
		Details: map[string]interface{}{
			"anomaly_type":  anomaly.Type,
			"anomaly_score": anomaly.Score,
			"reasons":       anomaly.Reasons,
			"actor_id":      auditLog.ActorID,
			"action":        auditLog.Action,
			"ip_address":    auditLog.IPAddress,
		},
		CreatedAt: time.Now(),
		Status:    "active",
	}

	am.sendAlert(ctx, alert, rule.Channels)
	am.updateAlertHistory(rule.ID)
}

// SendFailedAttemptsAlert 发送失败尝试告警
func (am *AlertManager) SendFailedAttemptsAlert(ctx context.Context, actorID string, count int) {
	rule := am.findRuleByID("failed_attempts_high")
	if rule == nil || !rule.Enabled {
		return
	}

	if am.shouldThrottle(rule.ID, rule.Throttle) {
		return
	}

	alert := &Alert{
		ID:          generateAlertID(),
		RuleID:      rule.ID,
		Title:       "High Failed Authentication Attempts",
		Description: fmt.Sprintf("User %s has %d failed attempts in the last hour", actorID, count),
		Severity:    rule.Severity,
		Source:      "audit_service",
		Details: map[string]interface{}{
			"actor_id":      actorID,
			"failed_count":  count,
			"threshold":     rule.Condition.Threshold,
			"time_window":   rule.Condition.TimeWindow.String(),
		},
		CreatedAt: time.Now(),
		Status:    "active",
	}

	am.sendAlert(ctx, alert, rule.Channels)
	am.updateAlertHistory(rule.ID)
}

// SendSensitiveOperationsAlert 发送敏感操作告警
func (am *AlertManager) SendSensitiveOperationsAlert(ctx context.Context, actorID string, count int) {
	rule := am.findRuleByID("sensitive_ops_high")
	if rule == nil || !rule.Enabled {
		return
	}

	if am.shouldThrottle(rule.ID, rule.Throttle) {
		return
	}

	alert := &Alert{
		ID:          generateAlertID(),
		RuleID:      rule.ID,
		Title:       "High Sensitive Operations Frequency",
		Description: fmt.Sprintf("User %s performed %d sensitive operations in the last hour", actorID, count),
		Severity:    rule.Severity,
		Source:      "audit_service",
		Details: map[string]interface{}{
			"actor_id":           actorID,
			"sensitive_op_count": count,
			"threshold":          rule.Condition.Threshold,
			"time_window":        rule.Condition.TimeWindow.String(),
		},
		CreatedAt: time.Now(),
		Status:    "active",
	}

	am.sendAlert(ctx, alert, rule.Channels)
	am.updateAlertHistory(rule.ID)
}

// SendDataAccessAlert 发送数据访问告警
func (am *AlertManager) SendDataAccessAlert(ctx context.Context, actorID string, count int) {
	rule := am.findRuleByID("data_access_high")
	if rule == nil || !rule.Enabled {
		return
	}

	if am.shouldThrottle(rule.ID, rule.Throttle) {
		return
	}

	alert := &Alert{
		ID:          generateAlertID(),
		RuleID:      rule.ID,
		Title:       "High Data Access Frequency",
		Description: fmt.Sprintf("User %s accessed data %d times in the last hour", actorID, count),
		Severity:    rule.Severity,
		Source:      "audit_service",
		Details: map[string]interface{}{
			"actor_id":         actorID,
			"data_access_count": count,
			"threshold":        rule.Condition.Threshold,
			"time_window":      rule.Condition.TimeWindow.String(),
		},
		CreatedAt: time.Now(),
		Status:    "active",
	}

	am.sendAlert(ctx, alert, rule.Channels)
	am.updateAlertHistory(rule.ID)
}

// sendAlert 发送告警到指定通道
func (am *AlertManager) sendAlert(ctx context.Context, alert *Alert, channels []string) {
	for _, channelName := range channels {
		if channel, exists := am.alertChannels[channelName]; exists && channel.IsEnabled() {
			if err := channel.SendAlert(ctx, alert); err != nil {
				am.logger.Error("Failed to send alert",
					logging.NewField("alert_id", alert.ID),
					logging.NewField("channel", channelName),
					logging.NewField("error", err.Error()),
				)
			}
		}
	}
}

// shouldThrottle 检查是否应该限流
func (am *AlertManager) shouldThrottle(ruleID string, throttleDuration time.Duration) bool {
	history, exists := am.alertHistory[ruleID]
	if !exists {
		return false
	}

	return time.Since(history.LastThrottle) < throttleDuration
}

// updateAlertHistory 更新告警历史
func (am *AlertManager) updateAlertHistory(ruleID string) {
	now := time.Now()
	
	if history, exists := am.alertHistory[ruleID]; exists {
		history.LastAlert = now
		history.AlertCount++
		history.LastThrottle = now
	} else {
		am.alertHistory[ruleID] = &AlertHistory{
			RuleID:       ruleID,
			LastAlert:    now,
			AlertCount:   1,
			LastThrottle: now,
		}
	}
}

// findRuleByID 根据ID查找告警规则
func (am *AlertManager) findRuleByID(ruleID string) *AlertRule {
	for _, rule := range am.alertRules {
		if rule.ID == ruleID {
			return rule
		}
	}
	return nil
}

// AddAlertRule 添加告警规则
func (am *AlertManager) AddAlertRule(rule *AlertRule) {
	am.alertRules = append(am.alertRules, rule)
}

// RemoveAlertRule 移除告警规则
func (am *AlertManager) RemoveAlertRule(ruleID string) {
	for i, rule := range am.alertRules {
		if rule.ID == ruleID {
			am.alertRules = append(am.alertRules[:i], am.alertRules[i+1:]...)
			break
		}
	}
}

// GetAlertHistory 获取告警历史
func (am *AlertManager) GetAlertHistory() map[string]*AlertHistory {
	return am.alertHistory
}

// 告警通道实现

// LogAlertChannel 日志告警通道
type LogAlertChannel struct {
	logger logging.Logger
}

func (c *LogAlertChannel) SendAlert(ctx context.Context, alert *Alert) error {
	c.logger.Error("SECURITY ALERT",
		logging.NewField("alert_id", alert.ID),
		logging.NewField("title", alert.Title),
		logging.NewField("description", alert.Description),
		logging.NewField("severity", alert.Severity),
		logging.NewField("source", alert.Source),
		logging.NewField("details", alert.Details),
	)
	return nil
}

func (c *LogAlertChannel) GetChannelType() string {
	return "log"
}

func (c *LogAlertChannel) IsEnabled() bool {
	return true
}

// EmailAlertChannel 邮件告警通道（模拟实现）
type EmailAlertChannel struct {
	enabled bool
	logger  logging.Logger
}

func (c *EmailAlertChannel) SendAlert(ctx context.Context, alert *Alert) error {
	// 这里应该实现实际的邮件发送逻辑
	c.logger.Info("Email alert sent",
		logging.NewField("alert_id", alert.ID),
		logging.NewField("title", alert.Title),
		logging.NewField("severity", alert.Severity),
	)
	return nil
}

func (c *EmailAlertChannel) GetChannelType() string {
	return "email"
}

func (c *EmailAlertChannel) IsEnabled() bool {
	return c.enabled
}

// SMSAlertChannel 短信告警通道（模拟实现）
type SMSAlertChannel struct {
	enabled bool
	logger  logging.Logger
}

func (c *SMSAlertChannel) SendAlert(ctx context.Context, alert *Alert) error {
	// 这里应该实现实际的短信发送逻辑
	c.logger.Info("SMS alert sent",
		logging.NewField("alert_id", alert.ID),
		logging.NewField("title", alert.Title),
		logging.NewField("severity", alert.Severity),
	)
	return nil
}

func (c *SMSAlertChannel) GetChannelType() string {
	return "sms"
}

func (c *SMSAlertChannel) IsEnabled() bool {
	return c.enabled
}

// 辅助函数
func generateAlertID() string {
	return fmt.Sprintf("alert_%d", time.Now().UnixNano())
}