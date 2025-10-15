package notification

import (
	"bytes"
	"context"
	"fmt"
	"net/smtp"
	"strings"
	"text/template"
	"time"
)

// EmailConfig 邮件配置
type EmailConfig struct {
	SMTPHost     string            `json:"smtp_host"`
	SMTPPort     int               `json:"smtp_port"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
	From         string            `json:"from"`
	To           []string          `json:"to"`
	CC           []string          `json:"cc,omitempty"`
	BCC          []string          `json:"bcc,omitempty"`
	EnableTLS    bool              `json:"enable_tls"`
	Timeout      time.Duration     `json:"timeout"`
	Headers      map[string]string `json:"headers,omitempty"`
	Template     string            `json:"template,omitempty"`
}

// EmailSender 邮件发送器
type EmailSender struct {
	config *EmailConfig
}

// NewEmailSender 创建邮件发送器
func NewEmailSender(config *EmailConfig) *EmailSender {
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	return &EmailSender{
		config: config,
	}
}

// Send 发送通知
func (s *EmailSender) Send(ctx context.Context, notification *Notification) error {
	if s.config == nil {
		return fmt.Errorf("email config is not set")
	}
	
	// 构建邮件内容
	subject := s.buildSubject(notification)
	body := s.buildBody(notification)
	
	// 发送邮件
	return s.sendEmail(ctx, subject, body)
}

// GetType 获取发送器类型
func (s *EmailSender) GetType() string {
	return "email"
}

// buildSubject 构建邮件主题
func (s *EmailSender) buildSubject(notification *Notification) string {
	levelStr := strings.ToUpper(notification.Level.String())
	
	if notification.Title != "" {
		return fmt.Sprintf("[%s] %s", levelStr, notification.Title)
	}
	
	return fmt.Sprintf("[%s] Notification - %s", levelStr, notification.Timestamp.Format("2006-01-02 15:04:05"))
}

// buildBody 构建邮件正文
func (s *EmailSender) buildBody(notification *Notification) string {
	var body strings.Builder
	
	// 如果有自定义模板，使用模板
	if s.config.Template != "" {
		tmpl, err := template.New("email").Parse(s.config.Template)
		if err == nil {
			var tmplBuf bytes.Buffer
			data := map[string]interface{}{
				"Level":     notification.Level.String(),
				"Title":     notification.Title,
				"Message":   notification.Message,
				"Timestamp": notification.Timestamp,
				"Source":    notification.Source,
				"Metadata":  notification.Metadata,
			}
			
			if err := tmpl.Execute(&tmplBuf, data); err == nil {
				body.WriteString(tmplBuf.String())
				body.WriteString("\n\n")
			} else {
				// 如果模板执行失败，回退到默认格式
				body.WriteString("Template execution failed, using default format:\n\n")
			}
		} else {
			// 如果模板解析失败，回退到默认格式
			body.WriteString("Template parsing failed, using default format:\n\n")
		}
	}
	
	body.WriteString("System Notification\n")
	body.WriteString("==================\n\n")
	
	body.WriteString(fmt.Sprintf("Level: %s\n", strings.ToUpper(notification.Level.String())))
	if notification.Title != "" {
		body.WriteString(fmt.Sprintf("Title: %s\n", notification.Title))
	}
	body.WriteString(fmt.Sprintf("Message: %s\n", notification.Message))
	body.WriteString(fmt.Sprintf("Timestamp: %s\n", notification.Timestamp.Format("2006-01-02 15:04:05")))
	
	if notification.Source != "" {
		body.WriteString(fmt.Sprintf("Source: %s\n", notification.Source))
	}
	
	// 添加元数据
	if len(notification.Metadata) > 0 {
		body.WriteString("\nAdditional Information:\n")
		body.WriteString("-----------------------\n")
		for key, value := range notification.Metadata {
			body.WriteString(fmt.Sprintf("%s: %v\n", key, value))
		}
	}
	
	body.WriteString("\n")
	body.WriteString("This is an automated message from the System Notification Service.\n")
	
	return body.String()
}

// sendEmail 发送邮件
func (s *EmailSender) sendEmail(ctx context.Context, subject, body string) error {
	// 构建收件人列表
	recipients := make([]string, 0)
	recipients = append(recipients, s.config.To...)
	recipients = append(recipients, s.config.CC...)
	recipients = append(recipients, s.config.BCC...)
	
	if len(recipients) == 0 {
		return fmt.Errorf("no recipients specified")
	}
	
	// 构建邮件头
	headers := make(map[string]string)
	headers["From"] = s.config.From
	headers["To"] = strings.Join(s.config.To, ",")
	if len(s.config.CC) > 0 {
		headers["CC"] = strings.Join(s.config.CC, ",")
	}
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/plain; charset=UTF-8"
	headers["Date"] = time.Now().Format(time.RFC1123Z)
	
	// 添加自定义头部
	for k, v := range s.config.Headers {
		headers[k] = v
	}
	
	// 构建完整邮件内容
	message := ""
	for k, v := range headers {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + body
	
	// SMTP 服务器地址
	addr := fmt.Sprintf("%s:%d", s.config.SMTPHost, s.config.SMTPPort)
	
	// 认证信息
	auth := smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.SMTPHost)
	
	// 创建带超时的上下文
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	
	// 发送邮件
	done := make(chan error, 1)
	go func() {
		done <- smtp.SendMail(addr, auth, s.config.From, recipients, []byte(message))
	}()
	
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("failed to send email: %w", err)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("email sending timeout: %w", ctx.Err())
	}
}

// DefaultEmailConfig 默认邮件配置
func DefaultEmailConfig() *EmailConfig {
	return &EmailConfig{
		SMTPHost:  "smtp.gmail.com",
		SMTPPort:  587,
		EnableTLS: true,
		Timeout:   30 * time.Second,
		Headers:   make(map[string]string),
	}
}