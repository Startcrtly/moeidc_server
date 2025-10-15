package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Loader 配置加载器接口
type Loader interface {
	Load(paths ...string) (*Config, error)
	LoadFromReader(reader io.Reader, format string) (*Config, error)
	LoadFromBytes(data []byte, format string) (*Config, error)
}

// FileLoader 文件配置加载器
type FileLoader struct {
	searchPaths []string // 配置文件搜索路径
}

// NewFileLoader 创建文件配置加载器
func NewFileLoader(searchPaths ...string) *FileLoader {
	if len(searchPaths) == 0 {
		// 默认搜索路径
		searchPaths = []string{
			".",
			"./configs",
			"./config",
			"/etc/app",
			"/usr/local/etc/app",
		}
	}

	return &FileLoader{
		searchPaths: searchPaths,
	}
}

// Load 从文件加载配置
func (l *FileLoader) Load(paths ...string) (*Config, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no configuration paths provided")
	}

	// 只加载第一个文件
	filename := paths[0]

	// 如果是绝对路径，直接加载
	if filepath.IsAbs(filename) {
		return l.loadFromFile(filename)
	}

	// 在搜索路径中查找文件
	for _, searchPath := range l.searchPaths {
		fullPath := filepath.Join(searchPath, filename)
		if _, err := os.Stat(fullPath); err == nil {
			return l.loadFromFile(fullPath)
		}
	}

	return nil, fmt.Errorf("configuration file not found: %s", filename)
}

// LoadFromReader 从Reader加载配置
func (l *FileLoader) LoadFromReader(reader io.Reader, format string) (*Config, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read configuration data: %w", err)
	}

	return l.LoadFromBytes(data, format)
}

// LoadFromBytes 从字节数组加载配置
func (l *FileLoader) LoadFromBytes(data []byte, format string) (*Config, error) {
	config := &Config{}

	// 应用默认值
	config.ApplyDefaults()

	// 根据格式解析配置
	switch strings.ToLower(format) {
	case "yaml", "yml":
		if err := yaml.Unmarshal(data, config); err != nil {
			return nil, fmt.Errorf("failed to parse YAML configuration: %w", err)
		}
	case "json":
		if err := json.Unmarshal(data, config); err != nil {
			return nil, fmt.Errorf("failed to parse JSON configuration: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported configuration format: %s", format)
	}

	// 应用环境变量覆盖
	config.ApplyEnvironmentVariables()

	// 验证配置
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return config, nil
}

// loadFromFile 从文件加载配置
func (l *FileLoader) loadFromFile(path string) (*Config, error) {
	// 检查文件是否存在
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("configuration file does not exist: %s", path)
	}

	// 读取文件内容
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read configuration file %s: %w", path, err)
	}

	// 根据文件扩展名确定格式
	format := l.getFormatFromPath(path)
	if format == "" {
		return nil, fmt.Errorf("unsupported configuration file format: %s", path)
	}

	return l.LoadFromBytes(data, format)
}

// getFormatFromPath 从文件路径获取格式
func (l *FileLoader) getFormatFromPath(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	default:
		return ""
	}
}

// MultiSourceLoader 多源配置加载器
type MultiSourceLoader struct {
	loaders []Loader
}

// NewMultiSourceLoader 创建多源配置加载器
func NewMultiSourceLoader(loaders ...Loader) *MultiSourceLoader {
	return &MultiSourceLoader{
		loaders: loaders,
	}
}

