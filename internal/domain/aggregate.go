package domain

import "sync"

// AggregateRoot 聚合根接口
type AggregateRoot interface {
	Entity
	DomainEvents() []DomainEvent
	ClearDomainEvents()
	AddDomainEvent(event DomainEvent)
	HasDomainEvents() bool
	GetUncommittedEvents() []DomainEvent
	MarkEventsAsCommitted()
	ApplyEvent(event DomainEvent)
}

// BaseAggregateRoot 聚合根基类
type BaseAggregateRoot struct {
	*BaseEntity
	domainEvents      []DomainEvent
	uncommittedEvents []DomainEvent
	mutex             sync.RWMutex
}

// NewBaseAggregateRoot 创建新的基础聚合根
func NewBaseAggregateRoot() *BaseAggregateRoot {
	return &BaseAggregateRoot{
		BaseEntity:        NewBaseEntity(),
		domainEvents:      make([]DomainEvent, 0),
		uncommittedEvents: make([]DomainEvent, 0),
		mutex:             sync.RWMutex{},
	}
}

// NewBaseAggregateRootWithID 使用指定ID创建基础聚合根
func NewBaseAggregateRootWithID(id string) *BaseAggregateRoot {
	return &BaseAggregateRoot{
		BaseEntity:        NewBaseEntityWithID(id),
		domainEvents:      make([]DomainEvent, 0),
		uncommittedEvents: make([]DomainEvent, 0),
		mutex:             sync.RWMutex{},
	}
}

// DomainEvents 返回领域事件列表
func (a *BaseAggregateRoot) DomainEvents() []DomainEvent {
	a.mutex.RLock()
	defer a.mutex.RUnlock()

	// 返回副本以避免并发修改
	events := make([]DomainEvent, len(a.domainEvents))
	copy(events, a.domainEvents)
	return events
}

// ClearDomainEvents 清空领域事件
func (a *BaseAggregateRoot) ClearDomainEvents() {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.domainEvents = make([]DomainEvent, 0)
	a.uncommittedEvents = make([]DomainEvent, 0)
}

// AddDomainEvent 添加领域事件
func (a *BaseAggregateRoot) AddDomainEvent(event DomainEvent) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.domainEvents = append(a.domainEvents, event)
	a.uncommittedEvents = append(a.uncommittedEvents, event)
}

// HasDomainEvents 检查是否有领域事件
func (a *BaseAggregateRoot) HasDomainEvents() bool {
	a.mutex.RLock()
	defer a.mutex.RUnlock()

	return len(a.domainEvents) > 0
}

// GetUncommittedEvents 获取未提交的事件
func (a *BaseAggregateRoot) GetUncommittedEvents() []DomainEvent {
	a.mutex.RLock()
	defer a.mutex.RUnlock()

	// 返回副本以避免并发修改
	events := make([]DomainEvent, len(a.uncommittedEvents))
	copy(events, a.uncommittedEvents)
	return events
}

// MarkEventsAsCommitted 标记事件为已提交
func (a *BaseAggregateRoot) MarkEventsAsCommitted() {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.uncommittedEvents = make([]DomainEvent, 0)
}

// ApplyEvent 应用事件（用于事件溯源）
func (a *BaseAggregateRoot) ApplyEvent(event DomainEvent) {
	// 子类应该重写此方法来处理特定的事件类型
	// 这里只是将事件添加到历史记录中
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.domainEvents = append(a.domainEvents, event)
}

// LoadFromHistory 从事件历史加载聚合根状态
func (a *BaseAggregateRoot) LoadFromHistory(events []DomainEvent) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	for _, event := range events {
		a.ApplyEvent(event)
	}

	// 历史事件不算作未提交事件
	a.uncommittedEvents = make([]DomainEvent, 0)
}
