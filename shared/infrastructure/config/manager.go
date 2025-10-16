package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Manager 配置管理器
type Manager struct {
	config Config
	values map[string]interface{}
	mutex  sync.RWMutex
}

// NewManager 创建配置管理器
func NewManager() *Manager {
	return &Manager{
		config: DefaultConfig(),
		values: make(map[string]interface{}),
	}
}

// LoadFromFile 从文件加载配置
func (m *Manager) LoadFromFile(filename string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml":
		err = yaml.Unmarshal(data, &m.config)
	case ".json":
		err = json.Unmarshal(data, &m.config)
	default:
		return fmt.Errorf("unsupported config file format: %s", ext)
	}

	if err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	// 将配置转换为 map 以支持 Get 方法
	m.configToMap()

	// 从环境变量覆盖配置
	m.config.LoadFromEnv()
	m.configToMap()

	return m.config.Validate()
}

// LoadFromEnv 从环境变量加载配置
func (m *Manager) LoadFromEnv() error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.config.LoadFromEnv()
	m.configToMap()

	return m.config.Validate()
}

// GetString 获取字符串配置
func (m *Manager) GetString(key string) string {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		if str, ok := value.(string); ok {
			return str
		}
		return fmt.Sprintf("%v", value)
	}
	return ""
}

// GetInt 获取整数配置
func (m *Manager) GetInt(key string) int {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		switch v := value.(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		case string:
			if i, err := strconv.Atoi(v); err == nil {
				return i
			}
		}
	}
	return 0
}

// GetBool 获取布尔配置
func (m *Manager) GetBool(key string) bool {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		switch v := value.(type) {
		case bool:
			return v
		case string:
			return strings.ToLower(v) == "true"
		}
	}
	return false
}

// GetDuration 获取时间间隔配置
func (m *Manager) GetDuration(key string) time.Duration {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		switch v := value.(type) {
		case time.Duration:
			return v
		case string:
			if d, err := time.ParseDuration(v); err == nil {
				return d
			}
		case int64:
			return time.Duration(v)
		case float64:
			return time.Duration(v)
		}
	}
	return 0
}

// GetFloat64 获取浮点数配置
func (m *Manager) GetFloat64(key string) float64 {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		switch v := value.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
	}
	return 0
}

// GetStringSlice 获取字符串切片配置
func (m *Manager) GetStringSlice(key string) []string {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if value, exists := m.values[key]; exists {
		switch v := value.(type) {
		case []string:
			return v
		case []interface{}:
			result := make([]string, len(v))
			for i, item := range v {
				result[i] = fmt.Sprintf("%v", item)
			}
			return result
		case string:
			// 支持逗号分隔的字符串
			return strings.Split(v, ",")
		}
	}
	return nil
}

// Set 设置配置值
func (m *Manager) Set(key string, value interface{}) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.values[key] = value
}

// IsSet 检查配置是否设置
func (m *Manager) IsSet(key string) bool {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	_, exists := m.values[key]
	return exists
}

// GetConfig 获取完整配置
func (m *Manager) GetConfig() Config {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	return m.config
}

// configToMap 将配置结构体转换为 map
func (m *Manager) configToMap() {
	m.values = make(map[string]interface{})
	m.structToMap("", reflect.ValueOf(m.config))
}

// structToMap 递归将结构体转换为 map
func (m *Manager) structToMap(prefix string, v reflect.Value) {
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return
	}

	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)

		// 跳过未导出的字段
		if !field.CanInterface() {
			continue
		}

		// 构建键名
		key := fieldType.Name
		if prefix != "" {
			key = prefix + "." + strings.ToLower(fieldType.Name)
		} else {
			key = strings.ToLower(key)
		}

		// 处理不同类型的字段
		switch field.Kind() {
		case reflect.Struct:
			// 递归处理嵌套结构体
			m.structToMap(key, field)
		case reflect.Ptr:
			if !field.IsNil() {
				m.structToMap(key, field.Elem())
			}
		default:
			// 存储基本类型
			m.values[key] = field.Interface()
		}
	}
}

// Watch 监听配置文件变化（简单实现）
func (m *Manager) Watch(filename string, callback func()) error {
	// 这里可以实现文件监听逻辑
	// 为了简单起见，暂时不实现
	return nil
}

// SaveToFile 保存配置到文件
func (m *Manager) SaveToFile(filename string) error {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	var data []byte
	var err error

	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml":
		data, err = yaml.Marshal(m.config)
	case ".json":
		data, err = json.MarshalIndent(m.config, "", "  ")
	default:
		return fmt.Errorf("unsupported config file format: %s", ext)
	}

	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	return os.WriteFile(filename, data, 0644)
}

// Reload 重新加载配置
func (m *Manager) Reload(filename string) error {
	return m.LoadFromFile(filename)
}

// GetSection 获取配置段
func (m *Manager) GetSection(section string) map[string]interface{} {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	result := make(map[string]interface{})
	prefix := strings.ToLower(section) + "."

	for key, value := range m.values {
		if strings.HasPrefix(key, prefix) {
			newKey := strings.TrimPrefix(key, prefix)
			result[newKey] = value
		}
	}

	return result
}
