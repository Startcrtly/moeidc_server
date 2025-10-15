package events

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"

	"github.com/redis/go-redis/v9"
)

// DragonflyEventBus Dragonfly Streams事件总线
type DragonflyEventBus struct {
	client *redis.Client
	config *DragonflyEventBusConfig
	logger logging.Logger

	// 订阅管理
	subscriptions map[reflect.Type][]EventHandler
	consumers     map[string]*StreamConsumer
	mutex         sync.RWMutex

	// 状态管理
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// 统计信息
	stats      EventBusStats
	statsMutex sync.RWMutex
}

// DragonflyEventBusConfig Dragonfly事件总线配置
type DragonflyEventBusConfig struct {
	// Dragonfly连接配置
	Addr     string `yaml:"addr" json:"addr" default:"localhost:6379"`
	Password string `yaml:"password" json:"password" default:""`
	DB       int    `yaml:"db" json:"db" default:"0"`
	PoolSize int    `yaml:"pool_size" json:"pool_size" default:"10"`

	// Stream配置
	StreamPrefix  string        `yaml:"stream_prefix" json:"stream_prefix" default:"events"`
	ConsumerGroup string        `yaml:"consumer_group" json:"consumer_group" default:"default"`
	ConsumerName  string        `yaml:"consumer_name" json:"consumer_name" default:"consumer-1"`
	MaxLen        int64         `yaml:"max_len" json:"max_len" default:"10000"`
	BlockTime     time.Duration `yaml:"block_time" json:"block_time" default:"5s"`

	// 处理配置
	BatchSize      int           `yaml:"batch_size" json:"batch_size" default:"10"`
	ProcessTimeout time.Duration `yaml:"process_timeout" json:"process_timeout" default:"30s"`
	RetryAttempts  int           `yaml:"retry_attempts" json:"retry_attempts" default:"3"`
	RetryDelay     time.Duration `yaml:"retry_delay" json:"retry_delay" default:"1s"`

	// 序列化配置
	Serializer string `yaml:"serializer" json:"serializer" default:"json"`
}

// StreamConsumer Stream消费者
type StreamConsumer struct {
	streamName    string
	consumerGroup string
	consumerName  string
	handlers      []EventHandler
	eventBus      *DragonflyEventBus
	stopCh        chan struct{}
}

// SerializedEvent 序列化的事件
type SerializedEvent struct {
	EventID       string                 `json:"event_id"`
	EventType     string                 `json:"event_type"`
	AggregateID   string                 `json:"aggregate_id"`
	AggregateType string                 `json:"aggregate_type"`
	OccurredOn    time.Time              `json:"occurred_on"`
	Version       int                    `json:"version"`
	Data          map[string]interface{} `json:"data"`
	Metadata      map[string]string      `json:"metadata,omitempty"`
}

// NewDragonflyEventBus 创建Dragonfly事件总线
func NewDragonflyEventBus(config *DragonflyEventBusConfig, logger logging.Logger) (*DragonflyEventBus, error) {
	if config == nil {
		config = &DragonflyEventBusConfig{
			Addr:           "localhost:6379",
			StreamPrefix:   "events",
			ConsumerGroup:  "default",
			ConsumerName:   "consumer-1",
			MaxLen:         10000,
			BlockTime:      5 * time.Second,
			BatchSize:      10,
			ProcessTimeout: 30 * time.Second,
			RetryAttempts:  3,
			RetryDelay:     1 * time.Second,
			Serializer:     "json",
		}
	}

	// 创建Redis客户端
	rdb := redis.NewClient(&redis.Options{
		Addr:     config.Addr,
		Password: config.Password,
		DB:       config.DB,
		PoolSize: config.PoolSize,
	})

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Dragonfly: %w", err)
	}

	bus := &DragonflyEventBus{
		client:        rdb,
		config:        config,
		logger:        logger,
		subscriptions: make(map[reflect.Type][]EventHandler),
		consumers:     make(map[string]*StreamConsumer),
		stopCh:        make(chan struct{}),
		stats: EventBusStats{
			HandlersByType: make(map[string]int),
		},
	}

	return bus, nil
}

// Start 启动事件总线
func (bus *DragonflyEventBus) Start(ctx context.Context) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if bus.running {
		return fmt.Errorf("Dragonfly event bus is already running")
	}

	bus.running = true

	// 启动消费者
	for _, consumer := range bus.consumers {
		bus.wg.Add(1)
		go consumer.run()
	}

	bus.logger.Info("Dragonfly event bus started",
		logging.NewField("consumers", fmt.Sprintf("%d", len(bus.consumers))))

	return nil
}

