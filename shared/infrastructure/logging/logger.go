package logging

import "context"

// Field 日志字段
type Field struct {
	Key   string
	Value any
}

// NewField 创建新的日志字段
func NewField(key string, value any) Field {
	return Field{Key: key, Value: value}
}

// Logger 日志接口
type Logger interface {
	Debug(msg string, fields ...Field)
	Info(msg string, fields ...Field)
	Warn(msg string, fields ...Field)
	Error(msg string, fields ...Field)
	With(fields ...Field) Logger
	WithContext(ctx context.Context) Logger
}

// LogLevel 日志级别
type LogLevel int

const (
	DebugLevel LogLevel = iota
	InfoLevel
	WarnLevel
	ErrorLevel
)

// String 返回日志级别字符串
func (l LogLevel) String() string {
	switch l {
	case DebugLevel:
		return "debug"
	case InfoLevel:
		return "info"
	case WarnLevel:
		return "warn"
	case ErrorLevel:
		return "error"
	default:
		return "unknown"
	}
}

// LoggerConfig 日志配置
type LoggerConfig struct {
	Level      LogLevel `json:"level" yaml:"level"`
	Format     string   `json:"format" yaml:"format"`
	Output     string   `json:"output" yaml:"output"`
	Filename   string   `json:"filename" yaml:"filename"`
	MaxSize    int      `json:"max_size" yaml:"max_size"`
	MaxAge     int      `json:"max_age" yaml:"max_age"`
	MaxBackups int      `json:"max_backups" yaml:"max_backups"`
	Compress   bool     `json:"compress" yaml:"compress"`
}

// LoggerFactory 日志工厂接口
type LoggerFactory interface {
	CreateLogger(name string) Logger
	CreateLoggerWithConfig(name string, config LoggerConfig) Logger
	SetGlobalLevel(level LogLevel)
	GetGlobalLevel() LogLevel
}

// LoggerAdapter 日志适配器接口
type LoggerAdapter interface {
	Log(level LogLevel, msg string, fields ...Field)
	IsEnabled(level LogLevel) bool
	Close() error
}

// StructuredLogger 结构化日志接口
type StructuredLogger interface {
	Logger
	LogWithLevel(level LogLevel, msg string, fields ...Field)
	SetLevel(level LogLevel)
	GetLevel() LogLevel
}

// AsyncLogger 异步日志接口
type AsyncLogger interface {
	Logger
	Flush() error
	SetBufferSize(size int)
	GetBufferSize() int
}