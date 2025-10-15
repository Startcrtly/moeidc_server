# Database Migration Usage Guide

## Overview

This guide explains how to use the database migration system for the architecture migration project.

## Migration Structure

The migrations are organized by bounded contexts:

```
migrations/
├── auth/           # Authentication context
├── user/           # User context  
├── rbac/           # Role-Based Access Control context
└── README.md
```

## Running Migrations

### 1. Using the Migration Command Line Tool

```bash
# Run all migrations
go run cmd/migrate/main.go -action=migrate

# Run migrations for a specific context
go run cmd/migrate/main.go -action=migrate -context=auth

# Check migration status
go run cmd/migrate/main.go -action=status

# Validate database schema
go run cmd/migrate/main.go -action=validate

# Force run a specific migration
go run cmd/migrate/main.go -action=force -migration=20241016_120000

# Custom database connection
go run cmd/migrate/main.go \
  -action=migrate \
  -host=localhost \
  -port=5432 \
  -database=moeserver \
  -username=postgres \
  -password=password
```

### 2. Using the Migration Initializer in Code

```go
package main

import (
    "context"
    "moeserver/shared/infrastructure"
)

func main() {
    // Database configuration
    dbConfig := infrastructure.DefaultDatabaseConfig()
    dbConfig.Host = "localhost"
    dbConfig.Database = "moeserver"
    
    // Migration configuration
    migrationConfig := infrastructure.DefaultMigrationConfig()
    
    // Create database setup
    dbSetup := infrastructure.NewDatabaseSetup(dbConfig, migrationConfig)
    if err := dbSetup.Initialize(); err != nil {
        panic(err)
    }
    defer dbSetup.Close()
    
    // Run migrations
    ctx := context.Background()
    if err := dbSetup.Initializer.Initialize(ctx); err != nil {
        panic(err)
    }
}
```

## Migration Files

### File Naming Convention

Migration files follow the format: `YYYYMMDD_HHmmss_description.sql`

Example: `20241016_120000_create_auth_sessions_table.sql`

### File Structure

Each migration file contains:
- Header comments with migration metadata
- SQL DDL statements
- Index creation
- Constraint definitions
- Table comments

Example:
```sql
-- Auth Context: Create sessions table
-- Migration: 20241016_120000_create_auth_sessions_table
-- Description: Create auth_sessions table for session management

CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id VARCHAR(64) UNIQUE NOT NULL,
    -- ... other columns
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_auth_sessions_session_id ON auth_sessions(session_id);

-- Add comments
COMMENT ON TABLE auth_sessions IS 'Authentication sessions for user login management';
```

## Database Tables Created

### Auth Context
- `auth_sessions` - User authentication sessions
- `auth_token_blacklist` - Blacklisted JWT tokens

### User Context  
- `users` - User accounts
- `user_profiles` - Extended user profile information

### RBAC Context
- `rbac_roles` - System roles
- `rbac_permissions` - System permissions
- `rbac_role_permissions` - Role-permission associations
- `rbac_user_roles` - User-role associations

## Configuration

### Database Configuration

```yaml
database:
  host: localhost
  port: 5432
  database: moeserver
  username: postgres
  password: password
  ssl_mode: disable
  timezone: Asia/Shanghai
  max_open_conns: 25
  max_idle_conns: 5
  conn_max_lifetime: 5m
  conn_max_idle_time: 10m
  log_level: warn
  slow_threshold: 200ms
```

### Migration Configuration

```yaml
migration:
  auto_migrate: true
  timeout: 5m
  enable_validation: true
  contexts:
    - auth
    - user
    - rbac
```

## Best Practices

### 1. Migration Safety
- Always test migrations on a copy of production data
- Use transactions for complex migrations
- Include rollback procedures for critical changes

### 2. Schema Changes
- Add new columns as nullable initially
- Use separate migrations for structure and data changes
- Create indexes concurrently in production

### 3. Performance Considerations
- Create indexes after bulk data operations
- Use appropriate data types for better performance
- Consider partitioning for large tables

### 4. Monitoring
- Monitor migration execution time
- Check for blocking operations
- Validate data integrity after migrations

## Troubleshooting

### Common Issues

1. **Migration Timeout**
   ```bash
   # Increase timeout
   go run cmd/migrate/main.go -action=migrate -timeout=10m
   ```

2. **Connection Issues**
   ```bash
   # Check database connectivity
   go run cmd/migrate/main.go -action=status
   ```

3. **Failed Migration**
   ```bash
   # Check migration status
   go run cmd/migrate/main.go -action=status
   
   # Force run specific migration
   go run cmd/migrate/main.go -action=force -migration=MIGRATION_ID
   ```

### Recovery Procedures

1. **Rollback Failed Migration**
   - Manually revert database changes
   - Remove migration record from `schema_migrations` table
   - Re-run the corrected migration

2. **Schema Validation Failure**
   ```bash
   # Check what's missing
   go run cmd/migrate/main.go -action=validate
   
   # Run pending migrations
   go run cmd/migrate/main.go -action=migrate
   ```

## Development Workflow

1. **Adding New Migrations**
   - Create migration file in appropriate context directory
   - Follow naming convention
   - Test migration locally
   - Commit migration file

2. **Testing Migrations**
   ```bash
   # Test on clean database
   dropdb moeserver_test && createdb moeserver_test
   go run cmd/migrate/main.go -action=migrate -database=moeserver_test
   ```

3. **Production Deployment**
   - Review all pending migrations
   - Plan maintenance window if needed
   - Run migrations with monitoring
   - Validate schema after deployment