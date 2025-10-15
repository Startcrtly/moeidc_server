package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// DomainEvent 领域事件接口
type DomainEvent interface {
	EventID() string
	EventType() string
	AggregateID() string
	AggregateType() string
	OccurredOn() time.Time
	EventVersion() int
	EventData() map[string]any
	Serialize() ([]byte, error)
}

// BaseDomainEvent 领域事件基类
type BaseDomainEvent struct {
	eventID       string
	eventType     string
	aggregateID   string
	aggregateType string
	occurredOn    time.Time
	version       int
	data          map[string]any
}

// NewBaseDomainEvent 创建新的基础领域事件
func NewBaseDomainEvent(eventType, aggregateID, aggregateType string, version int) *BaseDomainEvent {
	return &BaseDomainEvent{
		eventID:       uuid.New().String(),
		eventType:     eventType,
		aggregateID:   aggregateID,
		aggregateType: aggregateType,
		occurredOn:    time.Now(),
		version:       version,
		data:          make(map[string]any),
	}
}

// NewBaseDomainEventWithData 创建带数据的基础领域事件
func NewBaseDomainEventWithData(eventType, aggregateID, aggregateType string, version int, data map[string]any) *BaseDomainEvent {
	return &BaseDomainEvent{
		eventID:       uuid.New().String(),
		eventType:     eventType,
		aggregateID:   aggregateID,
		aggregateType: aggregateType,
		occurredOn:    time.Now(),
		version:       version,
		data:          data,
	}
}

// EventID 返回事件ID
func (e *BaseDomainEvent) EventID() string {
	return e.eventID
}

// EventType 返回事件类型
func (e *BaseDomainEvent) EventType() string {
	return e.eventType
}

// AggregateID 返回聚合根ID
func (e *BaseDomainEvent) AggregateID() string {
	return e.aggregateID
}

// AggregateType 返回聚合根类型
func (e *BaseDomainEvent) AggregateType() string {
	return e.aggregateType
}

// OccurredOn 返回事件发生时间
func (e *BaseDomainEvent) OccurredOn() time.Time {
	return e.occurredOn
}

// EventVersion 返回事件版本
func (e *BaseDomainEvent) EventVersion() int {
	return e.version
}

// EventData 返回事件数据
func (e *BaseDomainEvent) EventData() map[string]any {
	return e.data
}

// SetEventData 设置事件数据
func (e *BaseDomainEvent) SetEventData(key string, value any) {
	if e.data == nil {
		e.data = make(map[string]any)
	}
	e.data[key] = value
}

// Serialize 序列化事件
func (e *BaseDomainEvent) Serialize() ([]byte, error) {
	eventData := map[string]any{
		"event_id":       e.eventID,
		"event_type":     e.eventType,
		"aggregate_id":   e.aggregateID,
		"aggregate_type": e.aggregateType,
		"occurred_on":    e.occurredOn,
		"version":        e.version,
		"data":           e.data,
	}
	return json.Marshal(eventData)
}

// EventMetadata 事件元数据
type EventMetadata struct {
	CorrelationID string            `json:"correlation_id,omitempty"`
	CausationID   string            `json:"causation_id,omitempty"`
	UserID        string            `json:"user_id,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
}

// EnrichedDomainEvent 增强的领域事件（包含元数据）
type EnrichedDomainEvent struct {
	DomainEvent
	Metadata *EventMetadata `json:"metadata,omitempty"`
}

// NewEnrichedDomainEvent 创建增强的领域事件
func NewEnrichedDomainEvent(event DomainEvent, metadata *EventMetadata) *EnrichedDomainEvent {
	return &EnrichedDomainEvent{
		DomainEvent: event,
		Metadata:    metadata,
	}
}

// EventStore 事件存储接口
type EventStore interface {
	SaveEvents(aggregateID string, events []DomainEvent, expectedVersion int) error
	GetEvents(aggregateID string) ([]DomainEvent, error)
	GetEventsFromVersion(aggregateID string, version int) ([]DomainEvent, error)
}

// EventPublisher 事件发布器接口
type EventPublisher interface {
	Publish(events ...DomainEvent) error
	PublishAsync(events ...DomainEvent) error
}

// EventHandler 事件处理器接口
type EventHandler interface {
	Handle(event DomainEvent) error
	CanHandle(eventType string) bool
}
