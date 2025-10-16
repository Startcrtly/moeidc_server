package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
)

// SlogLogger 基于 slog 的日志实现
type SlogLogger struct {
	logger *slog.Logger
	level  LogLevel
	fields []Field
}

// NewSlogLogger 创建新的 slog 日志器
func NewSlogLogger(level LogLevel, output io.Writer) *SlogLogger {
	if output == nil {
		output = os.Stdout
	}

	var slogLevel slog.Level
	switch level {
	case DebugLevel:
		slogLevel = slog.LevelDebug
	case InfoLevel:
		slogLevel = slog.LevelInfo
	case WarnLevel:
		slogLevel = slog.LevelWarn
	case ErrorLevel:
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: slogLevel,
	}

	handler := slog.NewJSONHandler(output, opts)
	logger := slog.New(handler)

	return &SlogLogger{
		logger: logger,
		level:  level,
		fields: make([]Field, 0),
	}
}

// NewDefaultLogger 创建默认日志器
func NewDefaultLogger() *SlogLogger {
	return NewSlogLogger(InfoLevel, os.Stdout)
}

// Debug 记录调试日志
func (l *SlogLogger) Debug(msg string, fields ...Field) {
	if l.level > DebugLevel {
		return
	}
	l.log(slog.LevelDebug, msg, fields...)
}

// Info 记录信息日志
func (l *SlogLogger) Info(msg string, fields ...Field) {
	if l.level > InfoLevel {
		return
	}
	l.log(slog.LevelInfo, msg, fields...)
}

// Warn 记录警告日志
func (l *SlogLogger) Warn(msg string, fields ...Field) {
	if l.level > WarnLevel {
		return
	}
	l.log(slog.LevelWarn, msg, fields...)
}

// Error 记录错误日志
func (l *SlogLogger) Error(msg string, fields ...Field) {
	l.log(slog.LevelError, msg, fields...)
}

// With 添加字段并返回新的日志器
func (l *SlogLogger) With(fields ...Field) Logger {
	newFields := make([]Field, len(l.fields)+len(fields))
	copy(newFields, l.fields)
	copy(newFields[len(l.fields):], fields)

	return &SlogLogger{
		logger: l.logger,
		level:  l.level,
		fields: newFields,
	}
}

// WithContext 添加上下文并返回新的日志器
func (l *SlogLogger) WithContext(ctx context.Context) Logger {
	// 从上下文中提取相关信息
	var contextFields []Field
	
	// 可以从上下文中提取 trace ID, user ID 等信息
	if traceID := ctx.Value("trace_id"); traceID != nil {
		contextFields = append(contextFields, NewField("trace_id", traceID))
	}
	
	if userID := ctx.Value("user_id"); userID != nil {
		contextFields = append(contextFields, NewField("user_id", userID))
	}

	return l.With(contextFields...)
}

// log 内部日志记录方法
func (l *SlogLogger) log(level slog.Level, msg string, fields ...Field) {
	// 合并所有字段
	allFields := make([]Field, len(l.fields)+len(fields))
	copy(allFields, l.fields)
	copy(allFields[len(l.fields):], fields)

	// 转换为 slog 属性
	attrs := make([]slog.Attr, len(allFields))
	for i, field := range allFields {
		attrs[i] = slog.Any(field.Key, field.Value)
	}

	// 记录日志
	l.logger.LogAttrs(context.Background(), level, msg, attrs...)
}

// SetLevel 设置日志级别
func (l *SlogLogger) SetLevel(level LogLevel) {
	l.level = level
}

// GetLevel 获取日志级别
func (l *SlogLogger) GetLevel() LogLevel {
	return l.level
}

// SlogLoggerFactory slog 日志工厂
type SlogLoggerFactory struct {
	globalLevel LogLevel
	output      io.Writer
}

// NewSlogLoggerFactory 创建 slog 日志工厂
func NewSlogLoggerFactory(output io.Writer) *SlogLoggerFactory {
	if output == nil {
		output = os.Stdout
	}
	
	return &SlogLoggerFactory{
		globalLevel: InfoLevel,
		output:      output,
	}
}

// CreateLogger 创建日志器
func (f *SlogLoggerFactory) CreateLogger(name string) Logger {
	logger := NewSlogLogger(f.globalLevel, f.output)
	return logger.With(NewField("logger", name))
}

// CreateLoggerWithConfig 使用配置创建日志器
func (f *SlogLoggerFactory) CreateLoggerWithConfig(name string, config LoggerConfig) Logger {
	var output io.Writer = f.output
	
	if config.Output == "file" && config.Filename != "" {
		file, err := os.OpenFile(config.Filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err == nil {
			output = file
		}
	}
	
	logger := NewSlogLogger(config.Level, output)
	return logger.With(NewField("logger", name))
}

// SetGlobalLevel 设置全局日志级别
func (f *SlogLoggerFactory) SetGlobalLevel(level LogLevel) {
	f.globalLevel = level
}

// GetGlobalLevel 获取全局日志级别
func (f *SlogLoggerFactory) GetGlobalLevel() LogLevel {
	return f.globalLevel
}