# User Context Infrastructure Layer

This directory contains the infrastructure layer implementation for the User bounded context, providing data persistence, caching, and database migration capabilities.

## Components

### UserRepository
- **File**: `user_repository.go`
- **Purpose**: Core repository implementation for user data persistence
- **Features**:
  - GORM-based database operations
  - Built-in caching support
  - User data model mapping
  - Support for all CRUD operations
  - Username and email-based lookups
  - Pagination support

### CachedUserRepository
- **File**: `cached_user_repository.go`
- **Purpose**: Caching decorator for UserRepository
- **Features**:
  - Multi-level caching (by ID, username, email)
  - Configurable TTL
  - Cache invalidation strategies
  - Cache warmup capabilities
  - Cache statistics and monitoring

### UserMigration
- **File**: `user_migration.go`
- **Purpose**: Database schema migration for users table
- **Features**:
  - Table creation and deletion
  - Index management
  - Migration validation
  - Rollback support

### UserServiceProvider
- **File**: `user_service_provider.go`
- **Purpose**: Dependency injection provider for user infrastructure
- **Features**:
  - Repository factory methods
  - Migration registration
  - Configuration-based setup

### Configuration
- **File**: `config.go`
- **Purpose**: Infrastructure configuration management
- **Features**:
  - Database settings
  - Cache configuration
  - Repository options
  - Validation and defaults

## Database Schema

### Users Table
```sql
CREATE TABLE users (
    id VARCHAR(36) PRIMARY KEY,
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    roles TEXT, -- JSON array of roles
    is_active BOOLEAN DEFAULT true,
    last_login_at BIGINT, -- Unix timestamp in milliseconds
    created_at BIGINT NOT NULL, -- Unix timestamp in milliseconds
    updated_at BIGINT NOT NULL, -- Unix timestamp in milliseconds
    version INTEGER DEFAULT 1
);
```

### Indexes
- `idx_users_username` - Unique index on username
- `idx_users_email` - Unique index on email
- `idx_users_is_active` - Index on is_active for filtering
- `idx_users_created_at` - Index on created_at for sorting

## Caching Strategy

### Cache Keys
- `user:id:{user_id}` - User data by ID
- `user:username:{username}` - User data by username
- `user:email:{email}` - User data by email
- `user:count:total` - Total user count

### Cache TTL
- User data: 30 minutes (configurable)
- Count data: 5 minutes (shorter due to frequent changes)

### Cache Invalidation
- Automatic invalidation on user save/delete operations
- Pattern-based cache clearing
- Manual cache management methods

## Usage Examples

### Basic Repository Usage
```go
// Create repository
repo := NewUserRepository(db, cache)

// Save user
err := repo.Save(ctx, user)

// Find by ID
user, err := repo.FindByID(ctx, userID)

// Find by username
user, err := repo.FindByUsername(ctx, username)
```

### Cached Repository Usage
```go
// Create cached repository
baseRepo := NewUserRepository(db, cache)
cachedRepo := NewCachedUserRepository(baseRepo, cache, 30*time.Minute)

// Operations are the same, but with automatic caching
user, err := cachedRepo.FindByID(ctx, userID)
```

### Service Provider Usage
```go
// Create service provider
provider := NewUserServiceProvider(db, cache)

// Get repository
repo := provider.ProvideUserRepository()

// Register migrations
provider.RegisterMigrations(migrationManager)
```

## Configuration

### Default Configuration
```go
config := DefaultUserInfrastructureConfig()
```

### Custom Configuration
```go
config := &UserInfrastructureConfig{
    Database: DatabaseConfig{
        BatchSize:    100,
        QueryTimeout: 30 * time.Second,
    },
    Cache: CacheConfig{
        Enabled: true,
        TTL:     30 * time.Minute,
    },
    Repository: RepositoryConfig{
        DefaultPageSize: 20,
        MaxPageSize:     100,
    },
}
```

## Migration

### Running Migrations
```go
migration := NewUserMigration(db)
err := migration.Up(ctx, database)
```

### Rollback
```go
err := migration.Down(ctx, database)
```

## Performance Considerations

1. **Caching**: Use cached repository for read-heavy workloads
2. **Pagination**: Always use pagination for large result sets
3. **Indexes**: Ensure proper indexes are created for query patterns
4. **Batch Operations**: Use batch size configuration for bulk operations

## Error Handling

The infrastructure layer properly handles and converts database errors to domain errors:
- `gorm.ErrRecordNotFound` → `domain.NotFoundError`
- Database constraint violations → Appropriate domain errors
- Connection errors → Infrastructure errors

## Testing

Each component includes comprehensive test coverage:
- Unit tests for repository operations
- Integration tests with test database
- Cache behavior tests
- Migration validation tests