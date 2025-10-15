package domain

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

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

// Entity 基础实体接口
type Entity interface {
	ID() string
	CreatedAt() time.Time
	UpdatedAt() time.Time
	Version() int
	Equals(other Entity) bool
	IsTransient() bool
	MarkAsDeleted()
	IsDeleted() bool
}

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

// BaseEntity 实体基类
type BaseEntity struct {
	id        string
	createdAt time.Time
	updatedAt time.Time
	version   int
	deleted   bool
}

// NewBaseEntity 创建新的基础实体
func NewBaseEntity() *BaseEntity {
	return &BaseEntity{
		id:        uuid.New().String(),
		createdAt: time.Now(),
		updatedAt: time.Now(),
		version:   1,
		deleted:   false,
	}
}

// NewBaseEntityWithID 使用指定ID创建基础实体
func NewBaseEntityWithID(id string) *BaseEntity {
	return &BaseEntity{
		id:        id,
		createdAt: time.Now(),
		updatedAt: time.Now(),
		version:   1,
		deleted:   false,
	}
}

// ID 返回实体ID
func (e *BaseEntity) ID() string {
	return e.id
}

// CreatedAt 返回创建时间
func (e *BaseEntity) CreatedAt() time.Time {
	return e.createdAt
}

// UpdatedAt 返回更新时间
func (e *BaseEntity) UpdatedAt() time.Time {
	return e.updatedAt
}

// Version 返回实体版本（用于乐观锁）
func (e *BaseEntity) Version() int {
	return e.version
}

// SetUpdatedAt 设置更新时间
func (e *BaseEntity) SetUpdatedAt(t time.Time) {
	e.updatedAt = t
}

// IncrementVersion 增加版本号
func (e *BaseEntity) IncrementVersion() {
	e.version++
	e.updatedAt = time.Now()
}

// IsTransient 检查实体是否为瞬态（未持久化）
func (e *BaseEntity) IsTransient() bool {
	return e.id == "" || e.createdAt.IsZero()
}

// MarkAsDeleted 标记为已删除（软删除）
func (e *BaseEntity) MarkAsDeleted() {
	e.deleted = true
	e.updatedAt = time.Now()
}

// IsDeleted 检查是否已删除
func (e *BaseEntity) IsDeleted() bool {
	return e.deleted
}

// Equals 比较两个实体是否相等
func (e *BaseEntity) Equals(other Entity) bool {
	if other == nil {
		return false
	}
	return e.ID() == other.ID()
}

// SetCreatedAt 设置创建时间（用于从持久化存储加载）
func (e *BaseEntity) SetCreatedAt(t time.Time) {
	e.createdAt = t
}

// SetVersion 设置版本（用于从持久化存储加载）
func (e *BaseEntity) SetVersion(version int) {
	e.version = version
}

// SetID 设置ID（用于从持久化存储加载）
func (e *BaseEntity) SetID(id string) {
	e.id = id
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