# TOTP 监控和统计功能实现文档

## 概述

本文档描述了TOTP双因子认证系统的监控和统计功能实现，包括Prometheus指标集成、安全事件告警机制和详细的使用统计。

## 功能特性

### 1. Prometheus指标集成

系统提供完整的Prometheus格式指标，包括：

- **基础指标**
  - `totp_total_attempts_total`: 总验证尝试次数
  - `totp_successful_attempts_total`: 成功验证次数
  - `totp_failed_attempts_total`: 失败验证次数
  - `totp_success_rate`: 验证成功率（百分比）

- **用户指标**
  - `totp_active_users`: 启用TOTP的用户数
  - `totp_total_users`: 配置TOTP的总用户数
  - `totp_enabled_users`: 启用TOTP的用户数
  - `totp_disabled_users`: 禁用TOTP的用户数

- **系统指标**
  - `totp_uptime_seconds`: 服务运行时间
  - `totp_validation_duration_seconds`: 平均验证时长
  - `totp_security_alerts_total`: 安全告警总数
  - `totp_locked_accounts_total`: 锁定账户数

- **时间分布指标**
  - `totp_hourly_attempts_total{hour="XX"}`: 按小时统计的尝试次数
  - `totp_hourly_success_rate{hour="XX"}`: 按小时统计的成功率

- **验证类型指标**
  - `totp_code_attempts_total`: TOTP代码验证尝试
  - `totp_recovery_attempts_total`: 恢复代码验证尝试

### 2. 安全事件告警机制

系统内置多种告警规则：

- **LOW_SUCCESS_RATE**: 成功率低于80%时告警
- **HIGH_FAILURE_RATE**: 失败次数过多时告警
- **SECURITY_ALERTS_SPIKE**: 安全告警激增时告警
- **MULTIPLE_LOCKED_ACCOUNTS**: 多个账户被锁定时告警
- **HIGH_MEMORY_USAGE**: 内存使用过高时告警
- **GOROUTINE_LEAK**: 可能的协程泄漏时告警
- **NO_RECENT_ACTIVITY**: 长时间无活动时告警

### 3. 详细使用统计

提供多维度的使用统计：

- **用户分布统计**: 按活跃度分类用户
- **时间分布统计**: 按时间段统计使用情况
- **验证类型分布**: 统计不同验证方式的使用情况
- **IP地址统计**: 分析来源IP的行为模式
- **User-Agent统计**: 分析客户端类型分布

## API端点

### Prometheus指标端点

```
GET /metrics
```

返回Prometheus格式的所有指标数据。

### 监控API端点

```
GET /api/v1/totp/monitoring/stats/runtime          # 运行时统计
GET /api/v1/totp/monitoring/stats/usage            # 使用统计
GET /api/v1/totp/monitoring/stats/detailed         # 详细统计
GET /api/v1/totp/monitoring/stats/success-rate     # 成功率指标
GET /api/v1/totp/monitoring/security/report        # 安全报告
GET /api/v1/totp/monitoring/health                 # 健康状态
GET /api/v1/totp/monitoring/snapshot               # 指标快照
```

### 管理员端点

```
POST /api/v1/totp/monitoring/admin/stats/reset     # 重置统计数据
GET  /api/v1/totp/monitoring/admin/alerts/rules    # 获取告警规则
```

## 使用示例

### 1. 启动监控服务

```go
// 在服务启动时启动监控
totpService := totp.NewTOTPService(config, repository, cache, crypto, logger)
if err := totpService.StartMonitoring(); err != nil {
    log.Fatalf("Failed to start TOTP monitoring: %v", err)
}

// 在服务关闭时停止监控
defer func() {
    if err := totpService.StopMonitoring(); err != nil {
        log.Printf("Failed to stop TOTP monitoring: %v", err)
    }
}()
```

### 2. 注册监控路由

```go
// 注册TOTP监控路由
totpMonitoringRoutes := interfaces.NewTOTPMonitoringRoutes(totpService, logger)
totpMonitoringRoutes.RegisterRoutes(apiV1)

// 注册Prometheus指标路由
totpMonitoringRoutes.RegisterPrometheusRoute(router)
```

### 3. 添加自定义指标收集器

```go
// 创建自定义指标收集器
customCollector := &CustomMetricsCollector{
    name: "custom",
    // ... 实现CollectMetrics方法
}

// 添加到监控集成服务
totpService.GetMonitoringIntegration().AddMetricsCollector(customCollector)
```

### 4. 获取监控数据

