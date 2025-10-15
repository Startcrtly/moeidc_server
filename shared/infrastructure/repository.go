package infrastructure

import (
	"context"
	"time"

	"moeserver/shared/domain"
)

// Repository 基础仓储接口
type Repository[T domain.AggregateRoot] interface {
	Save(ctx context.Context, aggregate T) error
	FindByID(ctx context.Context, id string) (T, error)
	Delete(ctx context.Context, id string) error
}

// UnitOfWork 工作单元接口
type UnitOfWork interface {
	Begin(ctx context.Context) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// EventBus 事件总线接口
type EventBus interface {
	Publish(ctx context.Context, events ...domain.DomainEvent) error
	Subscribe(eventType string, handler EventHandler) error
}

// EventHandler 事件处理器接口
type EventHandler interface {
	Handle(ctx context.Context, event domain.DomainEvent) error
}

// Cache 缓存接口
type Cache interface {
	Get(ctx context.Context, key string) (interface{}, error)
	Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}