package events

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// EventBus 事件总线接口
type EventBus interface {
	// 发布事件
	Publish(ctx context.Context, event domain.DomainEvent) error
	PublishBatch(ctx context.Context, events []domain.DomainEvent) error

	// 订阅事件
	Subscribe(eventType reflect.Type, handler EventHandler) error
	SubscribeAsync(eventType reflect.Type, handler EventHandler) error
	Unsubscribe(eventType reflect.Type, handler EventHandler) error

	// 管理方法
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	GetStats() EventBusStats
}

// EventHandler 事件处理器接口
type EventHandler interface {
	Handle(ctx context.Context, event domain.DomainEvent) error
	Name() string
}

// EventBusStats 事件总线统计信息
type EventBusStats struct {
	PublishedEvents    int64          `json:"published_events"`
	ProcessedEvents    int64          `json:"processed_events"`
	FailedEvents       int64          `json:"failed_events"`
	ActiveHandlers     int            `json:"active_handlers"`
	HandlersByType     map[string]int `json:"handlers_by_type"`
	LastEventTime      time.Time      `json:"last_event_time"`
	AverageProcessTime time.Duration  `json:"average_process_time"`
}

// InMemoryEventBus 内存事件总线实现
type InMemoryEventBus struct {
	// 同步处理器
	syncHandlers map[reflect.Type][]EventHandler
	// 异步处理器
	asyncHandlers map[reflect.Type][]EventHandler

	// 异步处理队列
	eventQueue  chan eventWrapper
	workerPool  []worker
	workerCount int

	// 统计信息
	stats      EventBusStats
	statsMutex sync.RWMutex

	// 控制
	mutex   sync.RWMutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// 配置
	config EventBusConfig
	logger logging.Logger
}

// EventBusConfig 事件总线配置
type EventBusConfig struct {
	WorkerCount      int           `yaml:"worker_count" json:"worker_count" default:"10"`
	QueueSize        int           `yaml:"queue_size" json:"queue_size" default:"1000"`
	ProcessTimeout   time.Duration `yaml:"process_timeout" json:"process_timeout" default:"30s"`
	RetryAttempts    int           `yaml:"retry_attempts" json:"retry_attempts" default:"3"`
	RetryDelay       time.Duration `yaml:"retry_delay" json:"retry_delay" default:"1s"`
	EnableMetrics    bool          `yaml:"enable_metrics" json:"enable_metrics" default:"true"`
	EnableDeadLetter bool          `yaml:"enable_dead_letter" json:"enable_dead_letter" default:"true"`
}

// eventWrapper 事件包装器
type eventWrapper struct {
	event     domain.DomainEvent
	handler   EventHandler
	ctx       context.Context
	attempts  int
	timestamp time.Time
}

// worker 工作协程
type worker struct {
	id       int
	eventBus *InMemoryEventBus
	stopCh   chan struct{}
}

// NewInMemoryEventBus 创建内存事件总线
func NewInMemoryEventBus(config EventBusConfig, logger logging.Logger) *InMemoryEventBus {
	// 设置默认值
	if config.WorkerCount <= 0 {
		config.WorkerCount = 10
	}
	if config.QueueSize <= 0 {
		config.QueueSize = 1000
	}
	if config.ProcessTimeout <= 0 {
		config.ProcessTimeout = 30 * time.Second
	}
	if config.RetryAttempts <= 0 {
		config.RetryAttempts = 3
	}
	if config.RetryDelay <= 0 {
		config.RetryDelay = 1 * time.Second
	}

	bus := &InMemoryEventBus{
		syncHandlers:  make(map[reflect.Type][]EventHandler),
		asyncHandlers: make(map[reflect.Type][]EventHandler),
		eventQueue:    make(chan eventWrapper, config.QueueSize),
		workerCount:   config.WorkerCount,
		stopCh:        make(chan struct{}),
		config:        config,
		logger:        logger,
		stats: EventBusStats{
			HandlersByType: make(map[string]int),
		},
	}

	return bus
}

// Start 启动事件总线
func (bus *InMemoryEventBus) Start(ctx context.Context) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if bus.running {
		return fmt.Errorf("event bus is already running")
	}

	// 启动工作协程
	bus.workerPool = make([]worker, bus.workerCount)
	for i := 0; i < bus.workerCount; i++ {
		worker := worker{
			id:       i,
			eventBus: bus,
			stopCh:   make(chan struct{}),
		}
		bus.workerPool[i] = worker

		bus.wg.Add(1)
		go worker.run()
	}

	bus.running = true
	bus.logger.Info("Event bus started",
		logging.NewField("worker_count", bus.workerCount),
		logging.NewField("queue_size", bus.config.QueueSize))

	return nil
}

// Stop 停止事件总线
func (bus *InMemoryEventBus) Stop(ctx context.Context) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if !bus.running {
		return nil
	}

	// 停止所有工作协程
	close(bus.stopCh)
	for _, worker := range bus.workerPool {
		close(worker.stopCh)
	}

	// 等待所有协程结束
	bus.wg.Wait()

	// 关闭事件队列
	close(bus.eventQueue)

	bus.running = false
	bus.logger.Info("Event bus stopped")

	return nil
}

