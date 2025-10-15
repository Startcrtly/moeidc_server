package config

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"net/http"
)

// Config 应用配置结构
type Config struct {
	App      AppConfig      `yaml:"app" json:"app"`
	Server   ServerConfig   `yaml:"server" json:"server"`
	Database DatabaseConfig `yaml:"database" json:"database"`
	DragonflyDB DragonflyDBConfig `yaml:"dragonflydb" json:"dragonflydb"`
	Logger   LoggerConfig   `yaml:"logger" json:"logger"`
	Auth     AuthConfig     `yaml:"auth" json:"auth"`
	RBAC     RBACConfig     `yaml:"rbac" json:"rbac"`
}

// AppConfig 应用配置
type AppConfig struct {
	Name        string `yaml:"name" json:"name" env:"APP_NAME" default:"ddd-clean-architecture"`
	Version     string `yaml:"version" json:"version" env:"APP_VERSION" default:"1.0.0"`
	Environment string `yaml:"environment" json:"environment" env:"APP_ENV" default:"development"`
	Debug       bool   `yaml:"debug" json:"debug" env:"APP_DEBUG" default:"true"`
	Timezone    string `yaml:"timezone" json:"timezone" env:"APP_TIMEZONE" default:"UTC"`
	FrontendURL string `yaml:"frontend_url" json:"frontend_url" env:"FRONTEND_URL" default:"http://localhost:5173"`
}

// ServerConfig HTTP服务器配置
type ServerConfig struct {
	Host         string        `yaml:"host" json:"host" env:"SERVER_HOST" default:"localhost"`
	Port         int           `yaml:"port" json:"port" env:"SERVER_PORT" default:"8080"`
	ReadTimeout  time.Duration `yaml:"read_timeout" json:"read_timeout" env:"SERVER_READ_TIMEOUT" default:"30s"`
	WriteTimeout time.Duration `yaml:"write_timeout" json:"write_timeout" env:"SERVER_WRITE_TIMEOUT" default:"30s"`
	IdleTimeout  time.Duration `yaml:"idle_timeout" json:"idle_timeout" env:"SERVER_IDLE_TIMEOUT" default:"60s"`
	Mode         string        `yaml:"mode" json:"mode" env:"SERVER_MODE" default:"release"`
	CORS         CORSConfig    `yaml:"cors" json:"cors"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver          string        `yaml:"driver" json:"driver" env:"DB_DRIVER" default:"postgres"`
	Host            string        `yaml:"host" json:"host" env:"DB_HOST" default:"localhost"`
	Port            int           `yaml:"port" json:"port" env:"DB_PORT" default:"5432"`
	Database        string        `yaml:"database" json:"database" env:"DB_DATABASE" default:"app_db"`
	Username        string        `yaml:"username" json:"username" env:"DB_USERNAME" default:"postgres"`
	Password        string        `yaml:"password" json:"password" env:"DB_PASSWORD" default:""`
	SSLMode         string        `yaml:"ssl_mode" json:"ssl_mode" env:"DB_SSL_MODE" default:"disable"`
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns" env:"DB_MAX_OPEN_CONNS" default:"25"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns" env:"DB_MAX_IDLE_CONNS" default:"5"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime" env:"DB_CONN_MAX_LIFETIME" default:"5m"`
}

// DragonflyDBConfig DragonflyDB配置
type DragonflyDBConfig struct {
	Host         string        `yaml:"host" json:"host" env:"DRAGONFLYDB_HOST" default:"localhost"`
	Port         int           `yaml:"port" json:"port" env:"DRAGONFLYDB_PORT" default:"6379"`
	Password     string        `yaml:"password" json:"password" env:"DRAGONFLYDB_PASSWORD" default:""`
	Database     int           `yaml:"database" json:"database" env:"DRAGONFLYDB_DATABASE" default:"0"`
	PoolSize     int           `yaml:"pool_size" json:"pool_size" env:"DRAGONFLYDB_POOL_SIZE" default:"10"`
	MinIdleConns int           `yaml:"min_idle_conns" json:"min_idle_conns" env:"DRAGONFLYDB_MIN_IDLE_CONNS" default:"5"`
	DialTimeout  time.Duration `yaml:"dial_timeout" json:"dial_timeout" env:"DRAGONFLYDB_DIAL_TIMEOUT" default:"5s"`
	ReadTimeout  time.Duration `yaml:"read_timeout" json:"read_timeout" env:"DRAGONFLYDB_READ_TIMEOUT" default:"3s"`
	WriteTimeout time.Duration `yaml:"write_timeout" json:"write_timeout" env:"DRAGONFLYDB_WRITE_TIMEOUT" default:"3s"`
}

