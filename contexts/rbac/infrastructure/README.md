# RBAC Infrastructure Layer

This directory contains the infrastructure layer implementation for the RBAC (Role-Based Access Control) context, providing concrete implementations of repositories, caching, audit logging, and other infrastructure concerns.

## Architecture Overview

The RBAC infrastructure layer follows the Clean Architecture principles and implements the interfaces defined in the domain and application layers.

### Key Components

1. **Repository Implementation** (`repository.go`, `user_role_repository.go`)
2. **Data Models** (`models.go`)
3. **Model Converters** (`converters.go`)
4. **Permission Caching** (`permission_cache_repository.go`)
5. **Audit Logging** (`audit_logger.go`, `audit_repository.go`)
6. **Service Provider** (`service_provider.go`)
7. **Database Migrations** (`migrations.go`)

## Database Schema

### Tables

#### rbac_roles
- `id` (VARCHAR(36), PRIMARY KEY) - Role UUID
- `name` (VARCHAR(100), UNIQUE) - Role name
- `description` (TEXT) - Role description
- `is_active` (BOOLEAN) - Whether role is active
- `created_at` (TIMESTAMP) - Creation timestamp
- `updated_at` (TIMESTAMP) - Last update timestamp
- `version` (INTEGER) - Optimistic locking version

#### rbac_permissions
- `id` (VARCHAR(36), PRIMARY KEY) - Permission UUID
- `code` (VARCHAR(100), UNIQUE) - Permission code (e.g., "user:create")
- `name` (VARCHAR(100)) - Permission display name
- `description` (TEXT) - Permission description
- `resource` (VARCHAR(50)) - Resource type
- `action` (VARCHAR(50)) - Action type
- `created_at` (TIMESTAMP) - Creation timestamp

#### rbac_role_permissions
- `role_id` (VARCHAR(36), PRIMARY KEY) - Role UUID
- `permission_id` (VARCHAR(36), PRIMARY KEY) - Permission UUID
- `assigned_at` (BIGINT) - Assignment timestamp (Unix milliseconds)

#### rbac_user_roles
- `id` (VARCHAR(36), PRIMARY KEY) - User role assignment UUID
- `user_id` (VARCHAR(36)) - User UUID
- `role_id` (VARCHAR(36)) - Role UUID
- `assigned_by` (VARCHAR(36)) - Assigner user UUID
- `assigned_at` (BIGINT) - Assignment timestamp (Unix milliseconds)
- `expires_at` (BIGINT, NULLABLE) - Expiration timestamp (Unix milliseconds)
- `is_active` (BOOLEAN) - Whether assignment is active
- `created_at` (BIGINT) - Creation timestamp (Unix milliseconds)

#### rbac_audit_logs
- `id` (VARCHAR(36), PRIMARY KEY) - Audit log UUID
- `event_type` (VARCHAR(50)) - Event type (e.g., "permission_check")
- `user_id` (VARCHAR(36)) - User UUID
- `permission` (VARCHAR(100)) - Permission code
- `resource` (VARCHAR(50)) - Resource type
- `action` (VARCHAR(50)) - Action type
- `result` (BOOLEAN) - Operation result
- `reason` (TEXT) - Reason or error message
- `context` (JSON) - Additional context data
- `request_id` (VARCHAR(100)) - Request ID for tracing
- `session_id` (VARCHAR(100)) - Session ID
- `ip_address` (VARCHAR(45)) - Client IP address
- `user_agent` (TEXT) - Client user agent
- `timestamp` (TIMESTAMP) - Event timestamp
- `created_at` (TIMESTAMP) - Record creation timestamp

## Repository Implementation

### RBACRepository

The main repository implementation that combines role, permission, and user role repositories:

```go
type RBACRepository struct {
    db *gorm.DB
}
```

#### Key Features

- **CRUD Operations**: Full create, read, update, delete operations for roles, permissions, and user roles
- **Complex Queries**: Advanced querying capabilities with filtering, sorting, and pagination
- **Transaction Support**: Database transaction management
- **Batch Operations**: Efficient batch processing for bulk operations
- **Permission Validation**: Real-time permission checking and validation
- **Expiration Management**: Automatic handling of role expiration

#### Methods

##### Role Management
- `SaveRole()` - Save or update a role
- `FindRoleByID()` - Find role by ID
- `FindRoleByName()` - Find role by name
- `FindAllRoles()` - Get all roles
- `FindActiveRoles()` - Get active roles only
- `DeleteRole()` - Delete a role
- `AssignPermissionToRole()` - Assign permission to role
- `RemovePermissionFromRole()` - Remove permission from role

