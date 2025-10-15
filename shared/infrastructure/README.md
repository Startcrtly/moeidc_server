# Infrastructure Layer Organization

This directory contains the infrastructure layer components organized by functionality.

## Directory Structure

```
shared/infrastructure/
├── cache/                  # 缓存相关组件
│   ├── dragonfly_client.go    # DragonflyDB客户端
│   └── dragonfly_repository.go # DragonflyDB仓储实现
├── config/                 # 配置管理
│   └── config.go              # 应用配置定义
├── container/              # 依赖注入容器
│   └── container.go           # DI容器实现
├── events/                 # 事件总线
│   └── event_bus.go           # 事件总线实现
├── logging/                # 日志系统
│   └── logger.go              # 日志接口定义
├── migration/              # 数据库迁移
│   └── dragonfly_migration.go # DragonflyDB迁移管理
├── monitoring/             # 监控和健康检查
│   ├── monitor.go             # 监控接口
│   └── health_checks.go       # 健康检查实现
├── persistence/            # 持久化层
│   └── interfaces.go          # 持久化接口定义
└── totp/                   # TOTP相关功能
```

## Component Descriptions

### Cache (`cache/`)
- **DragonflyDB Client**: High-performance in-memory database client
- **Cache Repository**: Repository pattern implementation for caching

### Config (`config/`)
- **Application Configuration**: Centralized configuration management
- **Environment Variables**: Support for environment-based configuration

### Container (`container/`)
- **Dependency Injection**: Service container for dependency management
- **Service Lifetime**: Support for Singleton, Transient, and Scoped lifetimes

### Events (`events/`)
- **Event Bus**: Asynchronous and synchronous event processing
- **Event Handlers**: Event handler registration and management

### Logging (`logging/`)
- **Structured Logging**: Interface for structured logging
- **Log Levels**: Support for different log levels (Debug, Info, Warn, Error)

### Migration (`migration/`)
- **Database Migrations**: SQL database migration management
- **Cache Migrations**: DragonflyDB structure initialization

### Monitoring (`monitoring/`)
- **Health Checks**: System health monitoring
- **Metrics Collection**: Application metrics gathering

### Persistence (`persistence/`)
- **Repository Pattern**: Generic repository interfaces
- **Unit of Work**: Transaction management pattern
- **Database Abstraction**: Database connection and query interfaces

## Usage Examples

### Database Setup
```go
// PostgreSQL + DragonflyDB setup
pgConfig := infrastructure.DefaultDatabaseConfig()
dfConfig := cache.DefaultDragonflyConfig()

dbSetup := infrastructure.NewFullDatabaseSetup(pgConfig, dfConfig)
if err := dbSetup.Initialize(); err != nil {
    log.Fatal(err)
}
defer dbSetup.Close()
```

### Cache Usage
```go
// DragonflyDB cache
client := cache.NewDragonflyClient(config)
if err := client.Connect(); err != nil {
    log.Fatal(err)
}

cacheRepo := cache.NewCacheRepository(client.GetClient(), "myapp")
```

### Event Bus
```go
// Async event bus
logger := logging.NewLogger()
eventBus := events.NewAsyncEventBus(4, 1000, logger)

if err := eventBus.Start(ctx); err != nil {
    log.Fatal(err)
}
defer eventBus.Stop(ctx)
```

### Health Monitoring
```go
// Health checks
dbChecker := monitoring.NewDatabaseHealthChecker(db)
cacheChecker := monitoring.NewCacheHealthChecker(cacheRepo)

composite := monitoring.NewCompositeHealthChecker("system", 
    dbChecker, cacheChecker)
```

## Migration Guide

If you're migrating from the old structure, here are the key changes:

1. **Cache components** moved to `cache/` directory
2. **Event bus** moved to `events/` directory  
3. **Logging interfaces** moved to `logging/` directory
4. **Health checks** moved to `monitoring/` directory
5. **Container/DI** moved to `container/` directory
6. **Migration management** moved to `migration/` directory

## Best Practices

1. **Separation of Concerns**: Each directory handles a specific infrastructure concern
2. **Interface Segregation**: Interfaces are defined close to their implementations
3. **Dependency Direction**: Infrastructure depends on domain, not vice versa
4. **Configuration**: Use environment variables for deployment-specific settings
5. **Error Handling**: Proper error wrapping and context propagation
6. **Resource Management**: Always close resources (connections, clients, etc.)

## Testing

Each component should have corresponding tests in the same directory:
- Unit tests for individual components
- Integration tests for database/cache interactions
- Health check validation tests