// LoggerConfig 日志配置
type LoggerConfig struct {
	Level      string `yaml:"level" json:"level" env:"LOG_LEVEL" default:"info"`
	Format     string `yaml:"format" json:"format" env:"LOG_FORMAT" default:"json"`
	Output     string `yaml:"output" json:"output" env:"LOG_OUTPUT" default:"stdout"`
	Filename   string `yaml:"filename" json:"filename" env:"LOG_FILENAME" default:""`
	MaxSize    int    `yaml:"max_size" json:"max_size" env:"LOG_MAX_SIZE" default:"100"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups" env:"LOG_MAX_BACKUPS" default:"3"`
	MaxAge     int    `yaml:"max_age" json:"max_age" env:"LOG_MAX_AGE" default:"28"`
	Compress   bool   `yaml:"compress" json:"compress" env:"LOG_COMPRESS" default:"true"`
}

// AuthConfig 认证配置
type AuthConfig struct {
	CookieName     string        `yaml:"cookie_name" json:"cookie_name" env:"AUTH_COOKIE_NAME" default:"session_id"`
	CookieDomain   string        `yaml:"cookie_domain" json:"cookie_domain" env:"AUTH_COOKIE_DOMAIN" default:""`
	CookiePath     string        `yaml:"cookie_path" json:"cookie_path" env:"AUTH_COOKIE_PATH" default:"/"`
	CookieSecure   bool          `yaml:"cookie_secure" json:"cookie_secure" env:"AUTH_COOKIE_SECURE" default:"false"`
	CookieHttpOnly bool          `yaml:"cookie_http_only" json:"cookie_http_only" env:"AUTH_COOKIE_HTTP_ONLY" default:"true"`
	CookieSameSite string        `yaml:"cookie_same_site" json:"cookie_same_site" env:"AUTH_COOKIE_SAME_SITE" default:"Lax"`
	SessionTimeout time.Duration `yaml:"session_timeout" json:"session_timeout" env:"AUTH_SESSION_TIMEOUT" default:"24h"`
	JWT            JWTConfig     `yaml:"jwt" json:"jwt"`
}

// JWTConfig JWT配置
type JWTConfig struct {
	SecretKey string        `yaml:"secret_key" json:"secret_key" env:"JWT_SECRET_KEY" default:"change-me-in-production"`
	Issuer    string        `yaml:"issuer" json:"issuer" env:"JWT_ISSUER" default:"ddd-clean-architecture"`
	Duration  time.Duration `yaml:"duration" json:"duration" env:"JWT_DURATION" default:"24h"`
}

// RBACConfig RBAC权限配置
type RBACConfig struct {
	// 是否启用RBAC
	Enabled bool `yaml:"enabled" json:"enabled" env:"RBAC_ENABLED" default:"true"`
	// 是否在启动时初始化默认数据
	SeedDefaultData bool `yaml:"seed_default_data" json:"seed_default_data" env:"RBAC_SEED_DEFAULT_DATA" default:"true"`
	// 是否预热缓存
	PreloadCache bool `yaml:"preload_cache" json:"preload_cache" env:"RBAC_PRELOAD_CACHE" default:"true"`
	// 缓存配置
	Cache RBACCacheConfig `yaml:"cache" json:"cache"`
	// 审计配置
	Audit RBACAuditConfig `yaml:"audit" json:"audit"`
}

// RBACCacheConfig RBAC缓存配置
type RBACCacheConfig struct {
	// 是否启用缓存
	Enabled bool `yaml:"enabled" json:"enabled" env:"RBAC_CACHE_ENABLED" default:"true"`
	// 用户权限缓存过期时间
	UserPermissionTTL time.Duration `yaml:"user_permission_ttl" json:"user_permission_ttl" env:"RBAC_CACHE_USER_PERMISSION_TTL" default:"1h"`
	// 角色权限缓存过期时间
	RolePermissionTTL time.Duration `yaml:"role_permission_ttl" json:"role_permission_ttl" env:"RBAC_CACHE_ROLE_PERMISSION_TTL" default:"24h"`
	// 缓存键前缀
	KeyPrefix string `yaml:"key_prefix" json:"key_prefix" env:"RBAC_CACHE_KEY_PREFIX" default:"rbac:"`
}