##### Permission Management
- `SavePermission()` - Save or update a permission
- `FindPermissionByID()` - Find permission by ID
- `FindPermissionByCode()` - Find permission by code
- `FindAllPermissions()` - Get all permissions
- `FindPermissionsByResource()` - Find permissions by resource type
- `FindPermissionsByAction()` - Find permissions by action type

##### User Role Management
- `SaveUserRole()` - Save or update user role assignment
- `FindUserRoles()` - Find user's roles
- `FindActiveUserRoles()` - Find user's active roles
- `RemoveUserRole()` - Remove role from user
- `FindExpiredUserRoles()` - Find expired role assignments
- `MarkUserRolesAsExpired()` - Mark roles as expired

##### Permission Queries
- `FindUserPermissions()` - Get user's effective permissions
- `FindUserPermissionCodes()` - Get user's permission codes
- `HasPermission()` - Check if user has specific permission
- `HasAnyPermission()` - Check if user has any of the permissions
- `HasAllPermissions()` - Check if user has all permissions
- `ValidateUserPermission()` - Validate user permission for resource/action

## Caching Strategy

### PermissionCacheRepository

Implements intelligent caching for permission data to improve performance:

```go
type PermissionCacheRepository struct {
    cache sharedInfra.Cache
}
```

#### Cache Keys

- `rbac:user_permissions:{userID}` - User permission codes
- `rbac:role_permissions:{roleID}` - Role permission codes
- `rbac:token_blacklist:{tokenHash}` - Blacklisted JWT tokens

#### Features

- **TTL Management**: Configurable time-to-live for different cache types
- **Batch Operations**: Efficient batch get/set operations
- **Cache Warming**: Proactive cache population for frequently accessed data
- **Invalidation Strategies**: Smart cache invalidation on data changes
- **Statistics**: Cache hit rate and usage statistics
- **Compression**: Optional data compression for large cache entries

#### Cache Strategy Configuration

```go
type CacheStrategy struct {
    UserPermissionTTL    time.Duration // Default: 30 minutes
    RolePermissionTTL    time.Duration // Default: 60 minutes
    TokenBlacklistTTL    time.Duration // Default: 24 hours
    WarmupBatchSize      int           // Default: 100
    MaxRetries           int           // Default: 3
    RetryDelay           time.Duration // Default: 100ms
    EnableCompression    bool          // Default: true
    EnableDistribution   bool          // Default: false
}
```

## Audit Logging

### AuditLogger

Provides comprehensive audit logging for all RBAC operations:

```go
type AuditLogger struct {
    logger          sharedInfra.Logger
    auditRepository application.AuditRepository
}
```

#### Audit Events

- `permission_check` - Permission validation attempts
- `permission_denied` - Permission denials
- `api_access_denied` - API access denials
- `role_assignment` - Role assignments to users
- `role_removal` - Role removals from users
- `permission_assignment` - Permission assignments to roles
- `permission_removal` - Permission removals from roles
- `cache_operation` - Cache operations
- `security_event` - Security-related events

#### Features

- **Dual Logging**: Both structured logging and database persistence
- **Context Extraction**: Automatic extraction of request context (IP, user agent, etc.)
- **Severity Levels**: Different log levels based on event importance
- **Searchable Storage**: Database storage for audit log queries and analysis
- **Retention Management**: Automatic cleanup of old audit logs

### AuditRepository

Database persistence for audit logs with advanced querying capabilities:

#### Features

- **Flexible Filtering**: Filter by user, event type, resource, action, time range, etc.
- **Pagination**: Efficient pagination for large audit log datasets
- **Statistics**: Comprehensive audit statistics and reporting
- **Data Retention**: Configurable retention policies with automatic cleanup
- **Performance Optimization**: Indexed queries for fast retrieval

## Service Provider

### RBACServiceProvider

Dependency injection container for RBAC services:

```go
type RBACServiceProvider struct {
    db     *gorm.DB
    cache  sharedInfra.Cache
    logger sharedInfra.Logger
}
```

#### Provided Services

- `rbac.repository` - Main RBAC repository
- `rbac.cache_repository` - Permission cache repository
- `rbac.audit_repository` - Audit log repository
- `rbac.audit_logger` - Audit logger
- `rbac.authorization_service` - Authorization service
- `rbac.role_service` - Role management service
- `rbac.permission_service` - Permission management service
- `rbac.user_role_service` - User role management service
- `rbac.application_service` - Main RBAC application service