// Publish 发布事件（同步处理）
func (bus *InMemoryEventBus) Publish(ctx context.Context, event domain.DomainEvent) error {
	if event == nil {
		return fmt.Errorf("event cannot be nil")
	}

	eventType := reflect.TypeOf(event)
	bus.logger.Debug("Publishing event",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("event_id", event.EventID()))

	// 更新统计信息
	bus.updateStats(func(stats *EventBusStats) {
		stats.PublishedEvents++
		stats.LastEventTime = time.Now()
	})

	// 处理同步处理器
	if err := bus.processSyncHandlers(ctx, event, eventType); err != nil {
		return fmt.Errorf("failed to process sync handlers: %w", err)
	}

	// 处理异步处理器
	if err := bus.processAsyncHandlers(ctx, event, eventType); err != nil {
		return fmt.Errorf("failed to process async handlers: %w", err)
	}

	return nil
}

// PublishBatch 批量发布事件
func (bus *InMemoryEventBus) PublishBatch(ctx context.Context, events []domain.DomainEvent) error {
	if len(events) == 0 {
		return nil
	}

	bus.logger.Debug("Publishing batch events",
		logging.NewField("event_count", len(events)))

	for _, event := range events {
		if err := bus.Publish(ctx, event); err != nil {
			return fmt.Errorf("failed to publish event in batch: %w", err)
		}
	}

	return nil
}

// Subscribe 订阅事件（同步处理）
func (bus *InMemoryEventBus) Subscribe(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	bus.syncHandlers[eventType] = append(bus.syncHandlers[eventType], handler)

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Subscribed to event",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("sync", true))

	return nil
}

// SubscribeAsync 订阅事件（异步处理）
func (bus *InMemoryEventBus) SubscribeAsync(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	bus.asyncHandlers[eventType] = append(bus.asyncHandlers[eventType], handler)

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Subscribed to event",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("sync", false))

	return nil
}

// Unsubscribe 取消订阅事件
func (bus *InMemoryEventBus) Unsubscribe(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	// 从同步处理器中移除
	if handlers, exists := bus.syncHandlers[eventType]; exists {
		bus.syncHandlers[eventType] = bus.removeHandler(handlers, handler)
		if len(bus.syncHandlers[eventType]) == 0 {
			delete(bus.syncHandlers, eventType)
		}
	}

	// 从异步处理器中移除
	if handlers, exists := bus.asyncHandlers[eventType]; exists {
		bus.asyncHandlers[eventType] = bus.removeHandler(handlers, handler)
		if len(bus.asyncHandlers[eventType]) == 0 {
			delete(bus.asyncHandlers, eventType)
		}
	}

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Unsubscribed from event",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()))

	return nil
}

// processSyncHandlers 处理同步处理器
func (bus *InMemoryEventBus) processSyncHandlers(ctx context.Context, event domain.DomainEvent, eventType reflect.Type) error {
	bus.mutex.RLock()
	handlers := bus.syncHandlers[eventType]
	bus.mutex.RUnlock()

	if len(handlers) == 0 {
		return nil
	}

	for _, handler := range handlers {
		start := time.Now()

		// 设置处理超时
		timeoutCtx, cancel := context.WithTimeout(ctx, bus.config.ProcessTimeout)

		err := handler.Handle(timeoutCtx, event)
		cancel()

		duration := time.Since(start)

		if err != nil {
			bus.updateStats(func(stats *EventBusStats) {
				stats.FailedEvents++
			})

			bus.logger.Error("Sync handler failed",
				logging.NewField("event_type", eventType.String()),
				logging.NewField("handler_name", handler.Name()),
				logging.NewField("error", err.Error()),
				logging.NewField("duration", duration))

			return fmt.Errorf("sync handler %s failed: %w", handler.Name(), err)
		}

		bus.updateStats(func(stats *EventBusStats) {
			stats.ProcessedEvents++
			// 更新平均处理时间
			if stats.AverageProcessTime == 0 {
				stats.AverageProcessTime = duration
			} else {
				stats.AverageProcessTime = (stats.AverageProcessTime + duration) / 2
			}
		})

		bus.logger.Debug("Sync handler completed",
			logging.NewField("event_type", eventType.String()),
			logging.NewField("handler_name", handler.Name()),
			logging.NewField("duration", duration))
	}

	return nil
}

// processAsyncHandlers 处理异步处理器
func (bus *InMemoryEventBus) processAsyncHandlers(ctx context.Context, event domain.DomainEvent, eventType reflect.Type) error {
	bus.mutex.RLock()
	handlers := bus.asyncHandlers[eventType]
	bus.mutex.RUnlock()

	if len(handlers) == 0 {
		return nil
	}

	for _, handler := range handlers {
		wrapper := eventWrapper{
			event:     event,
			handler:   handler,
			ctx:       ctx,
			attempts:  0,
			timestamp: time.Now(),
		}

		select {
		case bus.eventQueue <- wrapper:
			// 成功加入队列
		default:
			// 队列满了
			bus.updateStats(func(stats *EventBusStats) {
				stats.FailedEvents++
			})

			bus.logger.Warn("Event queue is full, dropping event",
				logging.NewField("event_type", eventType.String()),
				logging.NewField("handler_name", handler.Name()))

			return fmt.Errorf("event queue is full")
		}
	}

	return nil
}

