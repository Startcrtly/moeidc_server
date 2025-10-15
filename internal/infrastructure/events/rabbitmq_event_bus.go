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

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQEventBus RabbitMQ事件总线
type RabbitMQEventBus struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	config  *RabbitMQEventBusConfig
	logger  logging.Logger

	// 订阅管理
	subscriptions map[reflect.Type][]EventHandler
	consumers     map[string]*QueueConsumer
	mutex         sync.RWMutex

	// 状态管理
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// 统计信息
	stats      EventBusStats
	statsMutex sync.RWMutex

	// 连接管理
	connMutex   sync.Mutex
	reconnectCh chan bool
}

// RabbitMQEventBusConfig RabbitMQ事件总线配置
type RabbitMQEventBusConfig struct {
	// 连接配置
	URL              string `yaml:"url" json:"url" default:"amqp://guest:guest@localhost:5672/"`
	Exchange         string `yaml:"exchange" json:"exchange" default:"events"`
	ExchangeType     string `yaml:"exchange_type" json:"exchange_type" default:"topic"`
	QueuePrefix      string `yaml:"queue_prefix" json:"queue_prefix" default:"event_queue"`
	RoutingKeyPrefix string `yaml:"routing_key_prefix" json:"routing_key_prefix" default:"event"`

	// 队列配置
	Durable    bool `yaml:"durable" json:"durable" default:"true"`
	AutoDelete bool `yaml:"auto_delete" json:"auto_delete" default:"false"`
	Exclusive  bool `yaml:"exclusive" json:"exclusive" default:"false"`
	NoWait     bool `yaml:"no_wait" json:"no_wait" default:"false"`

	// 消费者配置
	AutoAck        bool          `yaml:"auto_ack" json:"auto_ack" default:"false"`
	PrefetchCount  int           `yaml:"prefetch_count" json:"prefetch_count" default:"10"`
	ProcessTimeout time.Duration `yaml:"process_timeout" json:"process_timeout" default:"30s"`

	// 重试配置
	RetryAttempts int           `yaml:"retry_attempts" json:"retry_attempts" default:"3"`
	RetryDelay    time.Duration `yaml:"retry_delay" json:"retry_delay" default:"1s"`

	// 连接管理
	ReconnectDelay    time.Duration `yaml:"reconnect_delay" json:"reconnect_delay" default:"5s"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval" json:"heartbeat_interval" default:"10s"`
}

// QueueConsumer 队列消费者
type QueueConsumer struct {
	queueName  string
	routingKey string
	handlers   []EventHandler
	eventBus   *RabbitMQEventBus
	stopCh     chan struct{}
}