// RBACAuditConfig RBAC审计配置
type RBACAuditConfig struct {
	// 是否启用审计日志
	Enabled bool `yaml:"enabled" json:"enabled" env:"RBAC_AUDIT_ENABLED" default:"true"`
	// 是否记录权限检查
	LogPermissionChecks bool `yaml:"log_permission_checks" json:"log_permission_checks" env:"RBAC_AUDIT_LOG_PERMISSION_CHECKS" default:"false"`
	// 是否记录角色变更
	LogRoleChanges bool `yaml:"log_role_changes" json:"log_role_changes" env:"RBAC_AUDIT_LOG_ROLE_CHANGES" default:"true"`
	// 是否记录权限变更
	LogPermissionChanges bool `yaml:"log_permission_changes" json:"log_permission_changes" env:"RBAC_AUDIT_LOG_PERMISSION_CHANGES" default:"true"`
	// 审计日志保留天数
	RetentionDays int `yaml:"retention_days" json:"retention_days" env:"RBAC_AUDIT_RETENTION_DAYS" default:"90"`
	// 是否启用异步处理
	EnableAsync bool `yaml:"enable_async" json:"enable_async" env:"RBAC_AUDIT_ENABLE_ASYNC" default:"true"`
	// 批处理大小
	BatchSize int `yaml:"batch_size" json:"batch_size" env:"RBAC_AUDIT_BATCH_SIZE" default:"100"`
	// 刷新间隔
	FlushInterval time.Duration `yaml:"flush_interval" json:"flush_interval" env:"RBAC_AUDIT_FLUSH_INTERVAL" default:"5s"`
	// 队列大小
	QueueSize int `yaml:"queue_size" json:"queue_size" env:"RBAC_AUDIT_QUEUE_SIZE" default:"10000"`
	// 最大重试次数
	MaxRetries int `yaml:"max_retries" json:"max_retries" env:"RBAC_AUDIT_MAX_RETRIES" default:"3"`
	// 重试延迟
	RetryDelay time.Duration `yaml:"retry_delay" json:"retry_delay" env:"RBAC_AUDIT_RETRY_DELAY" default:"1s"`
}

// CORSConfig CORS配置
type CORSConfig struct {
	AllowOrigins     []string      `yaml:"allow_origins" json:"allow_origins" env:"CORS_ALLOW_ORIGINS"` // 允许的源
	AllowMethods     []string      `yaml:"allow_methods" json:"allow_methods"`                         // 允许的方法
	AllowHeaders     []string      `yaml:"allow_headers" json:"allow_headers"`                         // 允许的头部
	ExposeHeaders    []string      `yaml:"expose_headers" json:"expose_headers"`                       // 暴露的头部
	AllowCredentials bool          `yaml:"allow_credentials" json:"allow_credentials"`                 // 是否允许凭证
	MaxAge           time.Duration `yaml:"max_age" json:"max_age"`                                     // 预检请求缓存时间
}

// GetDSN 获取数据库连接字符串
func (d *DatabaseConfig) GetDSN() string {
	switch strings.ToLower(d.Driver) {
	case "postgres", "postgresql":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			d.Host, d.Port, d.Username, d.Password, d.Database, d.SSLMode)
	default:
		return ""
	}
}

// GetDragonflyDBAddr 获取DragonflyDB地址
func (d *DragonflyDBConfig) GetDragonflyDBAddr() string {
	return fmt.Sprintf("%s:%d", d.Host, d.Port)
}

// GetRedisAddr 获取Redis兼容地址（为了兼容性保留）
func (d *DragonflyDBConfig) GetRedisAddr() string {
	return d.GetDragonflyDBAddr()
}

// IsProduction 检查是否为生产环境
func (a *AppConfig) IsProduction() bool {
	return strings.ToLower(a.Environment) == "production"
}

// IsDevelopment 检查是否为开发环境
func (a *AppConfig) IsDevelopment() bool {
	return strings.ToLower(a.Environment) == "development"
}

// IsTest 检查是否为测试环境
func (a *AppConfig) IsTest() bool {
	return strings.ToLower(a.Environment) == "test"
}

