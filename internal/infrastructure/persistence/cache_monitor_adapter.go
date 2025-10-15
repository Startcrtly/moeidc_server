package persistence

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/infrastructure/notification"
)

// NotificationAlertHandler 使用通用通知系统的警报处理器
type NotificationAlertHandler struct {
	notificationService notification.NotificationService
	senderTypes         []string // 要使用的发送器类型
}

// NewNotificationAlertHandler 创建新的通知警报处理器
func NewNotificationAlertHandler(service notification.NotificationService, senderTypes []string) *NotificationAlertHandler {
	return &NotificationAlertHandler{
		notificationService: service,
		senderTypes:         senderTypes,
	}
}

// HandleAlert 处理警报，转换为通用通知并发送
func (h *NotificationAlertHandler) HandleAlert(ctx context.Context, alert *Alert) error {
	// 将缓存警报转换为通用通知
	notif := h.convertAlertToNotification(alert)
	
	// 如果指定了特定的发送器类型，则发送到这些发送器
	if len(h.senderTypes) > 0 {
		var lastErr error
		for _, senderType := range h.senderTypes {
			if err := h.notificationService.SendTo(ctx, senderType, notif); err != nil {
				lastErr = err
			}
		}
		return lastErr
	}
	
	// 否则发送到所有注册的发送器
	return h.notificationService.SendToAll(ctx, notif)
}

// convertAlertToNotification 将缓存警报转换为通用通知
func (h *NotificationAlertHandler) convertAlertToNotification(alert *Alert) *notification.Notification {
	// 转换警报级别
	var level notification.NotificationLevel
	switch alert.Level {
	case AlertLevelInfo:
		level = notification.LevelInfo
	case AlertLevelWarning:
		level = notification.LevelWarning
	case AlertLevelError:
		level = notification.LevelError
	case AlertLevelCritical:
		level = notification.LevelCritical
	default:
		level = notification.LevelInfo
	}
	
	// 创建通知
	notif := &notification.Notification{
		Level:     level,
		Title:     "缓存监控警报",
		Message:   alert.Message,
		Source:    "cache_monitor",
		Timestamp: alert.Timestamp,
		Metadata:  make(map[string]interface{}),
	}
	
	// 添加缓存统计信息到元数据
	if alert.Metrics != nil {
		notif.Metadata["cache_stats"] = map[string]interface{}{
			"cache_hits":              alert.Metrics.CacheHits,
			"cache_misses":            alert.Metrics.CacheMisses,
			"hit_rate":                alert.Metrics.HitRate,
			"memory_usage":            alert.Metrics.MemoryUsage,
			"average_response_time":   alert.Metrics.AverageResponseTime,
			"consistency_check_count": alert.Metrics.ConsistencyCheckCount,
			"consistency_errors":      alert.Metrics.ConsistencyErrors,
			"last_sync_time":          alert.Metrics.LastSyncTime,
		}
	}
	
	return notif
}

// CacheMonitorNotificationService 缓存监控通知服务包装器
type CacheMonitorNotificationService struct {
	*CacheMonitor
	notificationService notification.NotificationService
}

// NewCacheMonitorWithNotification 创建带通知系统的缓存监控器
func NewCacheMonitorWithNotification(cache RBACCache, config *CacheMonitorConfig, notificationService notification.NotificationService) *CacheMonitorNotificationService {
	monitor := NewCacheMonitor(cache, config)
	
	service := &CacheMonitorNotificationService{
		CacheMonitor:        monitor,
		notificationService: notificationService,
	}
	
	return service
}

// AddEmailAlerts 添加邮件警报
func (s *CacheMonitorNotificationService) AddEmailAlerts(emailConfig *notification.EmailConfig) error {
	emailSender := notification.NewEmailSender(emailConfig)
	if err := s.notificationService.RegisterSender("email", emailSender); err != nil {
		return fmt.Errorf("failed to register email sender: %w", err)
	}
	
	handler := NewNotificationAlertHandler(s.notificationService, []string{"email"})
	s.AddAlertHandler(handler)
	
	return nil
}

// AddWebhookAlerts 添加Webhook警报
func (s *CacheMonitorNotificationService) AddWebhookAlerts(webhookConfig *notification.WebhookConfig) error {
	webhookSender := notification.NewWebhookSender(webhookConfig)
	if err := s.notificationService.RegisterSender("webhook", webhookSender); err != nil {
		return fmt.Errorf("failed to register webhook sender: %w", err)
	}
	
	handler := NewNotificationAlertHandler(s.notificationService, []string{"webhook"})
	s.AddAlertHandler(handler)
	
	return nil
}

// SlackConfig Slack配置
type SlackConfig struct {
	URL      string `json:"url"`
	Channel  string `json:"channel"`
	Username string `json:"username"`
}

// AddSlackAlerts 添加Slack警报
func (s *CacheMonitorNotificationService) AddSlackAlerts(slackConfig *SlackConfig) error {
	// 创建Slack Webhook发送器
	slackSender := notification.NewSlackWebhookSender(slackConfig.URL, slackConfig.Channel, slackConfig.Username)
	if err := s.notificationService.RegisterSender("slack", slackSender); err != nil {
		return fmt.Errorf("failed to register slack sender: %w", err)
	}
	
	handler := NewNotificationAlertHandler(s.notificationService, []string{"slack"})
	s.AddAlertHandler(handler)
	
	return nil
}

// AddAllNotificationTypes 添加所有类型的通知
func (s *CacheMonitorNotificationService) AddAllNotificationTypes(emailConfig *notification.EmailConfig, webhookConfig *notification.WebhookConfig, slackConfig *SlackConfig) error {
	// 注册所有发送器
	if emailConfig != nil {
		emailSender := notification.NewEmailSender(emailConfig)
		if err := s.notificationService.RegisterSender("email", emailSender); err != nil {
			return fmt.Errorf("failed to register email sender: %w", err)
		}
	}
	
	if webhookConfig != nil {
		webhookSender := notification.NewWebhookSender(webhookConfig)
		if err := s.notificationService.RegisterSender("webhook", webhookSender); err != nil {
			return fmt.Errorf("failed to register webhook sender: %w", err)
		}
	}
	
	if slackConfig != nil {
		slackSender := notification.NewSlackWebhookSender(slackConfig.URL, slackConfig.Channel, slackConfig.Username)
		if err := s.notificationService.RegisterSender("slack", slackSender); err != nil {
			return fmt.Errorf("failed to register slack sender: %w", err)
		}
	}
	
	// 添加发送到所有注册发送器的处理器
	handler := NewNotificationAlertHandler(s.notificationService, nil) // nil表示发送到所有
	s.AddAlertHandler(handler)
	
	return nil
}

// SendTestNotification 发送测试通知
func (s *CacheMonitorNotificationService) SendTestNotification(ctx context.Context) error {
	testNotification := &notification.Notification{
		Level:     notification.LevelInfo,
		Title:     "缓存监控测试",
		Message:   "这是一个测试通知，用于验证缓存监控通知系统是否正常工作。",
		Source:    "cache_monitor_test",
		Timestamp: time.Now(),
		Metadata: map[string]interface{}{
			"test": true,
		},
	}
	
	return s.notificationService.SendToAll(ctx, testNotification)
}