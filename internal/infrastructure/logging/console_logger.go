package logging

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"
)

// ConsoleLogger 控制台日志实现
type ConsoleLogger struct {
	level  LogLevel
	fields []Field
	logger *log.Logger
}

// NewConsoleLogger 创建控制台日志器
func NewConsoleLogger(level LogLevel) *ConsoleLogger {
	return &ConsoleLogger{
		level:  level,
		fields: make([]Field, 0),
		logger: log.New(os.Stdout, "", 0),
	}
}

// Debug 记录调试日志
func (l *ConsoleLogger) Debug(msg string, fields ...Field) {
	if l.level <= DebugLevel {
		l.log("DEBUG", msg, fields...)
	}
}

// Info 记录信息日志
func (l *ConsoleLogger) Info(msg string, fields ...Field) {
	if l.level <= InfoLevel {
		l.log("INFO", msg, fields...)
	}
}

// Warn 记录警告日志
func (l *ConsoleLogger) Warn(msg string, fields ...Field) {
	if l.level <= WarnLevel {
		l.log("WARN", msg, fields...)
	}
}

// Error 记录错误日志
func (l *ConsoleLogger) Error(msg string, fields ...Field) {
	if l.level <= ErrorLevel {
		l.log("ERROR", msg, fields...)
	}
}

// With 添加字段
func (l *ConsoleLogger) With(fields ...Field) Logger {
	newFields := make([]Field, len(l.fields)+len(fields))
	copy(newFields, l.fields)
	copy(newFields[len(l.fields):], fields)

	return &ConsoleLogger{
		level:  l.level,
		fields: newFields,
		logger: l.logger,
	}
}

// WithContext 添加上下文
func (l *ConsoleLogger) WithContext(ctx context.Context) Logger {
	// 简单实现，可以后续扩展
	return l
}

// log 内部日志记录方法
func (l *ConsoleLogger) log(level, msg string, fields ...Field) {
	timestamp := time.Now().Format("2006-01-02T15:04:05.000Z07:00")

	// 合并所有字段
	allFields := make([]Field, len(l.fields)+len(fields))
	copy(allFields, l.fields)
	copy(allFields[len(l.fields):], fields)

	// 构建日志消息
	logMsg := fmt.Sprintf("[%s] %s: %s", timestamp, level, msg)

	// 添加字段信息
	if len(allFields) > 0 {
		logMsg += " |"
		for _, field := range allFields {
			logMsg += fmt.Sprintf(" %s=%v", field.Key, field.Value)
		}
	}

	l.logger.Println(logMsg)
}

// ParseLogLevel 解析日志级别
func ParseLogLevel(level string) LogLevel {
	switch level {
	case "debug":
		return DebugLevel
	case "info":
		return InfoLevel
	case "warn":
		return WarnLevel
	case "error":
		return ErrorLevel
	default:
		return InfoLevel
	}
}