// Stop 停止事件总线
func (bus *DragonflyEventBus) Stop(ctx context.Context) error {
	bus.mutex.Lock()
	if !bus.running {
		bus.mutex.Unlock()
		return nil
	}

	bus.running = false
	close(bus.stopCh)
	bus.mutex.Unlock()

	// 等待所有消费者停止
	done := make(chan struct{})
	go func() {
		bus.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		bus.logger.Warn("Context cancelled while stopping event bus")
	}

	// 关闭Redis连接
	if err := bus.client.Close(); err != nil {
		bus.logger.Warn("Failed to close Dragonfly connection",
			logging.NewField("error", err))
	}

	bus.logger.Info("Dragonfly event bus stopped")

	return nil
}

// Publish 发布单个事件
func (bus *DragonflyEventBus) Publish(ctx context.Context, event domain.DomainEvent) error {
	if event == nil {
		return fmt.Errorf("event cannot be nil")
	}

	eventType := reflect.TypeOf(event)
	streamName := bus.getStreamName(eventType)

	// 序列化事件
	serializedEvent, err := bus.serializeEvent(event)
	if err != nil {
		return fmt.Errorf("failed to serialize event: %w", err)
	}

	// 发布到Stream
	args := &redis.XAddArgs{
		Stream: streamName,
		MaxLen: bus.config.MaxLen,
		Approx: true,
		Values: map[string]interface{}{
			"event_data": serializedEvent,
			"event_type": eventType.String(),
			"timestamp":  time.Now().Unix(),
		},
	}

	messageID, err := bus.client.XAdd(ctx, args).Result()
	if err != nil {
		bus.updateStats(func(stats *EventBusStats) {
			stats.FailedEvents++
		})
		return fmt.Errorf("failed to publish event to stream: %w", err)
	}

	bus.updateStats(func(stats *EventBusStats) {
		stats.PublishedEvents++
		stats.LastEventTime = time.Now()
	})

	bus.logger.Debug("Event published to Dragonfly stream",
		logging.NewField("stream", streamName),
		logging.NewField("message_id", messageID),
		logging.NewField("event_type", eventType.String()),
		logging.NewField("event_id", event.EventID()))

	return nil
}

// PublishBatch 批量发布事件
func (bus *DragonflyEventBus) PublishBatch(ctx context.Context, events []domain.DomainEvent) error {
	if len(events) == 0 {
		return nil
	}

	bus.logger.Debug("Publishing batch events to Dragonfly",
		logging.NewField("event_count", len(events)))

	// 使用Pipeline批量发布
	pipe := bus.client.Pipeline()

	for _, event := range events {
		eventType := reflect.TypeOf(event)
		streamName := bus.getStreamName(eventType)

		serializedEvent, err := bus.serializeEvent(event)
		if err != nil {
			return fmt.Errorf("failed to serialize event in batch: %w", err)
		}

		args := &redis.XAddArgs{
			Stream: streamName,
			MaxLen: bus.config.MaxLen,
			Approx: true,
			Values: map[string]interface{}{
				"event_data": serializedEvent,
				"event_type": eventType.String(),
				"timestamp":  time.Now().Unix(),
			},
		}

		pipe.XAdd(ctx, args)
	}

	// 执行Pipeline
	_, err := pipe.Exec(ctx)
	if err != nil {
		bus.updateStats(func(stats *EventBusStats) {
			stats.FailedEvents += int64(len(events))
		})
		return fmt.Errorf("failed to publish batch events: %w", err)
	}

	bus.updateStats(func(stats *EventBusStats) {
		stats.PublishedEvents += int64(len(events))
		stats.LastEventTime = time.Now()
	})

	return nil
}

// Subscribe 订阅事件（同步处理）
func (bus *DragonflyEventBus) Subscribe(eventType reflect.Type, handler EventHandler) error {
	return bus.subscribe(eventType, handler, false)
}

// SubscribeAsync 订阅事件（异步处理）
func (bus *DragonflyEventBus) SubscribeAsync(eventType reflect.Type, handler EventHandler) error {
	return bus.subscribe(eventType, handler, true)
}

