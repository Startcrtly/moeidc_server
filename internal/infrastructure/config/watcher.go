package config

import (
	"fmt"
	"os"
	"sync"
	"time"

	"moeserver/internal/infrastructure/logging"
)

// FileWatcher 文件监听器接口
type FileWatcher interface {
	Watch(paths []string, callback func(path string)) error
	Stop() error
}

// PollingFileWatcher 基于轮询的文件监听器
type PollingFileWatcher struct {
	interval    time.Duration
	files       map[string]os.FileInfo
	mutex       sync.RWMutex
	stopChannel chan bool
	logger      logging.Logger
	isRunning   bool
}

// NewPollingFileWatcher 创建轮询文件监听器
func NewPollingFileWatcher(interval time.Duration, logger logging.Logger) *PollingFileWatcher {
	if interval <= 0 {
		interval = 5 * time.Second // 默认5秒轮询一次
	}

	return &PollingFileWatcher{
		interval:    interval,
		files:       make(map[string]os.FileInfo),
		stopChannel: make(chan bool),
		logger:      logger,
	}
}

// Watch 开始监听文件变化
func (w *PollingFileWatcher) Watch(paths []string, callback func(path string)) error {
	if w.isRunning {
		return fmt.Errorf("watcher is already running")
	}

	// 初始化文件信息
	w.mutex.Lock()
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			w.files[path] = info
		}
	}
	w.isRunning = true
	w.mutex.Unlock()

	// 启动监听协程
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				w.checkFiles(paths, callback)
			case <-w.stopChannel:
				w.logger.Info("File watcher stopped")
				return
			}
		}
	}()

	w.logger.Info("File watcher started",
		logging.NewField("interval", w.interval),
		logging.NewField("files", len(paths)))

	return nil
}

// Stop 停止监听
func (w *PollingFileWatcher) Stop() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	if !w.isRunning {
		return nil
	}

	select {
	case w.stopChannel <- true:
	default:
	}

	w.isRunning = false
	w.files = make(map[string]os.FileInfo)

	return nil
}

// checkFiles 检查文件变化
func (w *PollingFileWatcher) checkFiles(paths []string, callback func(path string)) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	for _, path := range paths {
		currentInfo, err := os.Stat(path)
		if err != nil {
			// 文件不存在或无法访问
			if _, exists := w.files[path]; exists {
				// 文件被删除
				delete(w.files, path)
				w.logger.Warn("Configuration file deleted",
					logging.NewField("path", path))
			}
			continue
		}

		oldInfo, exists := w.files[path]
		if !exists {
			// 新文件
			w.files[path] = currentInfo
			w.logger.Info("New configuration file detected",
				logging.NewField("path", path))
			callback(path)
			continue
		}

		// 检查文件是否被修改
		if currentInfo.ModTime().After(oldInfo.ModTime()) {
			w.files[path] = currentInfo
			w.logger.Info("Configuration file changed",
				logging.NewField("path", path),
				logging.NewField("old_mod_time", oldInfo.ModTime()),
				logging.NewField("new_mod_time", currentInfo.ModTime()))
			callback(path)
		}
	}
}

// HotReloadManager 热重载管理器
type HotReloadManager struct {
	manager     Manager
	watcher     FileWatcher
	logger      logging.Logger
	enabled     bool
	configPaths []string

	// 重载保护
	reloadMutex sync.Mutex
	lastReload  time.Time
	minInterval time.Duration
}

// NewHotReloadManager 创建热重载管理器
func NewHotReloadManager(manager Manager, watcher FileWatcher, logger logging.Logger) *HotReloadManager {
	return &HotReloadManager{
		manager:     manager,
		watcher:     watcher,
		logger:      logger,
		minInterval: 1 * time.Second, // 最小重载间隔，防止频繁重载
	}
}

// Enable 启用热重载
func (h *HotReloadManager) Enable(configPaths []string) error {
	if h.enabled {
		return fmt.Errorf("hot reload is already enabled")
	}

	h.configPaths = configPaths

	// 启动文件监听
	err := h.watcher.Watch(configPaths, h.onFileChanged)
	if err != nil {
		return fmt.Errorf("failed to start file watcher: %w", err)
	}

	h.enabled = true
	h.logger.Info("Hot reload enabled",
		logging.NewField("config_paths", configPaths))

	return nil
}

// Disable 禁用热重载
func (h *HotReloadManager) Disable() error {
	if !h.enabled {
		return nil
	}

	if err := h.watcher.Stop(); err != nil {
		h.logger.Warn("Failed to stop file watcher",
			logging.NewField("error", err.Error()))
	}

	h.enabled = false
	h.logger.Info("Hot reload disabled")

	return nil
}

// onFileChanged 文件变化回调
func (h *HotReloadManager) onFileChanged(path string) {
	h.reloadMutex.Lock()
	defer h.reloadMutex.Unlock()

	// 防止频繁重载
	if time.Since(h.lastReload) < h.minInterval {
		h.logger.Debug("Skipping reload due to minimum interval",
			logging.NewField("path", path),
			logging.NewField("last_reload", h.lastReload))
		return
	}

	h.logger.Info("Reloading configuration due to file change",
		logging.NewField("changed_file", path))

	// 重新加载配置
	if err := h.manager.Reload(); err != nil {
		h.logger.Error("Failed to reload configuration",
			logging.NewField("error", err.Error()),
			logging.NewField("changed_file", path))
		return
	}

	h.lastReload = time.Now()
	h.logger.Info("Configuration reloaded successfully",
		logging.NewField("changed_file", path))
}

// IsEnabled 检查热重载是否启用
func (h *HotReloadManager) IsEnabled() bool {
	return h.enabled
}

// GetWatchedPaths 获取监听的路径
func (h *HotReloadManager) GetWatchedPaths() []string {
	return h.configPaths
}

// ConfigChangeNotifier 配置变更通知器
type ConfigChangeNotifier struct {
	subscribers map[string]chan *Config
	mutex       sync.RWMutex
	counter     int
}

// NewConfigChangeNotifier 创建配置变更通知器
func NewConfigChangeNotifier() *ConfigChangeNotifier {
	return &ConfigChangeNotifier{
		subscribers: make(map[string]chan *Config),
	}
}

// Subscribe 订阅配置变更
func (n *ConfigChangeNotifier) Subscribe(bufferSize int) (string, <-chan *Config) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	n.counter++
	id := fmt.Sprintf("notifier_%d_%d", n.counter, time.Now().UnixNano())

	ch := make(chan *Config, bufferSize)
	n.subscribers[id] = ch

	return id, ch
}

// Unsubscribe 取消订阅
func (n *ConfigChangeNotifier) Unsubscribe(id string) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	if ch, exists := n.subscribers[id]; exists {
		close(ch)
		delete(n.subscribers, id)
	}
}

// Notify 通知所有订阅者
func (n *ConfigChangeNotifier) Notify(config *Config) {
	n.mutex.RLock()
	subscribers := make(map[string]chan *Config)
	for id, ch := range n.subscribers {
		subscribers[id] = ch
	}
	n.mutex.RUnlock()

	// 异步通知所有订阅者
	for id, ch := range subscribers {
		go func(subscriberID string, channel chan *Config) {
			select {
			case channel <- config:
				// 成功发送
			case <-time.After(1 * time.Second):
				// 发送超时，可能订阅者处理太慢
				// 这里可以添加日志记录
			}
		}(id, ch)
	}
}

// Close 关闭通知器
func (n *ConfigChangeNotifier) Close() {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	for id, ch := range n.subscribers {
		close(ch)
		delete(n.subscribers, id)
	}
}