## Database Migrations

### Migration Functions

- `AutoMigrate()` - Automatically create/update table schemas
- `CreateIndexes()` - Create performance indexes
- `DropTables()` - Drop all RBAC tables (for testing/reset)
- `SeedData()` - Initialize basic roles and permissions

### Index Strategy

The implementation creates several indexes for optimal query performance:

- Composite indexes on frequently queried columns
- Time-based indexes for audit logs
- User-role relationship indexes
- Permission lookup indexes

## Performance Considerations

### Query Optimization

1. **Indexed Queries**: All frequently used queries are backed by database indexes
2. **Batch Operations**: Bulk operations for better performance
3. **Connection Pooling**: Efficient database connection management
4. **Query Caching**: Intelligent caching of expensive queries

### Caching Strategy

1. **Multi-Level Caching**: Application-level and database-level caching
2. **Cache Warming**: Proactive loading of frequently accessed data
3. **Smart Invalidation**: Targeted cache invalidation on data changes
4. **Compression**: Optional compression for large cache entries

### Scalability

1. **Horizontal Scaling**: Stateless design supports horizontal scaling
2. **Read Replicas**: Support for read replica databases
3. **Distributed Caching**: Support for distributed cache systems
4. **Async Processing**: Background processing for non-critical operations

## Security Features

### Data Protection

1. **SQL Injection Prevention**: Parameterized queries and ORM protection
2. **Input Validation**: Comprehensive input validation at all levels
3. **Audit Trail**: Complete audit trail for all operations
4. **Token Blacklisting**: JWT token blacklist support

### Access Control

1. **Permission Validation**: Real-time permission checking
2. **Role Expiration**: Automatic role expiration handling
3. **Session Management**: Integration with session management
4. **IP Tracking**: IP address tracking for audit purposes

## Usage Examples

### Basic Setup

```go
// Initialize service provider
provider := NewRBACServiceProvider(db, cache, logger)

// Get repository
repo := provider.ProvideRBACRepository()

// Get application service
appService := provider.ProvideRBACApplicationService()
```

### Permission Checking

```go
// Check user permission
userID, _ := domain.NewUserIDFromString("user-123")
hasPermission, err := repo.HasPermission(ctx, userID, "user:create")

// Validate resource access
canAccess, err := repo.ValidateUserPermission(ctx, userID, 
    domain.ResourceTypeUser, domain.ActionTypeCreate)
```

### Caching Operations

```go
// Get cached permissions
cacheRepo := provider.ProvidePermissionCacheRepository()
permissions, err := cacheRepo.GetUserPermissions(ctx, "user-123")

// Warm up cache
strategy := DefaultCacheStrategy()
err = cacheRepo.WarmupCache(ctx, strategy)
```

### Audit Logging

```go
// Log permission check
auditLogger := provider.ProvideAuditLogger()
auditLogger.LogPermissionCheck(ctx, "user-123", "user:create", true, "")

// Query audit logs
auditRepo := provider.ProvideAuditRepository()
filter := &application.AuditLogFilter{
    UserID: "user-123",
    StartTime: time.Now().AddDate(0, 0, -7),
}
logs, err := auditRepo.FindAuditLogs(ctx, filter)
```

## Testing

The infrastructure layer includes comprehensive test coverage:

- Unit tests for all repository methods
- Integration tests with real database
- Cache behavior tests
- Audit logging tests
- Performance benchmarks

## Monitoring and Observability

### Metrics

- Query execution times
- Cache hit rates
- Permission check frequencies
- Audit log volumes
- Error rates

### Health Checks

- Database connectivity
- Cache availability
- Repository functionality
- Service dependencies

## Configuration

### Environment Variables

- `RBAC_CACHE_TTL` - Default cache TTL
- `RBAC_AUDIT_RETENTION_DAYS` - Audit log retention period
- `RBAC_BATCH_SIZE` - Default batch operation size
- `RBAC_ENABLE_AUDIT` - Enable/disable audit logging

### Database Configuration

- Connection pooling settings
- Query timeout configuration
- Transaction isolation levels
- Index maintenance settings

This infrastructure implementation provides a robust, scalable, and secure foundation for the RBAC system, with comprehensive caching, audit logging, and performance optimization features.