// subscribe 内部订阅方法
func (bus *DragonflyEventBus) subscribe(eventType reflect.Type, handler EventHandler, async bool) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	streamName := bus.getStreamName(eventType)

	// 添加处理器到订阅列表
	bus.subscriptions[eventType] = append(bus.subscriptions[eventType], handler)

	// 创建或获取消费者
	consumer, exists := bus.consumers[streamName]
	if !exists {
		consumer = &StreamConsumer{
			streamName:    streamName,
			consumerGroup: bus.config.ConsumerGroup,
			consumerName:  bus.config.ConsumerName,
			handlers:      make([]EventHandler, 0),
			eventBus:      bus,
			stopCh:        make(chan struct{}),
		}
		bus.consumers[streamName] = consumer

		// 创建消费者组
		err := bus.createConsumerGroup(streamName)
		if err != nil {
			bus.logger.Warn("Failed to create consumer group",
				logging.NewField("stream", streamName),
				logging.NewField("error", err.Error()))
		}
	}

	consumer.handlers = append(consumer.handlers, handler)

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Subscribed to Dragonfly stream",
		logging.NewField("stream", streamName),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("async", async))

	return nil
}

// Unsubscribe 取消订阅事件
func (bus *DragonflyEventBus) Unsubscribe(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	streamName := bus.getStreamName(eventType)

	// 从订阅列表移除
	if handlers, exists := bus.subscriptions[eventType]; exists {
		bus.subscriptions[eventType] = bus.removeHandler(handlers, handler)
		if len(bus.subscriptions[eventType]) == 0 {
			delete(bus.subscriptions, eventType)
		}
	}

	// 从消费者移除
	if consumer, exists := bus.consumers[streamName]; exists {
		consumer.handlers = bus.removeHandler(consumer.handlers, handler)
		if len(consumer.handlers) == 0 {
			delete(bus.consumers, streamName)
			close(consumer.stopCh)
		}
	}

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Unsubscribed from Dragonfly stream",
		logging.NewField("stream", streamName),
		logging.NewField("handler_name", handler.Name()))

	return nil
}

// GetStats 获取统计信息
func (bus *DragonflyEventBus) GetStats() EventBusStats {
	bus.statsMutex.RLock()
	defer bus.statsMutex.RUnlock()

	stats := bus.stats
	stats.HandlersByType = make(map[string]int)
	for k, v := range bus.stats.HandlersByType {
		stats.HandlersByType[k] = v
	}

	return stats
}

// 内部辅助方法

// getStreamName 获取Stream名称
func (bus *DragonflyEventBus) getStreamName(eventType reflect.Type) string {
	typeName := eventType.Elem().Name()
	return fmt.Sprintf("%s:%s", bus.config.StreamPrefix, typeName)
}

// serializeEvent 序列化事件
func (bus *DragonflyEventBus) serializeEvent(event domain.DomainEvent) (string, error) {
	serializedEvent := SerializedEvent{
		EventID:       event.EventID(),
		EventType:     event.EventType(),
		AggregateID:   event.AggregateID(),
		AggregateType: event.AggregateType(),
		OccurredOn:    event.OccurredOn(),
		Version:       event.EventVersion(),
		Data:          event.EventData(),
	}

	data, err := json.Marshal(serializedEvent)
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// deserializeEvent 反序列化事件
func (bus *DragonflyEventBus) deserializeEvent(data string, eventType reflect.Type) (domain.DomainEvent, error) {
	var serializedEvent SerializedEvent
	if err := json.Unmarshal([]byte(data), &serializedEvent); err != nil {
		return nil, fmt.Errorf("failed to unmarshal event data: %w", err)
	}

	// 创建事件实例
	event := reflect.New(eventType.Elem()).Interface().(domain.DomainEvent)

	// 这里需要根据具体的事件类型进行反序列化
	// 简化实现，实际应用中可能需要更复杂的反序列化逻辑

	return event, nil
}

// createConsumerGroup 创建消费者组
func (bus *DragonflyEventBus) createConsumerGroup(streamName string) error {
	ctx := context.Background()
	err := bus.client.XGroupCreateMkStream(ctx, streamName, bus.config.ConsumerGroup, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return fmt.Errorf("failed to create consumer group: %w", err)
	}
	return nil
}

// removeHandler 从处理器列表中移除指定处理器
func (bus *DragonflyEventBus) removeHandler(handlers []EventHandler, target EventHandler) []EventHandler {
	for i, handler := range handlers {
		if handler == target {
			return append(handlers[:i], handlers[i+1:]...)
		}
	}
	return handlers
}

// updateStats 更新统计信息
func (bus *DragonflyEventBus) updateStats(updater func(*EventBusStats)) {
	bus.statsMutex.Lock()
	defer bus.statsMutex.Unlock()
	updater(&bus.stats)
}

// updateHandlerStats 更新处理器统计信息
func (bus *DragonflyEventBus) updateHandlerStats() {
	bus.statsMutex.Lock()
	defer bus.statsMutex.Unlock()

	bus.stats.ActiveHandlers = 0
	bus.stats.HandlersByType = make(map[string]int)

	for eventType, handlers := range bus.subscriptions {
		count := len(handlers)
		bus.stats.ActiveHandlers += count
		bus.stats.HandlersByType[eventType.String()] += count
	}
}

// StreamConsumer.run 消费者运行方法
func (c *StreamConsumer) run() {
	defer c.eventBus.wg.Done()

	c.eventBus.logger.Debug("Dragonfly stream consumer started",
		logging.NewField("stream", c.streamName),
		logging.NewField("consumer_group", c.consumerGroup),
		logging.NewField("consumer_name", c.consumerName))

	for {
		select {
		case <-c.stopCh:
			return
		case <-c.eventBus.stopCh:
			return
		default:
			c.consumeMessages()
		}
	}
}

// consumeMessages 消费消息
func (c *StreamConsumer) consumeMessages() {
	ctx, cancel := context.WithTimeout(context.Background(), c.eventBus.config.BlockTime)
	defer cancel()

	// 读取消息
	streams, err := c.eventBus.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    c.consumerGroup,
		Consumer: c.consumerName,
		Streams:  []string{c.streamName, ">"},
		Count:    int64(c.eventBus.config.BatchSize),
		Block:    c.eventBus.config.BlockTime,
	}).Result()

	if err != nil {
		if err != redis.Nil && err != context.DeadlineExceeded {
			c.eventBus.logger.Error("Failed to read from Dragonfly stream",
				logging.NewField("stream", c.streamName),
				logging.NewField("error", err.Error()))
		}
		return
	}

	// 处理消息
	for _, stream := range streams {
		for _, message := range stream.Messages {
			c.processMessage(message)
		}
	}
}

