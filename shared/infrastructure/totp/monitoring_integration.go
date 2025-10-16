package totp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moeserver/shared/infrastructure/logging"
)

// MonitoringIntegration TOTP监控集成服务
type MonitoringIntegration struct {
	monitoringService *MonitoringService
	logger            logging.Logger
	config            *TOTPConfig
	
	// 告警管理
	alertManager *AlertManager
	alertRules   []*AlertRule
	
	// 后台任务控制
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	
	// 指标收集器
	metricsCollectors []MetricsCollector
}

// MetricsCollector 指标收集器接口
type MetricsCollector interface {
	CollectMetrics(ctx context.Context, snapshot *MetricsSnapshot) error
	GetCollectorName() string
}

// NewMonitoringIntegration 创建监控集成服务
func NewMonitoringIntegration(
	monitoringService *MonitoringService,
	logger logging.Logger,
	config *TOTPConfig,
) *MonitoringIntegration {
	ctx, cancel := context.WithCancel(context.Background())
	
	integration := &MonitoringIntegration{
		monitoringService: monitoringService,
		logger:            logger,
		config:            config,
		ctx:               ctx,
		cancel:            cancel,
		metricsCollectors: make([]MetricsCollector, 0),
	}
	
	// 初始化告警管理器
	integration.alertManager = NewAlertManager(config, monitoringService)
	integration.alertManager.AddChannel(&LogAlertChannel{})
	
	// 设置默认告警规则
	integration.alertRules = integration.getDefaultAlertRules()
	
	return integration
}

// Start 启动监控集成服务
func (mi *MonitoringIntegration) Start() error {
	mi.logger.Info("Starting TOTP monitoring integration service")
	
	// 启动定期报告
	mi.wg.Add(1)
	go func() {
		defer mi.wg.Done()
		mi.monitoringService.StartPeriodicReporting(mi.ctx, 1*time.Hour)
	}()
	
	// 启动告警监控
	mi.wg.Add(1)
	go func() {
		defer mi.wg.Done()
		mi.startAlertMonitoring(5 * time.Minute)
	}()
	
	// 启动指标收集
	mi.wg.Add(1)
	go func() {
		defer mi.wg.Done()
		mi.startMetricsCollection(1 * time.Minute)
	}()
	
	// 启动健康检查
	mi.wg.Add(1)
	go func() {
		defer mi.wg.Done()
		mi.startHealthMonitoring(30 * time.Second)
	}()
	
	mi.logger.Info("TOTP monitoring integration service started successfully")
	return nil
}

// Stop 停止监控集成服务
func (mi *MonitoringIntegration) Stop() error {
	mi.logger.Info("Stopping TOTP monitoring integration service")
	
	mi.cancel()
	mi.wg.Wait()
	
	mi.logger.Info("TOTP monitoring integration service stopped")
	return nil
}

// AddMetricsCollector 添加指标收集器
func (mi *MonitoringIntegration) AddMetricsCollector(collector MetricsCollector) {
	mi.metricsCollectors = append(mi.metricsCollectors, collector)
	mi.logger.Info("Added metrics collector", 
		logging.NewField("collector", collector.GetCollectorName()))
}

// startAlertMonitoring 启动告警监控
func (mi *MonitoringIntegration) startAlertMonitoring(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	
	mi.logger.Info("Started alert monitoring", 
		logging.NewField("interval", interval.String()))
	
	for {
		select {
		case <-mi.ctx.Done():
			return
		case <-ticker.C:
			if err := mi.checkAlerts(); err != nil {
				mi.logger.Error("Failed to check alerts", 
					logging.NewField("error", err.Error()))
			}
		}
	}
}

// startMetricsCollection 启动指标收集
func (mi *MonitoringIntegration) startMetricsCollection(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	
	mi.logger.Info("Started metrics collection", 
		logging.NewField("interval", interval.String()))
	
	for {
		select {
		case <-mi.ctx.Done():
			return
		case <-ticker.C:
			if err := mi.collectMetrics(); err != nil {
				mi.logger.Error("Failed to collect metrics", 
					logging.NewField("error", err.Error()))
			}
		}
	}
}

// startHealthMonitoring 启动健康监控
func (mi *MonitoringIntegration) startHealthMonitoring(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	
	mi.logger.Info("Started health monitoring", 
		logging.NewField("interval", interval.String()))
	
	for {
		select {
		case <-mi.ctx.Done():
			return
		case <-ticker.C:
			if err := mi.checkHealth(); err != nil {
				mi.logger.Error("Health check failed", 
					logging.NewField("error", err.Error()))
			}
		}
	}
}

