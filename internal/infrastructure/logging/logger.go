package logging

import "context"

// Field 日志字段
type Field struct {
	Key   string
	Value interface{}
}

// NewField 创建新的日志字段
func NewField(key string, value interface{}) Field {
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
	Level      string `yaml:"level" env:"LEVEL" default:"info"`
	Format     string `yaml:"format" env:"FORMAT" default:"json"`
	Output     string `yaml:"output" env:"OUTPUT" default:"stdout"`
	Filename   string `yaml:"filename" env:"FILENAME" default:""`
	MaxSize    int    `yaml:"max_size" env:"MAX_SIZE" default:"100"`
	MaxBackups int    `yaml:"max_backups" env:"MAX_BACKUPS" default:"3"`
	MaxAge     int    `yaml:"max_age" env:"MAX_AGE" default:"28"`
	Compress   bool   `yaml:"compress" env:"COMPRESS" default:"true"`
	TimeFormat string `yaml:"time_format" env:"TIME_FORMAT" default:"2006-01-02T15:04:05.000Z07:00"`
}