// processMessage 处理单个消息
func (c *StreamConsumer) processMessage(message redis.XMessage) {
	start := time.Now()

	// 提取事件数据
	eventData, ok := message.Values["event_data"].(string)
	if !ok {
		c.eventBus.logger.Error("Invalid event data format",
			logging.NewField("message_id", message.ID),
			logging.NewField("stream", c.streamName))
		return
	}

	eventTypeStr, ok := message.Values["event_type"].(string)
	if !ok {
		c.eventBus.logger.Error("Missing event type",
			logging.NewField("message_id", message.ID),
			logging.NewField("stream", c.streamName))
		return
	}

	// 处理事件
	for _, handler := range c.handlers {
		err := c.processEventWithHandler(eventData, eventTypeStr, handler, message.ID)
		if err != nil {
			c.eventBus.logger.Error("Handler failed to process event",
				logging.NewField("handler_name", handler.Name()),
				logging.NewField("message_id", message.ID),
				logging.NewField("error", err.Error()))

			c.eventBus.updateStats(func(stats *EventBusStats) {
				stats.FailedEvents++
			})
			continue
		}

		c.eventBus.updateStats(func(stats *EventBusStats) {
			stats.ProcessedEvents++
			duration := time.Since(start)
			if stats.AverageProcessTime == 0 {
				stats.AverageProcessTime = duration
			} else {
				stats.AverageProcessTime = (stats.AverageProcessTime + duration) / 2
			}
		})
	}

	// 确认消息处理完成
	ctx := context.Background()
	err := c.eventBus.client.XAck(ctx, c.streamName, c.consumerGroup, message.ID).Err()
	if err != nil {
		c.eventBus.logger.Warn("Failed to acknowledge message",
			logging.NewField("message_id", message.ID),
			logging.NewField("error", err.Error()))
	}
}

// processEventWithHandler 使用处理器处理事件
func (c *StreamConsumer) processEventWithHandler(eventData, eventTypeStr string, handler EventHandler, messageID string) error {
	// 简化实现：直接创建一个基础事件
	// 实际应用中需要根据eventTypeStr反序列化为具体的事件类型

	var serializedEvent SerializedEvent
	if err := json.Unmarshal([]byte(eventData), &serializedEvent); err != nil {
		return fmt.Errorf("failed to unmarshal event: %w", err)
	}

	// 创建基础领域事件
	baseEvent := domain.NewBaseDomainEvent(
		serializedEvent.EventType,
		serializedEvent.AggregateID,
		serializedEvent.AggregateType,
		serializedEvent.Version,
	)

	// 设置事件数据
	for key, value := range serializedEvent.Data {
		baseEvent.SetEventData(key, value)
	}

	// 设置处理超时
	ctx, cancel := context.WithTimeout(context.Background(), c.eventBus.config.ProcessTimeout)
	defer cancel()

	// 调用处理器
	return handler.Handle(ctx, baseEvent)
}
