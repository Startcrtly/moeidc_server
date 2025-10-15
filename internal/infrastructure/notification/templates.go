package notification

import (
	"bytes"
	"fmt"
	"text/template"
	"time"
)

// SimpleTemplate 简单通知模板
type SimpleTemplate struct {
	name            string
	titleTemplate   *template.Template
	messageTemplate *template.Template
	level           NotificationLevel
	source          string
}

// NewSimpleTemplate 创建简单通知模板
func NewSimpleTemplate(name, titleTmpl, messageTmpl string, level NotificationLevel, source string) (*SimpleTemplate, error) {
	titleTemplate, err := template.New("title").Parse(titleTmpl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse title template: %w", err)
	}
	
	messageTemplate, err := template.New("message").Parse(messageTmpl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse message template: %w", err)
	}
	
	return &SimpleTemplate{
		name:            name,
		titleTemplate:   titleTemplate,
		messageTemplate: messageTemplate,
		level:           level,
		source:          source,
	}, nil
}

// GetName 返回模板名称
func (t *SimpleTemplate) GetName() string {
	return t.name
}

// Render 渲染模板
func (t *SimpleTemplate) Render(data interface{}) (*Notification, error) {
	var titleBuf, messageBuf bytes.Buffer
	
	if err := t.titleTemplate.Execute(&titleBuf, data); err != nil {
		return nil, fmt.Errorf("failed to render title: %w", err)
	}
	
	if err := t.messageTemplate.Execute(&messageBuf, data); err != nil {
		return nil, fmt.Errorf("failed to render message: %w", err)
	}
	
	notification := &Notification{
		Level:     t.level,
		Title:     titleBuf.String(),
		Message:   messageBuf.String(),
		Source:    t.source,
		Timestamp: time.Now(),
		Metadata:  make(map[string]interface{}),
	}
	
	// 如果数据是map，将其添加到元数据中
	if dataMap, ok := data.(map[string]interface{}); ok {
		for k, v := range dataMap {
			notification.Metadata[k] = v
		}
	}
	
	return notification, nil
}

// CacheAlertTemplate 缓存警报模板
type CacheAlertTemplate struct {
	name   string
	source string
}

// NewCacheAlertTemplate 创建缓存警报模板
func NewCacheAlertTemplate() *CacheAlertTemplate {
	return &CacheAlertTemplate{
		name:   "cache_alert",
		source: "cache_monitor",
	}
}

// GetName 返回模板名称
func (t *CacheAlertTemplate) GetName() string {
	return t.name
}

// Render 渲染缓存警报
func (t *CacheAlertTemplate) Render(data interface{}) (*Notification, error) {
	alertData, ok := data.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid data type for cache alert template")
	}
	
	alertType, _ := alertData["type"].(string)
	value, _ := alertData["value"]
	threshold, _ := alertData["threshold"]
	
	var level NotificationLevel
	var title, message string
	
	switch alertType {
	case "hit_rate":
		level = LevelWarning
		title = "缓存命中率警报"
		message = fmt.Sprintf("缓存命中率过低: %.2f%% (阈值: %.2f%%)", 
			value.(float64)*100, threshold.(float64)*100)
	case "response_time":
		level = LevelWarning
		title = "响应时间警报"
		message = fmt.Sprintf("平均响应时间过高: %.2fms (阈值: %.2fms)", 
			value.(float64), threshold.(float64))
	case "consistency_errors":
		level = LevelError
		title = "一致性错误警报"
		message = fmt.Sprintf("检测到一致性错误: %d (阈值: %d)", 
			value.(int64), threshold.(int64))
	case "memory_usage":
		level = LevelCritical
		title = "内存使用警报"
		message = fmt.Sprintf("内存使用过高: %d bytes (阈值: %d bytes)", 
			value.(int64), threshold.(int64))
	default:
		level = LevelInfo
		title = "缓存监控警报"
		message = fmt.Sprintf("未知警报类型: %s", alertType)
	}
	
	notification := &Notification{
		Level:     level,
		Title:     title,
		Message:   message,
		Source:    t.source,
		Timestamp: time.Now(),
		Metadata:  alertData,
	}
	
	return notification, nil
}

// UserActionTemplate 用户操作模板
type UserActionTemplate struct {
	name   string
	source string
}

// NewUserActionTemplate 创建用户操作模板
func NewUserActionTemplate() *UserActionTemplate {
	return &UserActionTemplate{
		name:   "user_action",
		source: "user_service",
	}
}