// Load 从多个源加载配置（后加载的会覆盖先加载的）
func (l *MultiSourceLoader) Load(paths ...string) (*Config, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no configuration paths provided")
	}

	var finalConfig *Config

	for i, path := range paths {
		for _, loader := range l.loaders {
			config, err := loader.Load(path)
			if err != nil {
				// 如果是第一个配置文件，错误是致命的
				if i == 0 {
					return nil, fmt.Errorf("failed to load primary configuration %s: %w", path, err)
				}
				// 其他配置文件加载失败只记录警告，继续处理
				continue
			}

			if finalConfig == nil {
				finalConfig = config
			} else {
				// 合并配置
				if err := l.mergeConfigs(finalConfig, config); err != nil {
					return nil, fmt.Errorf("failed to merge configuration from %s: %w", path, err)
				}
			}
			break
		}
	}

	if finalConfig == nil {
		return nil, fmt.Errorf("no configuration could be loaded from provided paths")
	}

	return finalConfig, nil
}

// LoadFromReader 从Reader加载配置
func (l *MultiSourceLoader) LoadFromReader(reader io.Reader, format string) (*Config, error) {
	if len(l.loaders) == 0 {
		return nil, fmt.Errorf("no loaders configured")
	}

	return l.loaders[0].LoadFromReader(reader, format)
}

// LoadFromBytes 从字节数组加载配置
func (l *MultiSourceLoader) LoadFromBytes(data []byte, format string) (*Config, error) {
	if len(l.loaders) == 0 {
		return nil, fmt.Errorf("no loaders configured")
	}

	return l.loaders[0].LoadFromBytes(data, format)
}

// mergeConfigs 合并配置（简单的字段覆盖）
func (l *MultiSourceLoader) mergeConfigs(base, override *Config) error {
	// 这里实现简单的字段覆盖逻辑
	// 在实际应用中，可能需要更复杂的合并策略

	// 应用配置
	if override.App.Name != "" {
		base.App.Name = override.App.Name
	}
	if override.App.Version != "" {
		base.App.Version = override.App.Version
	}
	if override.App.Environment != "" {
		base.App.Environment = override.App.Environment
	}
	if override.App.Timezone != "" {
		base.App.Timezone = override.App.Timezone
	}

	// 服务器配置
	if override.Server.Host != "" {
		base.Server.Host = override.Server.Host
	}
	if override.Server.Port != 0 {
		base.Server.Port = override.Server.Port
	}
	if override.Server.Mode != "" {
		base.Server.Mode = override.Server.Mode
	}

	// 数据库配置
	if override.Database.Driver != "" {
		base.Database.Driver = override.Database.Driver
	}
	if override.Database.Host != "" {
		base.Database.Host = override.Database.Host
	}
	if override.Database.Port != 0 {
		base.Database.Port = override.Database.Port
	}
	if override.Database.Database != "" {
		base.Database.Database = override.Database.Database
	}
	if override.Database.Username != "" {
		base.Database.Username = override.Database.Username
	}
	if override.Database.Password != "" {
		base.Database.Password = override.Database.Password
	}

	// DragonflyDB配置
	if override.DragonflyDB.Host != "" {
		base.DragonflyDB.Host = override.DragonflyDB.Host
	}
	if override.DragonflyDB.Port != 0 {
		base.DragonflyDB.Port = override.DragonflyDB.Port
	}
	if override.DragonflyDB.Password != "" {
		base.DragonflyDB.Password = override.DragonflyDB.Password
	}
	if override.DragonflyDB.Database != 0 {
		base.DragonflyDB.Database = override.DragonflyDB.Database
	}
	if override.DragonflyDB.PoolSize != 0 {
		base.DragonflyDB.PoolSize = override.DragonflyDB.PoolSize
	}

	// 日志配置
	if override.Logger.Level != "" {
		base.Logger.Level = override.Logger.Level
	}
	if override.Logger.Format != "" {
		base.Logger.Format = override.Logger.Format
	}
	if override.Logger.Output != "" {
		base.Logger.Output = override.Logger.Output
	}

	// 认证配置
	if override.Auth.CookieName != "" {
		base.Auth.CookieName = override.Auth.CookieName
	}
	if override.Auth.CookieDomain != "" {
		base.Auth.CookieDomain = override.Auth.CookieDomain
	}

	return nil
}
