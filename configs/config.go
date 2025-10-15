package configs

import (
	"fmt"
	"time"
)

// Config 应用配置结构
type Config struct {
	Server   ServerConfig   `yaml:"server" env:"SERVER"`
	Database DatabaseConfig `yaml:"database" env:"DATABASE"`
	DragonflyDB    DragonflyDBConfig    `yaml:"dragonflydb" env:"DRAGONFLYDB"`
	Logger   LoggerConfig   `yaml:"logger" env:"LOGGER"`
}

// ServerConfig HTTP服务器配置
type ServerConfig struct {
	Host         string        `yaml:"host" env:"HOST" default:"localhost"`
	Port         int           `yaml:"port" env:"PORT" default:"8080"`
	ReadTimeout  time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT" default:"30s"`
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" default:"30s"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver   string `yaml:"driver" env:"DRIVER" default:"postgres"`
	Host     string `yaml:"host" env:"HOST" default:"localhost"`
	Port     int    `yaml:"port" env:"PORT" default:"5432"`
	Database string `yaml:"database" env:"DATABASE"`
	Username string `yaml:"username" env:"USERNAME"`
	Password string `yaml:"password" env:"PASSWORD"`
	SSLMode  string `yaml:"ssl_mode" env:"SSL_MODE" default:"disable"`
}

// LoggerConfig 日志配置
type LoggerConfig struct {
	Level      string `yaml:"level" env:"LEVEL" default:"info"`
	Format     string `yaml:"format" env:"FORMAT" default:"json"`
	Output     string `yaml:"output" env:"OUTPUT" default:"stdout"`
	TimeFormat string `yaml:"time_format" env:"TIME_FORMAT" default:"2006-01-02T15:04:05.000Z07:00"`
}

// DragonflyDBConfig DragonflyDB配置
type DragonflyDBConfig struct {
	Host         string        `yaml:"host" env:"HOST" default:"localhost"`
	Port         int           `yaml:"port" env:"PORT" default:"6379"`
	Password     string        `yaml:"password" env:"PASSWORD" default:""`
	Database     int           `yaml:"database" env:"DATABASE" default:"0"`
	PoolSize     int           `yaml:"pool_size" env:"POOL_SIZE" default:"10"`
	MinIdleConns int           `yaml:"min_idle_conns" env:"MIN_IDLE_CONNS" default:"5"`
	DialTimeout  time.Duration `yaml:"dial_timeout" env:"DIAL_TIMEOUT" default:"5s"`
	ReadTimeout  time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT" default:"3s"`
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" default:"3s"`
}

// GetDSN 获取数据库连接字符串
func (d *DatabaseConfig) GetDSN() string {
	switch d.Driver {
	case "postgres":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			d.Host, d.Port, d.Username, d.Password, d.Database, d.SSLMode)
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			d.Username, d.Password, d.Host, d.Port, d.Database)
	default:
		return ""
	}
}

// GetDragonflyDBAddr 获取DragonflyDB地址
func (k *DragonflyDBConfig) GetDragonflyDBAddr() string {
	return fmt.Sprintf("%s:%d", k.Host, k.Port)
}