// GetName 返回模板名称
func (t *UserActionTemplate) GetName() string {
	return t.name
}

// Render 渲染用户操作通知
func (t *UserActionTemplate) Render(data interface{}) (*Notification, error) {
	actionData, ok := data.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid data type for user action template")
	}
	
	action, _ := actionData["action"].(string)
	username, _ := actionData["username"].(string)
	resource, _ := actionData["resource"].(string)
	
	var level NotificationLevel
	var title, message string
	
	switch action {
	case "login":
		level = LevelInfo
		title = "用户登录"
		message = fmt.Sprintf("用户 %s 已登录系统", username)
	case "logout":
		level = LevelInfo
		title = "用户登出"
		message = fmt.Sprintf("用户 %s 已登出系统", username)
	case "permission_denied":
		level = LevelWarning
		title = "权限拒绝"
		message = fmt.Sprintf("用户 %s 尝试访问资源 %s 被拒绝", username, resource)
	case "role_changed":
		level = LevelInfo
		title = "角色变更"
		message = fmt.Sprintf("用户 %s 的角色已更新", username)
	default:
		level = LevelInfo
		title = "用户操作"
		message = fmt.Sprintf("用户 %s 执行了操作: %s", username, action)
	}
	
	notification := &Notification{
		Level:     level,
		Title:     title,
		Message:   message,
		Source:    t.source,
		Timestamp: time.Now(),
		Metadata:  actionData,
	}

	return notification, nil
}

// SystemEventTemplate 系统事件模板
type SystemEventTemplate struct {
	name   string
	source string
}

// NewSystemEventTemplate 创建系统事件模板
func NewSystemEventTemplate() *SystemEventTemplate {
	return &SystemEventTemplate{
		name:   "system_event",
		source: "system",
	}
}

// GetName 返回模板名称
func (t *SystemEventTemplate) GetName() string {
	return t.name
}

// Render 渲染系统事件通知
func (t *SystemEventTemplate) Render(data interface{}) (*Notification, error) {
	eventData, ok := data.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid data type for system event template")
	}
	
	eventType, _ := eventData["type"].(string)
	component, _ := eventData["component"].(string)
	
	var level NotificationLevel
	var title, message string
	
	switch eventType {
	case "startup":
		level = LevelInfo
		title = "系统启动"
		message = fmt.Sprintf("组件 %s 已启动", component)
	case "shutdown":
		level = LevelInfo
		title = "系统关闭"
		message = fmt.Sprintf("组件 %s 已关闭", component)
	case "error":
		level = LevelError
		title = "系统错误"
		message = fmt.Sprintf("组件 %s 发生错误", component)
		if errorMsg, ok := eventData["error"].(string); ok {
			message += fmt.Sprintf(": %s", errorMsg)
		}
	case "health_check_failed":
		level = LevelCritical
		title = "健康检查失败"
		message = fmt.Sprintf("组件 %s 健康检查失败", component)
	default:
		level = LevelInfo
		title = "系统事件"
		message = fmt.Sprintf("组件 %s 发生事件: %s", component, eventType)
	}
	
	notification := &Notification{
		Level:     level,
		Title:     title,
		Message:   message,
		Source:    t.source,
		Timestamp: time.Now(),
		Metadata:  eventData,
	}
	
	return notification, nil
}

// TemplateRegistry 模板注册表
type TemplateRegistry struct {
	templates map[string]NotificationTemplate
}

// NewTemplateRegistry 创建模板注册表
func NewTemplateRegistry() *TemplateRegistry {
	registry := &TemplateRegistry{
		templates: make(map[string]NotificationTemplate),
	}
	
	// 注册默认模板
	registry.RegisterTemplate("cache_alert", NewCacheAlertTemplate())
	registry.RegisterTemplate("user_action", NewUserActionTemplate())
	registry.RegisterTemplate("system_event", NewSystemEventTemplate())
	
	return registry
}

// RegisterTemplate 注册模板
func (r *TemplateRegistry) RegisterTemplate(name string, template NotificationTemplate) {
	r.templates[name] = template
}

// GetTemplate 获取模板
func (r *TemplateRegistry) GetTemplate(name string) (NotificationTemplate, bool) {
	template, exists := r.templates[name]
	return template, exists
}

// RenderTemplate 渲染指定模板
func (r *TemplateRegistry) RenderTemplate(name string, data interface{}) (*Notification, error) {
	template, exists := r.templates[name]
	if !exists {
		return nil, fmt.Errorf("template %s not found", name)
	}
	
	return template.Render(data)
}