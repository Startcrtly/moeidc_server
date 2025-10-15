# RBAC Application Layer

This directory contains the application layer implementation for the RBAC (Role-Based Access Control) bounded context.

## Overview

The RBAC application layer provides business use cases and orchestrates domain objects to fulfill business requirements. It implements permission verification, role management, and caching strategies.

## Architecture

### Services

#### AuthorizationService
- **Purpose**: Handles permission verification and access control
- **Key Features**:
  - Permission checking with caching optimization
  - Batch permission verification
  - Token blacklist management
  - Audit logging for security events

#### RoleService
- **Purpose**: Manages role lifecycle and role-permission assignments
- **Key Features**:
  - Role CRUD operations
  - Permission assignment/removal
  - Role activation/deactivation
  - Business rule validation

#### PermissionService
- **Purpose**: Manages permission definitions and metadata
- **Key Features**:
  - Permission CRUD operations
  - Resource and action validation
  - Permission categorization

#### UserRoleService
- **Purpose**: Manages user-role assignments and relationships
- **Key Features**:
  - Role assignment/removal for users
  - Temporary role support with expiration
  - Batch role operations
  - Role expiration processing

#### RBACApplicationService
- **Purpose**: Unified facade for all RBAC operations
- **Key Features**:
  - Coordinates all RBAC services
  - Cache management and optimization
  - Cross-service transaction handling

## Caching Strategy

### Multi-Level Caching
1. **User Permission Cache**: Stores computed user permissions (TTL: 15 minutes)
2. **Role Permission Cache**: Stores role-specific permissions (TTL: 30 minutes)
3. **Token Blacklist Cache**: Stores revoked JWT tokens

### Cache Optimization Features
- **Batch Operations**: Reduces database queries through batch processing
- **Cache Warmup**: Preloads frequently accessed permissions
- **Intelligent Invalidation**: Selective cache invalidation based on changes
- **Fallback Strategy**: Graceful degradation when cache is unavailable

### Cache Management
```go
// Invalidate user permissions after role changes
service.InvalidateUserPermissionCache(ctx, userID)

// Warmup cache for active users
service.WarmupPermissionCache(ctx)

// Get cache statistics
stats, err := service.GetCacheStats(ctx)
```

## Permission Verification

### Basic Permission Check
```go
hasPermission, err := authService.HasPermission(ctx, userID, "rbac:role:create")
```

### Batch Permission Check
```go
results, err := authService.BatchHasPermission(ctx, userIDs, "rbac:role:read")
```

### API Access Validation
```go
err := authService.ValidateAPIAccess(ctx, userID, "Role", "create")
```

## Audit Logging

All security-sensitive operations are automatically logged:
- Permission checks (granted/denied)
- Role assignments/removals
- Permission assignments/removals
- Cache operations
- Security events

### Audit Log Structure
```json
{
  "timestamp": "2023-01-01T00:00:00Z",
  "event_type": "permission_check",
  "user_id": "user_123",
  "permission": "rbac:role:create",
  "result": true,
  "reason": "permission granted",
  "context": {
    "request_id": "req_456",
    "ip_address": "192.168.1.1"
  }
}
```

## Error Handling

### Domain Errors
- `ValidationError`: Input validation failures
- `BusinessRuleError`: Business logic violations
- `NotFoundError`: Resource not found
- `ForbiddenError`: Access denied

### Error Propagation
Errors are properly categorized and include contextual information for debugging and monitoring.

## Performance Considerations

### Query Optimization
- Batch queries for multiple users/roles
- Efficient permission aggregation
- Database index optimization

### Caching Strategy
- Intelligent cache warming
- Selective invalidation
- Cache hit ratio monitoring

### Async Operations
- Background cache updates
- Async audit logging
- Non-blocking cache operations

## Usage Examples

### Role Management
```go
// Create role with permissions
req := &CreateRoleRequest{
    Name: "Editor",
    Description: "Content editor role",
    Permissions: []string{"content:create", "content:update"},
}
role, err := roleService.CreateRole(ctx, req)

// Assign role to user
assignReq := &AssignRoleRequest{
    UserID: "user_123",
    RoleID: role.ID,
    AssignedBy: "admin_456",
}
err = userRoleService.AssignRole(ctx, assignReq)
```

### Permission Verification
```go
// Check single permission
canCreate, err := authService.HasPermission(ctx, "user_123", "content:create")

// Check multiple permissions
canEdit, err := authService.HasAllPermissions(ctx, "user_123", 
    []string{"content:update", "content:publish"})

// Get all user permissions
permissions, err := authService.GetUserPermissions(ctx, "user_123")
```

### Cache Management
```go
// Warmup cache for active users
err := rbacService.WarmupPermissionCache(ctx)

// Get cache statistics
stats, err := rbacService.GetCacheStats(ctx)
fmt.Printf("Cache hit ratio: %.2f%%", stats.CacheHitRatio*100)

// Invalidate specific user cache
err = rbacService.InvalidateUserPermissionCache(ctx, "user_123")
```

## Testing

### Unit Tests
Each service has comprehensive unit tests covering:
- Happy path scenarios
- Error conditions
- Edge cases
- Cache behavior

### Integration Tests
- Database integration
- Cache integration
- Cross-service interactions

### Performance Tests
- Cache performance
- Batch operation efficiency
- Concurrent access patterns

## Monitoring

### Metrics
- Permission check latency
- Cache hit/miss ratios
- Error rates by operation
- Audit log volume

### Health Checks
- Database connectivity
- Cache availability
- Service dependencies

## Configuration

### Cache Settings
```yaml
rbac:
  cache:
    user_permission_ttl: 15m
    role_permission_ttl: 30m
    warmup_enabled: true
    batch_size: 100
```

### Audit Settings
```yaml
rbac:
  audit:
    enabled: true
    log_level: info
    include_context: true
    async_logging: true
```

## Migration Notes

This implementation represents the migrated and enhanced RBAC application layer with:
- Improved caching strategies
- Better error handling
- Comprehensive audit logging
- Performance optimizations
- Enhanced security features

The migration maintains backward compatibility while adding new capabilities for better scalability and maintainability.