// checkAlerts 检查告警
func (mi *MonitoringIntegration) checkAlerts() error {
	snapshot, err := mi.monitoringService.GetMetricsSnapshot(mi.ctx)
	if err != nil {
		return fmt.Errorf("failed to get metrics snapshot: %w", err)
	}
	
	for _, rule := range mi.alertRules {
		if rule.Enabled && rule.Condition(snapshot) {
			alert := &SecurityAlert{
				Type:        rule.Name,
				Severity:    string(rule.Severity),
				Description: rule.Description,
				Timestamp:   time.Now(),
				Metadata: map[string]interface{}{
					"snapshot": snapshot,
					"rule":     rule.Name,
				},
			}
			
			if err := mi.alertManager.SendAlert(mi.ctx, alert); err != nil {
				mi.logger.Error("Failed to send alert", 
					logging.NewField("error", err.Error()),
					logging.NewField("alert_type", rule.Name))
			} else {
				mi.logger.Warn("Alert triggered", 
					logging.NewField("alert_type", rule.Name),
					logging.NewField("severity", rule.Severity),
					logging.NewField("description", rule.Description))
			}
		}
	}
	
	return nil
}

// collectMetrics 收集指标
func (mi *MonitoringIntegration) collectMetrics() error {
	snapshot, err := mi.monitoringService.GetMetricsSnapshot(mi.ctx)
	if err != nil {
		return fmt.Errorf("failed to get metrics snapshot: %w", err)
	}
	
	// 发送到所有指标收集器
	for _, collector := range mi.metricsCollectors {
		if err := collector.CollectMetrics(mi.ctx, snapshot); err != nil {
			mi.logger.Error("Metrics collector failed", 
				logging.NewField("error", err.Error()),
				logging.NewField("collector", collector.GetCollectorName()))
		}
	}
	
	return nil
}

// checkHealth 检查健康状态
func (mi *MonitoringIntegration) checkHealth() error {
	status, err := mi.monitoringService.GetHealthStatus(mi.ctx)
	if err != nil {
		return fmt.Errorf("failed to get health status: %w", err)
	}
	
	// 记录健康状态变化
	if status.Status != "healthy" {
		mi.logger.Warn("TOTP service health status changed", 
			logging.NewField("status", status.Status),
			logging.NewField("checks", status.Checks))
		
		// 如果状态不健康，发送告警
		if status.Status == "unhealthy" {
			alert := &SecurityAlert{
				Type:        "HEALTH_CHECK_FAILED",
				Severity:    string(AlertSeverityHigh),
				Description: fmt.Sprintf("TOTP service health check failed: %s", status.Status),
				Timestamp:   time.Now(),
				Metadata: map[string]interface{}{
					"health_status": status,
				},
			}
			
			if err := mi.alertManager.SendAlert(mi.ctx, alert); err != nil {
				mi.logger.Error("Failed to send health alert", 
					logging.NewField("error", err.Error()))
			}
		}
	}
	
	return nil
}

// getDefaultAlertRules 获取默认告警规则
func (mi *MonitoringIntegration) getDefaultAlertRules() []*AlertRule {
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
				return snapshot.SystemMetrics.MemoryUsageMB > 500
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
		{
			Name:        "NO_RECENT_ACTIVITY",
			Description: "No TOTP validation activity in the last hour",
			Condition: func(snapshot *MetricsSnapshot) bool {
				// 检查是否有用户在过去1小时内有活动
				oneHourAgo := time.Now().Add(-time.Hour)
				for _, userStat := range snapshot.RuntimeStats.UserStats {
					if !userStat.LastSuccessAt.IsZero() && userStat.LastSuccessAt.After(oneHourAgo) {
						return false // 有活动，不触发告警
					}
				}
				return snapshot.RuntimeStats.TotalAttempts > 0 // 只有在有历史记录时才告警
			},
			Severity: AlertSeverityLow,
			Enabled:  true,
		},
	}
}

// GetIntegrationStatus 获取集成状态
func (mi *MonitoringIntegration) GetIntegrationStatus() map[string]interface{} {
	return map[string]interface{}{
		"running":            mi.ctx.Err() == nil,
		"alert_rules_count":  len(mi.alertRules),
		"collectors_count":   len(mi.metricsCollectors),
		"alert_channels":     len(mi.alertManager.channels),
	}
}

// PrometheusMetricsCollector Prometheus指标收集器
type PrometheusMetricsCollector struct {
	name   string
	logger logging.Logger
}

// NewPrometheusMetricsCollector 创建Prometheus指标收集器
func NewPrometheusMetricsCollector(logger logging.Logger) *PrometheusMetricsCollector {
	return &PrometheusMetricsCollector{
		name:   "prometheus",
		logger: logger,
	}
}

// CollectMetrics 收集指标
func (pmc *PrometheusMetricsCollector) CollectMetrics(ctx context.Context, snapshot *MetricsSnapshot) error {
	// 这里可以将指标推送到Prometheus Pushgateway
	// 或者记录到日志中供Prometheus抓取
	
	pmc.logger.Debug("Collected metrics for Prometheus", 
		logging.NewField("timestamp", snapshot.Timestamp),
		logging.NewField("total_attempts", snapshot.RuntimeStats.TotalAttempts),
		logging.NewField("success_rate", snapshot.RuntimeStats.SuccessRate))
	
	return nil
}

// GetCollectorName 获取收集器名称
func (pmc *PrometheusMetricsCollector) GetCollectorName() string {
	return pmc.name
}