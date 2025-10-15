package domain

import (
	"time"

	"github.com/google/uuid"
)

// Entity 实体基接口
type Entity interface {
	ID() string
	Equals(other Entity) bool
	IsTransient() bool
	MarkAsDeleted()
	IsDeleted() bool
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