// RabbitMQMessage RabbitMQ消息
type RabbitMQMessage struct {
	EventData SerializedEvent   `json:"event_data"`
	MessageID string            `json:"message_id"`
	Timestamp time.Time         `json:"timestamp"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// NewRabbitMQEventBus 创建RabbitMQ事件总线
func NewRabbitMQEventBus(config *RabbitMQEventBusConfig, logger logging.Logger) (*RabbitMQEventBus, error) {
	if config == nil {
		config = &RabbitMQEventBusConfig{
			URL:               "amqp://guest:guest@localhost:5672/",
			Exchange:          "events",
			ExchangeType:      "topic",
			QueuePrefix:       "event_queue",
			RoutingKeyPrefix:  "event",
			Durable:           true,
			AutoDelete:        false,
			Exclusive:         false,
			NoWait:            false,
			AutoAck:           false,
			PrefetchCount:     10,
			ProcessTimeout:    30 * time.Second,
			RetryAttempts:     3,
			RetryDelay:        1 * time.Second,
			ReconnectDelay:    5 * time.Second,
			HeartbeatInterval: 10 * time.Second,
		}
	}

	bus := &RabbitMQEventBus{
		config:        config,
		logger:        logger,
		subscriptions: make(map[reflect.Type][]EventHandler),
		consumers:     make(map[string]*QueueConsumer),
		stopCh:        make(chan struct{}),
		reconnectCh:   make(chan bool, 1),
		stats: EventBusStats{
			HandlersByType: make(map[string]int),
		},
	}

	// 建立连接
	if err := bus.connect(); err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	// 启动连接监控
	go bus.connectionMonitor()

	return bus, nil
}

// connect 建立RabbitMQ连接
func (bus *RabbitMQEventBus) connect() error {
	bus.connMutex.Lock()
	defer bus.connMutex.Unlock()

	// 关闭现有连接
	if bus.conn != nil && !bus.conn.IsClosed() {
		bus.conn.Close()
	}

	// 建立新连接
	conn, err := amqp.Dial(bus.config.URL)
	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	// 创建通道
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to open channel: %w", err)
	}

	// 设置QoS
	if err := ch.Qos(bus.config.PrefetchCount, 0, false); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	// 声明交换机
	if err := ch.ExchangeDeclare(
		bus.config.Exchange,
		bus.config.ExchangeType,
		bus.config.Durable,
		bus.config.AutoDelete,
		bus.config.Exclusive,
		bus.config.NoWait,
		nil,
	); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("failed to declare exchange: %w", err)
	}

	bus.conn = conn
	bus.channel = ch

	bus.logger.Info("Connected to RabbitMQ",
		logging.NewField("url", bus.config.URL),
		logging.NewField("exchange", bus.config.Exchange))

	return nil
}

// connectionMonitor 连接监控
func (bus *RabbitMQEventBus) connectionMonitor() {
	for {
		select {
		case <-bus.stopCh:
			return
		case <-bus.reconnectCh:
			bus.logger.Warn("RabbitMQ connection lost, attempting to reconnect...")

			for {
				if err := bus.connect(); err != nil {
					bus.logger.Error("Failed to reconnect to RabbitMQ",
						logging.NewField("error", err.Error()))
					time.Sleep(bus.config.ReconnectDelay)
					continue
				}

				bus.logger.Info("Successfully reconnected to RabbitMQ")
				break
			}
		}
	}
}

// Start 启动事件总线
func (bus *RabbitMQEventBus) Start(ctx context.Context) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if bus.running {
		return fmt.Errorf("RabbitMQ event bus is already running")
	}

	// 启动所有消费者
	for _, consumer := range bus.consumers {
		bus.wg.Add(1)
		go consumer.run()
	}

	bus.running = true
	bus.logger.Info("RabbitMQ event bus started",
		logging.NewField("exchange", bus.config.Exchange),
		logging.NewField("consumers", len(bus.consumers)))

	return nil
}

// Stop 停止事件总线
func (bus *RabbitMQEventBus) Stop(ctx context.Context) error {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	if !bus.running {
		return nil
	}

	// 停止所有消费者
	close(bus.stopCh)
	for _, consumer := range bus.consumers {
		close(consumer.stopCh)
	}

	// 等待所有协程结束
	bus.wg.Wait()

	// 关闭连接
	bus.connMutex.Lock()
	if bus.channel != nil {
		bus.channel.Close()
	}
	if bus.conn != nil && !bus.conn.IsClosed() {
		bus.conn.Close()
	}
	bus.connMutex.Unlock()

	bus.running = false
	bus.logger.Info("RabbitMQ event bus stopped")

	return nil
}

// Publish 发布事件
func (bus *RabbitMQEventBus) Publish(ctx context.Context, event domain.DomainEvent) error {
	if event == nil {
		return fmt.Errorf("event cannot be nil")
	}

	eventType := reflect.TypeOf(event)
	routingKey := bus.getRoutingKey(eventType)

	// 序列化事件
	serializedEvent, err := bus.serializeEvent(event)
	if err != nil {
		return fmt.Errorf("failed to serialize event: %w", err)
	}

	message := RabbitMQMessage{
		EventData: serializedEvent,
		MessageID: event.EventID(),
		Timestamp: time.Now(),
		Metadata: map[string]string{
			"event_type": eventType.String(),
			"source":     "go-ddd-clean-architecture",
		},
	}

	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	// 发布消息
	bus.connMutex.Lock()
	err = bus.channel.PublishWithContext(
		ctx,
		bus.config.Exchange,
		routingKey,
		false, // mandatory
		false, // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    event.EventID(),
			Timestamp:    time.Now(),
			Body:         body,
		},
	)
	bus.connMutex.Unlock()

	if err != nil {
		bus.updateStats(func(stats *EventBusStats) {
			stats.FailedEvents++
		})

		// 检查连接是否断开
		if bus.conn.IsClosed() {
			select {
			case bus.reconnectCh <- true:
			default:
			}
		}

		return fmt.Errorf("failed to publish event: %w", err)
	}

	bus.updateStats(func(stats *EventBusStats) {
		stats.PublishedEvents++
		stats.LastEventTime = time.Now()
	})

	bus.logger.Debug("Event published to RabbitMQ",
		logging.NewField("routing_key", routingKey),
		logging.NewField("event_type", eventType.String()),
		logging.NewField("event_id", event.EventID()))

	return nil
}

// PublishBatch 批量发布事件
func (bus *RabbitMQEventBus) PublishBatch(ctx context.Context, events []domain.DomainEvent) error {
	if len(events) == 0 {
		return nil
	}

	bus.logger.Debug("Publishing batch events to RabbitMQ",
		logging.NewField("event_count", len(events)))

	for _, event := range events {
		if err := bus.Publish(ctx, event); err != nil {
			return fmt.Errorf("failed to publish event in batch: %w", err)
		}
	}

	return nil
}

// Subscribe 订阅事件（同步处理）
func (bus *RabbitMQEventBus) Subscribe(eventType reflect.Type, handler EventHandler) error {
	return bus.subscribe(eventType, handler, false)
}

// SubscribeAsync 订阅事件（异步处理）
func (bus *RabbitMQEventBus) SubscribeAsync(eventType reflect.Type, handler EventHandler) error {
	return bus.subscribe(eventType, handler, true)
}

// subscribe 内部订阅方法
func (bus *RabbitMQEventBus) subscribe(eventType reflect.Type, handler EventHandler, async bool) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	queueName := bus.getQueueName(eventType)
	routingKey := bus.getRoutingKey(eventType)

	// 添加处理器到订阅列表
	bus.subscriptions[eventType] = append(bus.subscriptions[eventType], handler)

	// 创建或获取消费者
	consumer, exists := bus.consumers[queueName]
	if !exists {
		// 声明队列
		if err := bus.declareQueue(queueName, routingKey); err != nil {
			return fmt.Errorf("failed to declare queue: %w", err)
		}

		consumer = &QueueConsumer{
			queueName:  queueName,
			routingKey: routingKey,
			handlers:   make([]EventHandler, 0),
			eventBus:   bus,
			stopCh:     make(chan struct{}),
		}
		bus.consumers[queueName] = consumer
	}

	consumer.handlers = append(consumer.handlers, handler)

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Subscribed to RabbitMQ queue",
		logging.NewField("queue", queueName),
		logging.NewField("routing_key", routingKey),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("async", async))

	return nil
}

// Unsubscribe 取消订阅事件
func (bus *RabbitMQEventBus) Unsubscribe(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	bus.mutex.Lock()
	defer bus.mutex.Unlock()

	queueName := bus.getQueueName(eventType)

	// 从订阅列表移除
	if handlers, exists := bus.subscriptions[eventType]; exists {
		bus.subscriptions[eventType] = bus.removeHandler(handlers, handler)
		if len(bus.subscriptions[eventType]) == 0 {
			delete(bus.subscriptions, eventType)
		}
	}

	// 从消费者移除
	if consumer, exists := bus.consumers[queueName]; exists {
		consumer.handlers = bus.removeHandler(consumer.handlers, handler)
		if len(consumer.handlers) == 0 {
			delete(bus.consumers, queueName)
			close(consumer.stopCh)
		}
	}

	// 更新统计信息
	bus.updateHandlerStats()

	bus.logger.Info("Unsubscribed from RabbitMQ queue",
		logging.NewField("queue", queueName),
		logging.NewField("handler_name", handler.Name()))

	return nil
}

// GetStats 获取统计信息
func (bus *RabbitMQEventBus) GetStats() EventBusStats {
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

// getQueueName 获取队列名称
func (bus *RabbitMQEventBus) getQueueName(eventType reflect.Type) string {
	typeName := eventType.Elem().Name()
	return fmt.Sprintf("%s.%s", bus.config.QueuePrefix, typeName)
}

// getRoutingKey 获取路由键
func (bus *RabbitMQEventBus) getRoutingKey(eventType reflect.Type) string {
	typeName := eventType.Elem().Name()
	return fmt.Sprintf("%s.%s", bus.config.RoutingKeyPrefix, typeName)
}

// serializeEvent 序列化事件
func (bus *RabbitMQEventBus) serializeEvent(event domain.DomainEvent) (SerializedEvent, error) {
	return SerializedEvent{
		EventID:       event.EventID(),
		EventType:     event.EventType(),
		AggregateID:   event.AggregateID(),
		AggregateType: event.AggregateType(),
		OccurredOn:    event.OccurredOn(),
		Version:       event.EventVersion(),
		Data:          event.EventData(),
	}, nil
}

// declareQueue 声明队列
func (bus *RabbitMQEventBus) declareQueue(queueName, routingKey string) error {
	bus.connMutex.Lock()
	defer bus.connMutex.Unlock()

	// 声明队列
	_, err := bus.channel.QueueDeclare(
		queueName,
		bus.config.Durable,
		bus.config.AutoDelete,
		bus.config.Exclusive,
		bus.config.NoWait,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// 绑定队列到交换机
	err = bus.channel.QueueBind(
		queueName,
		routingKey,
		bus.config.Exchange,
		bus.config.NoWait,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	return nil
}

// removeHandler 从处理器列表中移除指定处理器
func (bus *RabbitMQEventBus) removeHandler(handlers []EventHandler, target EventHandler) []EventHandler {
	for i, handler := range handlers {
		if handler == target {
			return append(handlers[:i], handlers[i+1:]...)
		}
	}
	return handlers
}

// updateStats 更新统计信息
func (bus *RabbitMQEventBus) updateStats(updater func(*EventBusStats)) {
	bus.statsMutex.Lock()
	defer bus.statsMutex.Unlock()
	updater(&bus.stats)
}

// updateHandlerStats 更新处理器统计信息
func (bus *RabbitMQEventBus) updateHandlerStats() {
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

// QueueConsumer.run 消费者运行方法
func (c *QueueConsumer) run() {
	defer c.eventBus.wg.Done()

	c.eventBus.logger.Debug("RabbitMQ queue consumer started",
		logging.NewField("queue", c.queueName),
		logging.NewField("routing_key", c.routingKey))

	// 开始消费
	c.eventBus.connMutex.Lock()
	msgs, err := c.eventBus.channel.Consume(
		c.queueName,
		"", // consumer
		c.eventBus.config.AutoAck,
		c.eventBus.config.Exclusive,
		false, // no-local
		c.eventBus.config.NoWait,
		nil, // args
	)
	c.eventBus.connMutex.Unlock()

	if err != nil {
		c.eventBus.logger.Error("Failed to register consumer",
			logging.NewField("queue", c.queueName),
			logging.NewField("error", err.Error()))
		return
	}

	for {
		select {
		case <-c.stopCh:
			return
		case <-c.eventBus.stopCh:
			return
		case msg, ok := <-msgs:
			if !ok {
				// 通道关闭，尝试重连
				select {
				case c.eventBus.reconnectCh <- true:
				default:
				}
				return
			}
			c.processMessage(msg)
		}
	}
}

// processMessage 处理消息
func (c *QueueConsumer) processMessage(delivery amqp.Delivery) {
	start := time.Now()

	// 解析消息
	var message RabbitMQMessage
	if err := json.Unmarshal(delivery.Body, &message); err != nil {
		c.eventBus.logger.Error("Failed to unmarshal message",
			logging.NewField("queue", c.queueName),
			logging.NewField("error", err.Error()))
		delivery.Nack(false, false) // 拒绝消息，不重新入队
		return
	}

	// 处理事件
	success := true
	for _, handler := range c.handlers {
		err := c.processEventWithHandler(message, handler)
		if err != nil {
			c.eventBus.logger.Error("Handler failed to process event",
				logging.NewField("handler_name", handler.Name()),
				logging.NewField("message_id", message.MessageID),
				logging.NewField("error", err.Error()))

			c.eventBus.updateStats(func(stats *EventBusStats) {
				stats.FailedEvents++
			})
			success = false
		}
	}

	if success {
		c.eventBus.updateStats(func(stats *EventBusStats) {
			stats.ProcessedEvents++
			duration := time.Since(start)
			if stats.AverageProcessTime == 0 {
				stats.AverageProcessTime = duration
			} else {
				stats.AverageProcessTime = (stats.AverageProcessTime + duration) / 2
			}
		})

		// 确认消息
		delivery.Ack(false)
	} else {
		// 拒绝消息，可以选择重新入队
		delivery.Nack(false, true)
	}
}

// processEventWithHandler 使用处理器处理事件
func (c *QueueConsumer) processEventWithHandler(message RabbitMQMessage, handler EventHandler) error {
	// 创建基础领域事件
	baseEvent := domain.NewBaseDomainEvent(
		message.EventData.EventType,
		message.EventData.AggregateID,
		message.EventData.AggregateType,
		message.EventData.Version,
	)

	// 设置事件数据
	for key, value := range message.EventData.Data {
		baseEvent.SetEventData(key, value)
	}

	// 设置处理超时
	ctx, cancel := context.WithTimeout(context.Background(), c.eventBus.config.ProcessTimeout)
	defer cancel()

	// 调用处理器
	return handler.Handle(ctx, baseEvent)
}