// removeHandler 从处理器列表中移除指定处理器
func (bus *InMemoryEventBus) removeHandler(handlers []EventHandler, target EventHandler) []EventHandler {
	for i, handler := range handlers {
		if handler == target {
			return append(handlers[:i], handlers[i+1:]...)
		}
	}
	return handlers
}

// updateStats 更新统计信息
func (bus *InMemoryEventBus) updateStats(updater func(*EventBusStats)) {
	bus.statsMutex.Lock()
	defer bus.statsMutex.Unlock()
	updater(&bus.stats)
}

// updateHandlerStats 更新处理器统计信息
func (bus *InMemoryEventBus) updateHandlerStats() {
	bus.statsMutex.Lock()
	defer bus.statsMutex.Unlock()

	bus.stats.ActiveHandlers = 0
	bus.stats.HandlersByType = make(map[string]int)

	for eventType, handlers := range bus.syncHandlers {
		count := len(handlers)
		bus.stats.ActiveHandlers += count
		bus.stats.HandlersByType[eventType.String()] += count
	}

	for eventType, handlers := range bus.asyncHandlers {
		count := len(handlers)
		bus.stats.ActiveHandlers += count
		bus.stats.HandlersByType[eventType.String()] += count
	}
}

// GetStats 获取统计信息
func (bus *InMemoryEventBus) GetStats() EventBusStats {
	bus.statsMutex.RLock()
	defer bus.statsMutex.RUnlock()

	// 复制统计信息
	stats := bus.stats
	stats.HandlersByType = make(map[string]int)
	for k, v := range bus.stats.HandlersByType {
		stats.HandlersByType[k] = v
	}

	return stats
}

// worker.run 工作协程运行方法
func (w *worker) run() {
	defer w.eventBus.wg.Done()

	w.eventBus.logger.Debug("Event worker started",
		logging.NewField("worker_id", w.id))

	for {
		select {
		case wrapper, ok := <-w.eventBus.eventQueue:
			if !ok {
				// 队列已关闭
				return
			}
			w.processEvent(wrapper)

		case <-w.stopCh:
			return

		case <-w.eventBus.stopCh:
			return
		}
	}
}

// processEvent 处理事件
func (w *worker) processEvent(wrapper eventWrapper) {
	start := time.Now()
	eventType := reflect.TypeOf(wrapper.event)

	// 设置处理超时
	timeoutCtx, cancel := context.WithTimeout(wrapper.ctx, w.eventBus.config.ProcessTimeout)
	defer cancel()

	err := wrapper.handler.Handle(timeoutCtx, wrapper.event)
	duration := time.Since(start)

	if err != nil {
		wrapper.attempts++

		w.eventBus.logger.Error("Async handler failed",
			logging.NewField("worker_id", w.id),
			logging.NewField("event_type", eventType.String()),
			logging.NewField("handler_name", wrapper.handler.Name()),
			logging.NewField("attempts", wrapper.attempts),
			logging.NewField("error", err.Error()),
			logging.NewField("duration", duration))

		// 重试逻辑
		if wrapper.attempts < w.eventBus.config.RetryAttempts {
			// 延迟后重试
			time.Sleep(w.eventBus.config.RetryDelay * time.Duration(wrapper.attempts))

			select {
			case w.eventBus.eventQueue <- wrapper:
				// 重新加入队列
			default:
				// 队列满了，放弃重试
				w.eventBus.updateStats(func(stats *EventBusStats) {
					stats.FailedEvents++
				})
			}
		} else {
			// 达到最大重试次数，记录失败
			w.eventBus.updateStats(func(stats *EventBusStats) {
				stats.FailedEvents++
			})

			w.eventBus.logger.Error("Event processing failed after max retries",
				logging.NewField("worker_id", w.id),
				logging.NewField("event_type", eventType.String()),
				logging.NewField("handler_name", wrapper.handler.Name()),
				logging.NewField("max_attempts", wrapper.attempts))
		}
	} else {
		// 处理成功
		w.eventBus.updateStats(func(stats *EventBusStats) {
			stats.ProcessedEvents++
			// 更新平均处理时间
			if stats.AverageProcessTime == 0 {
				stats.AverageProcessTime = duration
			} else {
				stats.AverageProcessTime = (stats.AverageProcessTime + duration) / 2
			}
		})

		w.eventBus.logger.Debug("Async handler completed",
			logging.NewField("worker_id", w.id),
			logging.NewField("event_type", eventType.String()),
			logging.NewField("handler_name", wrapper.handler.Name()),
			logging.NewField("duration", duration))
	}
}
