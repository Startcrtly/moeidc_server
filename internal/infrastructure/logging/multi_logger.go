package logging

import (
	"context"
	"sync"
)

// MultiLogger 多输出日志器
type MultiLogger struct {
	loggers []Logger
	mutex   sync.RWMutex
}

// NewMultiLogger 创建多输出日志器
func NewMultiLogger(loggers ...Logger) *MultiLogger {
	return &MultiLogger{
		loggers: loggers,
	}
}

// AddLogger 添加日志器
func (m *MultiLogger) AddLogger(logger Logger) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.loggers = append(m.loggers, logger)
}

// RemoveLogger 移除日志器
func (m *MultiLogger) RemoveLogger(index int) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if index >= 0 && index < len(m.loggers) {
		m.loggers = append(m.loggers[:index], m.loggers[index+1:]...)
	}
}

// Debug 记录调试日志
func (m *MultiLogger) Debug(msg string, fields ...Field) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	for _, logger := range m.loggers {
		logger.Debug(msg, fields...)
	}
}

// Info 记录信息日志
func (m *MultiLogger) Info(msg string, fields ...Field) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	for _, logger := range m.loggers {
		logger.Info(msg, fields...)
	}
}

// Warn 记录警告日志
func (m *MultiLogger) Warn(msg string, fields ...Field) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	for _, logger := range m.loggers {
		logger.Warn(msg, fields...)
	}
}

// Error 记录错误日志
func (m *MultiLogger) Error(msg string, fields ...Field) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	for _, logger := range m.loggers {
		logger.Error(msg, fields...)
	}
}

// With 添加字段
func (m *MultiLogger) With(fields ...Field) Logger {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	wrappedLoggers := make([]Logger, len(m.loggers))
	for i, logger := range m.loggers {
		wrappedLoggers[i] = logger.With(fields...)
	}

	return &MultiLogger{loggers: wrappedLoggers}
}

// WithContext 添加上下文
func (m *MultiLogger) WithContext(ctx context.Context) Logger {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	wrappedLoggers := make([]Logger, len(m.loggers))
	for i, logger := range m.loggers {
		wrappedLoggers[i] = logger.WithContext(ctx)
	}

	return &MultiLogger{loggers: wrappedLoggers}
}

// Close 关闭所有日志器
func (m *MultiLogger) Close() error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	var lastErr error
	for _, logger := range m.loggers {
		if closer, ok := logger.(interface{ Close() error }); ok {
			if err := closer.Close(); err != nil {
				lastErr = err
			}
		}
	}

	return lastErr
}

// Flush 刷新所有日志器
func (m *MultiLogger) Flush() error {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	var lastErr error
	for _, logger := range m.loggers {
		if flusher, ok := logger.(interface{ Flush() error }); ok {
			if err := flusher.Flush(); err != nil {
				lastErr = err
			}
		}
	}

	return lastErr
}

// GetLoggers 获取所有日志器
func (m *MultiLogger) GetLoggers() []Logger {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	loggers := make([]Logger, len(m.loggers))
	copy(loggers, m.loggers)
	return loggers
}

// Count 获取日志器数量
func (m *MultiLogger) Count() int {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	return len(m.loggers)
}
