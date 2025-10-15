package events

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	"moeserver/shared/domain"
)

// EventHandler 事件处理器接口
type EventHandler interface {
	Handle(ctx context.Context, event domain.Event) error
	CanHandle(event domain.Event) bool
}

// EventBus 事件总线接口
type EventBus interface {
	Publish(ctx context.Context, events ...domain.Event) error
	Subscribe(eventType string, handler EventHandler) error
	Unsubscribe(eventType string, handler EventHandler) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Logger 日志接口
type Logger interface {
	Debug(msg string, fields ...Field)
	Info(msg string, fields ...Field)
	Warn(msg string, fields ...Field)
	Error(msg string, fields ...Field)
}

// Field 日志字段
type Field struct {
	Key   string
	Value interface{}
}

// NewField 创建日志字段
func NewField(key string, value interface{}) Field {
	return Field{Key: key, Value: value}
}

// AsyncEventBus 异步事件总线实现
type AsyncEventBus struct {
	handlers    map[string][]EventHandler
	eventQueue  chan eventMessage
	workerCount int
	workers     []worker
	mutex       sync.RWMutex
	logger      Logger
	running     bool
	stopCh      chan struct{}
	wg          sync.WaitGroup
}

type eventMessage struct {
	ctx   context.Context
	event domain.Event
}

type worker struct {
	id       int
	eventBus *AsyncEventBus
	stopCh   chan struct{}
}

// NewAsyncEventBus 创建异步事件总线
func NewAsyncEventBus(workerCount int, queueSize int, logger Logger) *AsyncEventBus {
	return &AsyncEventBus{
		handlers:    make(map[string][]EventHandler),
		eventQueue:  make(chan eventMessage, queueSize),
		workerCount: workerCount,
		workers:     make([]worker, workerCount),
		logger:      logger,
		running:     false,
		stopCh:      make(chan struct{}),
	}
}

// Publish 发布事件
func (bus *AsyncEventBus) Publish(ctx context.Context, events ...domain.Event) error {
	if !bus.running {
		return fmt.Errorf("event bus is not running")
	}

	for _, event := range events {
		select {
		case bus.eventQueue <- eventMessage{ctx: ctx, event: event}:
			if bus.logger != nil {
				bus.logger.Debug("Event published", 
					NewField("event_type", event.EventType()),
					NewField("event_id", event.EventID()),
				)
			}
		case <-ctx.Done():
			return ctx.Err()
		default:
			if bus.logger != nil {
				bus.logger.Warn("Event queue is full, dropping event",
					NewField("event_type", event.EventType()),
					NewField("event_id", event.EventID()),
				)
			}
		}
	}

	return nil
}

// Subscribe 订阅事件
func (bus *AsyncEventBus) Subscribe(eventType string, handler EventHandler) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if bus.handlers[eventType] == nil {
		bus.handlers[eventType] = make([]EventHandler, 0)
	}

	bus.handlers[eventType] = append(bus.handlers[eventType], handler)
	if bus.logger != nil {
		bus.logger.Info("Event handler subscribed",
			NewField("event_type", eventType),
			NewField("handler_type", reflect.TypeOf(handler).String()),
		)
	}

	return nil
}

// Unsubscribe 取消订阅事件
func (bus *AsyncEventBus) Unsubscribe(eventType string, handler EventHandler) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	handlers := bus.handlers[eventType]
	if handlers == nil {
		return nil
	}

	for i, h := range handlers {
		if h == handler {
			bus.handlers[eventType] = append(handlers[:i], handlers[i+1:]...)
			if bus.logger != nil {
				bus.logger.Info("Event handler unsubscribed",
					NewField("event_type", eventType),
					NewField("handler_type", reflect.TypeOf(handler).String()),
				)
			}
			break
		}
	}

	return nil
}

// Start 启动事件总线
func (bus *AsyncEventBus) Start(ctx context.Context) error {
	if bus.running {
		return fmt.Errorf("event bus is already running")
	}

	bus.running = true
	if bus.logger != nil {
		bus.logger.Info("Starting event bus", NewField("worker_count", bus.workerCount))
	}

	// 启动工作协程
	for i := 0; i < bus.workerCount; i++ {
		worker := worker{
			id:       i,
			eventBus: bus,
			stopCh:   make(chan struct{}),
		}
		bus.workers[i] = worker

		bus.wg.Add(1)
		go worker.run()
	}

	if bus.logger != nil {
		bus.logger.Info("Event bus started successfully")
	}
	return nil
}