// Validate 验证配置
func (c *Config) Validate() error {
	var errors []string

	// 验证应用配置
	if c.App.Name == "" {
		errors = append(errors, "app.name is required")
	}

	// 验证服务器配置
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		errors = append(errors, "server.port must be between 1 and 65535")
	}

	// 验证数据库配置
	if c.Database.Driver == "" {
		errors = append(errors, "database.driver is required")
	}
	if c.Database.Host == "" {
		errors = append(errors, "database.host is required")
	}
	if c.Database.Database == "" {
		errors = append(errors, "database.database is required")
	}

	// 验证DragonflyDB配置
	if c.DragonflyDB.Host == "" {
		errors = append(errors, "dragonflydb.host is required")
	}

	// 验证RBAC配置
	if c.RBAC.Enabled {
		if c.RBAC.Cache.Enabled && c.DragonflyDB.Host == "" {
			errors = append(errors, "dragonflydb is required when RBAC cache is enabled")
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed: %s", strings.Join(errors, "; "))
	}

	return nil
}

// ApplyDefaults 应用默认值
func (c *Config) ApplyDefaults() {
	applyStructDefaults(reflect.ValueOf(c).Elem())
}

// ApplyEnvironmentVariables 应用环境变量
func (c *Config) ApplyEnvironmentVariables() {
	applyEnvironmentVariables(reflect.ValueOf(c).Elem())
}

// applyStructDefaults 递归应用结构体默认值
func applyStructDefaults(v reflect.Value) {
	if v.Kind() != reflect.Struct {
		return
	}

	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)

		// 跳过未导出的字段
		if !field.CanSet() {
			continue
		}

		// 递归处理嵌套结构体
		if field.Kind() == reflect.Struct {
			applyStructDefaults(field)
			continue
		}

		// 应用默认值
		defaultValue := fieldType.Tag.Get("default")
		if defaultValue != "" && isZeroValue(field) {
			setFieldValue(field, defaultValue)
		}
	}
}

// applyEnvironmentVariables 递归应用环境变量
func applyEnvironmentVariables(v reflect.Value) {
	if v.Kind() != reflect.Struct {
		return
	}

	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)

		// 跳过未导出的字段
		if !field.CanSet() {
			continue
		}

		// 递归处理嵌套结构体
		if field.Kind() == reflect.Struct {
			applyEnvironmentVariables(field)
			continue
		}

		// 特殊处理CORS AllowOrigins字段
		if fieldType.Name == "AllowOrigins" && fieldType.Type.String() == "[]string" {
			envKey := fieldType.Tag.Get("env")
			if envKey != "" {
				if envValue := os.Getenv(envKey); envValue != "" {
					origins := strings.Split(envValue, ",")
					for i, origin := range origins {
						origins[i] = strings.TrimSpace(origin)
					}
					field.Set(reflect.ValueOf(origins))
				}
			}
			continue
		}

		// 应用环境变量
		envKey := fieldType.Tag.Get("env")
		if envKey != "" {
			if envValue := os.Getenv(envKey); envValue != "" {
				setFieldValue(field, envValue)
			}
		}
	}
}

// isZeroValue 检查字段是否为零值
func isZeroValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		return v.String() == ""
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Bool:
		return !v.Bool()
	default:
		return false
	}
}

// setFieldValue 设置字段值
func setFieldValue(field reflect.Value, value string) {
	switch field.Kind() {
	case reflect.String:
		field.SetString(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if field.Type() == reflect.TypeOf(time.Duration(0)) {
			// 处理时间间隔
			if duration, err := time.ParseDuration(value); err == nil {
				field.SetInt(int64(duration))
			}
		} else {
			if intValue, err := strconv.ParseInt(value, 10, 64); err == nil {
				field.SetInt(intValue)
			}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if uintValue, err := strconv.ParseUint(value, 10, 64); err == nil {
			field.SetUint(uintValue)
		}
	case reflect.Float32, reflect.Float64:
		if floatValue, err := strconv.ParseFloat(value, 64); err == nil {
			field.SetFloat(floatValue)
		}
	case reflect.Bool:
		if boolValue, err := strconv.ParseBool(value); err == nil {
			field.SetBool(boolValue)
		}
	}
}

// DefaultCORSConfig 默认CORS配置
func DefaultCORSConfig() *CORSConfig {
	return &CORSConfig{
		AllowOrigins: []string{}, // 默认为空，将从环境变量或前端URL配置中获取
		AllowMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodHead,
			http.MethodOptions,
		},
		AllowHeaders: []string{
			"Origin",
			"Content-Length",
			"Content-Type",
			"Authorization",
			"X-Requested-With",
			"X-Request-ID",
			"Accept",
			"Cache-Control",
		},
		ExposeHeaders: []string{
			"X-Total-Count",
			"X-Page",
			"X-Page-Size",
			"X-Total-Pages",
			"X-Request-ID",
		},
		AllowCredentials: true, // 允许携带Cookie
		MaxAge:           12 * time.Hour,
	}
}
