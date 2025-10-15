package domain

import "time"

// AggregateRoot 基础聚合根接口
type AggregateRoot interface {
	ID() string
	Version() int
	DomainEvents() []DomainEvent
	ClearDomainEvents()
}

// Entity 基础实体接口
type Entity interface {
	ID() string
	CreatedAt() time.Time
	UpdatedAt() time.Time
}

// DomainEvent 领域事件接口
type DomainEvent interface {
	EventID() string
	EventType() string
	AggregateID() string
	OccurredAt() time.Time
	EventData() interface{}
}