// Stop 停止事件总线
func (bus *AsyncEventBus) Stop(ctx context.Context) error {
	if !bus.running {
		return nil
	}

	if bus.logger != nil {
		bus.logger.Info("Stopping event bus...")
	}
	bus.running = false

	// 停止所有工作协程
	for i := range bus.workers {
		close(bus.workers[i].stopCh)
	}

	// 等待所有工作协程结束
	done := make(chan struct{})
	go func() {
		bus.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if bus.logger != nil {
			bus.logger.Info("Event bus stopped successfully")
		}
	case <-ctx.Done():
		if bus.logger != nil {
			bus.logger.Warn("Event bus stop timeout")
		}
		return ctx.Err()
	}

	close(bus.eventQueue)
	return nil
}

// run 工作协程运行逻辑
func (w *worker) run() {
	defer w.eventBus.wg.Done()

	if w.eventBus.logger != nil {
		w.eventBus.logger.Debug("Event bus worker started", NewField("worker_id", w.id))
	}

	for {
		select {
		case msg, ok := <-w.eventBus.eventQueue:
			if !ok {
				if w.eventBus.logger != nil {
					w.eventBus.logger.Debug("Event queue closed, worker stopping", NewField("worker_id", w.id))
				}
				return
			}
			w.handleEvent(msg)

		case <-w.stopCh:
			if w.eventBus.logger != nil {
				w.eventBus.logger.Debug("Worker stop signal received", NewField("worker_id", w.id))
			}
			return
		}
	}
}

// handleEvent 处理事件
func (w *worker) handleEvent(msg eventMessage) {
	eventType := msg.event.EventType()
	
	w.eventBus.mutex.RLock()
	handlers := w.eventBus.handlers[eventType]
	w.eventBus.mutex.RUnlock()

	if len(handlers) == 0 {
		if w.eventBus.logger != nil {
			w.eventBus.logger.Debug("No handlers found for event",
				NewField("event_type", eventType),
				NewField("worker_id", w.id),
			)
		}
		return
	}

	for _, handler := range handlers {
		if handler.CanHandle(msg.event) {
			if err := handler.Handle(msg.ctx, msg.event); err != nil {
				if w.eventBus.logger != nil {
					w.eventBus.logger.Error("Event handler failed",
						NewField("event_type", eventType),
						NewField("event_id", msg.event.EventID()),
						NewField("handler_type", reflect.TypeOf(handler).String()),
						NewField("error", err.Error()),
						NewField("worker_id", w.id),
					)
				}
			} else {
				if w.eventBus.logger != nil {
					w.eventBus.logger.Debug("Event handled successfully",
						NewField("event_type", eventType),
						NewField("event_id", msg.event.EventID()),
						NewField("handler_type", reflect.TypeOf(handler).String()),
						NewField("worker_id", w.id),
					)
				}
			}
		}
	}
}

// SyncEventBus 同步事件总线实现
type SyncEventBus struct {
	handlers map[string][]EventHandler
	mutex    sync.RWMutex
	logger   Logger
}

// NewSyncEventBus 创建同步事件总线
func NewSyncEventBus(logger Logger) *SyncEventBus {
	return &SyncEventBus{
		handlers: make(map[string][]EventHandler),
		logger:   logger,
	}
}

// Publish 发布事件（同步处理）
func (bus *SyncEventBus) Publish(ctx context.Context, events ...domain.Event) error {
	for _, event := range events {
		eventType := event.EventType()
		
		bus.mutex.RLock()
		handlers := bus.handlers[eventType]
		bus.mutex.RUnlock()

		for _, handler := range handlers {
			if handler.CanHandle(event) {
				if err := handler.Handle(ctx, event); err != nil {
					if bus.logger != nil {
						bus.logger.Error("Event handler failed",
							NewField("event_type", eventType),
							NewField("event_id", event.EventID()),
							NewField("handler_type", reflect.TypeOf(handler).String()),
							NewField("error", err.Error()),
						)
					}
					return err
				}
			}
		}
	}

	return nil
}

// Subscribe 订阅事件
func (bus *SyncEventBus) Subscribe(eventType string, handler EventHandler) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if bus.handlers[eventType] == nil {
		bus.handlers[eventType] = make([]EventHandler, 0)
	}

	bus.handlers[eventType] = append(bus.handlers[eventType], handler)
	return nil
}

// Unsubscribe 取消订阅事件
func (bus *SyncEventBus) Unsubscribe(eventType string, handler EventHandler) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	handlers := bus.handlers[eventType]
	if handlers == nil {
		return nil
	}

	for i, h := range handlers {
		if h == handler {
			bus.handlers[eventType] = append(handlers[:i], handlers[i+1:]...)
			break
		}
	}

	return nil
}

// Start 启动事件总线（同步版本无需启动）
func (bus *SyncEventBus) Start(ctx context.Context) error {
	return nil
}

// Stop 停止事件总线（同步版本无需停止）
func (bus *SyncEventBus) Stop(ctx context.Context) error {
	return nil
}