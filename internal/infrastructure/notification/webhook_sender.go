package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// WebhookConfig Webhook配置
type WebhookConfig struct {
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers,omitempty"`
	Timeout     time.Duration     `json:"timeout"`
	RetryCount  int               `json:"retry_count"`
	RetryDelay  time.Duration     `json:"retry_delay"`
	ContentType string            `json:"content_type"`
}

// WebhookPayload 通用 Webhook 负载
type WebhookPayload struct {
	Level       string                 `json:"level"`
	Title       string                 `json:"title,omitempty"`
	Message     string                 `json:"message"`
	Timestamp   time.Time              `json:"timestamp"`
	Source      string                 `json:"source,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
	ServiceName string                 `json:"service_name,omitempty"`
	// 用于警报的额外字段
	Metrics     *CacheStats            `json:"metrics,omitempty"`
}

// CacheStats 缓存统计信息（用于警报）
type CacheStats struct {
	HitRate              float64 `json:"hit_rate"`
	MemoryUsage          int64   `json:"memory_usage"`
	AverageResponseTime  float64 `json:"avg_response_time"`
	ConsistencyErrors    int64   `json:"consistency_errors"`
}

// AlertLevel 警报级别
type AlertLevel int

const (
	AlertLevelInfo AlertLevel = iota
	AlertLevelWarning
	AlertLevelError
	AlertLevelCritical
)

// Alert 警报
type Alert struct {
	Level     AlertLevel  `json:"level"`
	Message   string      `json:"message"`
	Timestamp time.Time   `json:"timestamp"`
	Metrics   *CacheStats `json:"metrics,omitempty"`
}

// WebhookSender Webhook发送器
type WebhookSender struct {
	config *WebhookConfig
	client *http.Client
}

// NewWebhookSender 创建Webhook发送器
func NewWebhookSender(config *WebhookConfig) *WebhookSender {
	if config.Method == "" {
		config.Method = "POST"
	}
	if config.Timeout == 0 {
		config.Timeout = 10 * time.Second
	}
	if config.RetryCount == 0 {
		config.RetryCount = 3
	}
	if config.RetryDelay == 0 {
		config.RetryDelay = 1 * time.Second
	}
	if config.ContentType == "" {
		config.ContentType = "application/json"
	}
	if config.Headers == nil {
		config.Headers = make(map[string]string)
	}
	
	return &WebhookSender{
		config: config,
		client: &http.Client{
			Timeout: config.Timeout,
		},
	}
}

// Send 发送通知
func (s *WebhookSender) Send(ctx context.Context, notification *Notification) error {
	if s.config == nil || s.config.URL == "" {
		return fmt.Errorf("webhook config is not set or URL is empty")
	}
	
	// 构建负载
	payload := &WebhookPayload{
		Level:       notification.Level.String(),
		Title:       notification.Title,
		Message:     notification.Message,
		Timestamp:   notification.Timestamp,
		Source:      notification.Source,
		Metadata:    notification.Metadata,
		ServiceName: "moeserver-server",
	}
	
	// 序列化为JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}
	
	// 重试发送
	var lastErr error
	for i := 0; i <= s.config.RetryCount; i++ {
		if i > 0 {
			// 等待重试延迟
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.config.RetryDelay):
			}
		}
		
		err := s.sendRequest(ctx, jsonData)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	
	return fmt.Errorf("webhook request failed after %d retries: %w", s.config.RetryCount, lastErr)
}

// SendAlert 发送警报
func (s *WebhookSender) SendAlert(ctx context.Context, alert *Alert) error {
	if s.config == nil || s.config.URL == "" {
		return fmt.Errorf("webhook config is not set or URL is empty")
	}
	
	// 构建负载
	payload := &WebhookPayload{
		Level:       s.getAlertLevelString(alert.Level),
		Message:     alert.Message,
		Timestamp:   alert.Timestamp,
		Metrics:     alert.Metrics,
		ServiceName: "moeserver-cache-service",
	}
	
	// 序列化为JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}
	
	// 重试发送
	var lastErr error
	for i := 0; i <= s.config.RetryCount; i++ {
		if i > 0 {
			// 等待重试延迟
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.config.RetryDelay):
			}
		}
		
		err := s.sendRequest(ctx, jsonData)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	
	return fmt.Errorf("webhook request failed after %d retries: %w", s.config.RetryCount, lastErr)
}

// sendRequest 发送HTTP请求
func (s *WebhookSender) sendRequest(ctx context.Context, data []byte) error {
	// 创建HTTP请求
	req, err := http.NewRequestWithContext(ctx, s.config.Method, s.config.URL, bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}
	
	// 设置Content-Type
	req.Header.Set("Content-Type", s.config.ContentType)
	
	// 设置自定义头部
	for key, value := range s.config.Headers {
		req.Header.Set(key, value)
	}
	
	// 发送请求
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send webhook request: %w", err)
	}
	defer resp.Body.Close()
	
	// 检查响应状态
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook request failed with status code: %d", resp.StatusCode)
	}
	
	return nil
}

// getAlertLevelString 获取警报级别字符串
func (s *WebhookSender) getAlertLevelString(level AlertLevel) string {
	switch level {
	case AlertLevelInfo:
		return "info"
	case AlertLevelWarning:
		return "warning"
	case AlertLevelError:
		return "error"
	case AlertLevelCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// GetType 获取发送器类型
func (s *WebhookSender) GetType() string {
	return "webhook"
}

// SlackWebhookSender Slack Webhook发送器
type SlackWebhookSender struct {
	*WebhookSender
	channel  string
	username string
}

// SlackPayload Slack负载
type SlackPayload struct {
	Channel     string            `json:"channel,omitempty"`
	Username    string            `json:"username,omitempty"`
	Text        string            `json:"text"`
	IconEmoji   string            `json:"icon_emoji,omitempty"`
	Attachments []SlackAttachment `json:"attachments,omitempty"`
}

// SlackAttachment Slack附件
type SlackAttachment struct {
	Color     string       `json:"color"`
	Title     string       `json:"title"`
	Text      string       `json:"text"`
	Fields    []SlackField `json:"fields,omitempty"`
	Timestamp int64        `json:"ts"`
}

// SlackField Slack字段
type SlackField struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Short bool   `json:"short"`
}

// NewSlackWebhookSender 创建Slack Webhook发送器
func NewSlackWebhookSender(webhookURL, channel, username string) *SlackWebhookSender {
	config := &WebhookConfig{
		URL:     webhookURL,
		Method:  "POST",
		Timeout: 10 * time.Second,
	}
	
	return &SlackWebhookSender{
		WebhookSender: NewWebhookSender(config),
		channel:       channel,
		username:      username,
	}
}

// Send 发送通知（Slack格式）
func (s *SlackWebhookSender) Send(ctx context.Context, notification *Notification) error {
	if s.config == nil || s.config.URL == "" {
		return fmt.Errorf("slack webhook config is not set or URL is empty")
	}
	
	// 构建Slack负载
	payload := s.buildSlackPayload(notification)
	
	// 序列化为JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal slack payload: %w", err)
	}
	
	// 重试发送
	var lastErr error
	for i := 0; i <= s.config.RetryCount; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.config.RetryDelay):
			}
		}
		
		err := s.sendRequest(ctx, jsonData)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	
	return fmt.Errorf("slack webhook request failed after %d retries: %w", s.config.RetryCount, lastErr)
}

// SendAlert 发送警报（Slack格式）
func (s *SlackWebhookSender) SendAlert(ctx context.Context, alert *Alert) error {
	if s.config == nil || s.config.URL == "" {
		return fmt.Errorf("slack webhook config is not set or URL is empty")
	}
	
	// 构建Slack负载
	payload := s.buildSlackAlertPayload(alert)
	
	// 序列化为JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal slack payload: %w", err)
	}
	
	// 重试发送
	var lastErr error
	for i := 0; i <= s.config.RetryCount; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.config.RetryDelay):
			}
		}
		
		err := s.sendRequest(ctx, jsonData)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	
	return fmt.Errorf("slack webhook request failed after %d retries: %w", s.config.RetryCount, lastErr)
}

// buildSlackPayload 构建Slack负载
func (s *SlackWebhookSender) buildSlackPayload(notification *Notification) *SlackPayload {
	color := s.getSlackColor(notification.Level)
	emoji := s.getSlackEmoji(notification.Level)
	
	attachment := SlackAttachment{
		Color:     color,
		Title:     notification.Title,
		Text:      notification.Message,
		Timestamp: notification.Timestamp.Unix(),
	}
	
	// 添加元数据字段
	if len(notification.Metadata) > 0 {
		fields := make([]SlackField, 0, len(notification.Metadata))
		for key, value := range notification.Metadata {
			fields = append(fields, SlackField{
				Title: key,
				Value: fmt.Sprintf("%v", value),
				Short: true,
			})
		}
		attachment.Fields = fields
	}
	
	text := fmt.Sprintf("%s %s", emoji, notification.Level.String())
	if notification.Title != "" {
		text = fmt.Sprintf("%s %s", emoji, notification.Title)
	}
	
	return &SlackPayload{
		Channel:     s.channel,
		Username:    s.username,
		Text:        text,
		IconEmoji:   emoji,
		Attachments: []SlackAttachment{attachment},
	}
}

// buildSlackAlertPayload 构建Slack警报负载
func (s *SlackWebhookSender) buildSlackAlertPayload(alert *Alert) *SlackPayload {
	color := s.getAlertSlackColor(alert.Level)
	emoji := s.getAlertSlackEmoji(alert.Level)
	
	attachment := SlackAttachment{
		Color:     color,
		Title:     "Cache Alert",
		Text:      alert.Message,
		Timestamp: alert.Timestamp.Unix(),
	}
	
	// 添加指标字段
	if alert.Metrics != nil {
		attachment.Fields = []SlackField{
			{Title: "Hit Rate", Value: fmt.Sprintf("%.2f%%", alert.Metrics.HitRate*100), Short: true},
			{Title: "Memory Usage", Value: fmt.Sprintf("%d bytes", alert.Metrics.MemoryUsage), Short: true},
			{Title: "Avg Response Time", Value: fmt.Sprintf("%.2fms", alert.Metrics.AverageResponseTime), Short: true},
			{Title: "Consistency Errors", Value: fmt.Sprintf("%d", alert.Metrics.ConsistencyErrors), Short: true},
		}
	}
	
	return &SlackPayload{
		Channel:     s.channel,
		Username:    s.username,
		Text:        fmt.Sprintf("%s Cache Alert", emoji),
		IconEmoji:   emoji,
		Attachments: []SlackAttachment{attachment},
	}
}

// getSlackColor 获取Slack颜色（用于通知）
func (s *SlackWebhookSender) getSlackColor(level NotificationLevel) string {
	switch level {
	case LevelInfo:
		return "good"
	case LevelWarning:
		return "warning"
	case LevelError:
		return "danger"
	case LevelCritical:
		return "danger"
	default:
		return "#808080"
	}
}

// getSlackEmoji 获取Slack表情符号（用于通知）
func (s *SlackWebhookSender) getSlackEmoji(level NotificationLevel) string {
	switch level {
	case LevelInfo:
		return ":information_source:"
	case LevelWarning:
		return ":warning:"
	case LevelError:
		return ":exclamation:"
	case LevelCritical:
		return ":rotating_light:"
	default:
		return ":question:"
	}
}

// getAlertSlackColor 获取Slack颜色（用于警报）
func (s *SlackWebhookSender) getAlertSlackColor(level AlertLevel) string {
	switch level {
	case AlertLevelInfo:
		return "good"
	case AlertLevelWarning:
		return "warning"
	case AlertLevelError:
		return "danger"
	case AlertLevelCritical:
		return "danger"
	default:
		return "#808080"
	}
}

// getAlertSlackEmoji 获取Slack表情符号（用于警报）
func (s *SlackWebhookSender) getAlertSlackEmoji(level AlertLevel) string {
	switch level {
	case AlertLevelInfo:
		return ":information_source:"
	case AlertLevelWarning:
		return ":warning:"
	case AlertLevelError:
		return ":exclamation:"
	case AlertLevelCritical:
		return ":rotating_light:"
	default:
		return ":question:"
	}
}

// GetType 获取发送器类型
func (s *SlackWebhookSender) GetType() string {
	return "slack"
}