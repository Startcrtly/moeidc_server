package notification

import (
	"context"
	"time"
)

// NotificationLevel 通知级别
type NotificationLevel int

const (
	LevelInfo NotificationLevel = iota
	LevelWarning
	LevelError
	LevelCritical
)

// String 返回通知级别的字符串表示
func (l NotificationLevel) String() string {
	switch l {
	case LevelInfo:
		return "info"
	case LevelWarning:
		return "warning"
	case LevelError:
		return "error"
	case LevelCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// Notification 通知消息结构
type Notification struct {
	Level     NotificationLevel      `json:"level"`
	Title     string                 `json:"title"`
	Message   string                 `json:"message"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
	Source    string                 `json:"source,omitempty"`
}

// NotificationSender 通知发送器接口
type NotificationSender interface {
	Send(ctx context.Context, notification *Notification) error
	GetType() string
}

// NotificationService 通知服务接口
type NotificationService interface {
	// 注册通知发送器
	RegisterSender(senderType string, sender NotificationSender) error
	
	// 移除通知发送器
	UnregisterSender(senderType string) error
	
	// 发送通知到指定类型的发送器
	SendTo(ctx context.Context, senderType string, notification *Notification) error
	
	// 发送通知到所有注册的发送器
	SendToAll(ctx context.Context, notification *Notification) error
	
	// 批量发送通知
	SendBatch(ctx context.Context, senderTypes []string, notifications []*Notification) error
	
	// 获取已注册的发送器类型列表
	GetRegisteredSenders() []string
}

// NotificationTemplate 通知模板接口
type NotificationTemplate interface {
	Render(data interface{}) (*Notification, error)
	GetName() string
}

// NotificationFilter 通知过滤器接口
type NotificationFilter interface {
	ShouldSend(notification *Notification) bool
}

// NotificationMiddleware 通知中间件接口
type NotificationMiddleware interface {
	Process(ctx context.Context, notification *Notification, next func(context.Context, *Notification) error) error
}