```go
// 获取运行时统计
stats := totpService.GetMonitoringService().GetRuntimeStats()
fmt.Printf("Success rate: %.2f%%\n", stats.SuccessRate)

// 获取详细使用统计
detailedStats, err := totpService.GetMonitoringService().GetDetailedUsageStats(ctx, 24*time.Hour)
if err != nil {
    log.Printf("Failed to get detailed stats: %v", err)
}

// 获取健康状态
healthStatus, err := totpService.GetMonitoringService().GetHealthStatus(ctx)
if err != nil {
    log.Printf("Failed to get health status: %v", err)
}
```

## Prometheus配置示例

### prometheus.yml配置

```yaml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'moeserver-totp'
    static_configs:
      - targets: ['localhost:8080']
    metrics_path: '/metrics'
    scrape_interval: 30s
    scrape_timeout: 10s
```

### Grafana仪表板查询示例

```promql
# TOTP验证成功率
rate(totp_successful_attempts_total[5m]) / rate(totp_total_attempts_total[5m]) * 100

# 每小时验证次数
sum(rate(totp_hourly_attempts_total[1h])) by (hour)

# 活跃用户趋势
totp_active_users_24h

# 安全告警趋势
increase(totp_security_alerts_total[1h])

# 系统资源使用
totp_uptime_seconds
```

## 告警规则配置

### Prometheus告警规则示例

```yaml
groups:
  - name: totp_alerts
    rules:
      - alert: TOTPLowSuccessRate
        expr: totp_success_rate < 80
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "TOTP validation success rate is low"
          description: "TOTP success rate is {{ $value }}%, below 80%"

      - alert: TOTPHighFailureRate
        expr: rate(totp_failed_attempts_total[5m]) > rate(totp_successful_attempts_total[5m]) * 2
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: "High TOTP failure rate detected"
          description: "TOTP failure rate is unusually high"

      - alert: TOTPMultipleLockedAccounts
        expr: totp_locked_accounts_total > 10
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Multiple TOTP accounts locked"
          description: "{{ $value }} TOTP accounts are currently locked"
```

## 性能考虑

### 1. 内存使用优化

- 运行时统计数据使用内存存储，定期清理过期数据
- 用户统计数据限制最大条目数，避免内存泄漏
- 每小时统计数据只保留24小时内的数据

### 2. 数据库查询优化

- 使用数据库索引优化统计查询
- 批量查询减少数据库连接数
- 缓存频繁查询的统计结果

### 3. 监控频率配置

- 指标收集频率：1分钟
- 告警检查频率：5分钟
- 健康检查频率：30秒
- 定期报告频率：1小时

## 故障排除

### 1. 常见问题

**问题**: Prometheus指标端点返回500错误
**解决**: 检查数据库连接和TOTP服务状态

**问题**: 告警规则不触发
**解决**: 检查告警规则条件和指标数据是否正确

**问题**: 内存使用持续增长
**解决**: 检查统计数据清理机制是否正常工作

### 2. 调试方法

```go
// 启用调试日志
logger.SetLevel(logging.DebugLevel)

// 检查监控集成状态
status := totpService.GetMonitoringIntegration().GetIntegrationStatus()
fmt.Printf("Monitoring status: %+v\n", status)

// 手动触发指标收集
snapshot, err := totpService.GetMonitoringService().GetMetricsSnapshot(ctx)
if err != nil {
    log.Printf("Failed to get snapshot: %v", err)
}
```

## 扩展性

### 1. 自定义指标收集器

实现`MetricsCollector`接口来添加自定义指标收集：

```go
type CustomMetricsCollector struct {
    name string
}

func (c *CustomMetricsCollector) CollectMetrics(ctx context.Context, snapshot *MetricsSnapshot) error {
    // 自定义指标收集逻辑
    return nil
}

func (c *CustomMetricsCollector) GetCollectorName() string {
    return c.name
}
```

### 2. 自定义告警通道

实现`AlertChannel`接口来添加自定义告警通道：

```go
type EmailAlertChannel struct {
    smtpConfig SMTPConfig
}

func (e *EmailAlertChannel) SendAlert(ctx context.Context, alert *SecurityAlert) error {
    // 发送邮件告警逻辑
    return nil
}

func (e *EmailAlertChannel) GetChannelType() string {
    return "email"
}
```

## 总结

TOTP监控和统计功能提供了全面的系统可观测性，包括：

1. **完整的Prometheus指标集成**，支持标准监控工具
2. **智能的安全事件告警机制**，及时发现异常情况
3. **详细的使用统计分析**，帮助优化系统性能
4. **灵活的扩展机制**，支持自定义监控需求
5. **高性能的实现**，最小化对系统性能的影响

通过这些功能，管理员可以实时监控TOTP系统的运行状态，快速响应安全事件，并基于数据分析优化用户体验。