# Database Migrations

This directory contains database migration files organized by bounded contexts.

## Structure

- `auth/` - Authentication context migrations
- `user/` - User context migrations  
- `rbac/` - RBAC context migrations
- `shared/` - Shared infrastructure migrations

## Migration Naming Convention

Migrations follow the format: `YYYYMMDD_HHmmss_description.sql`

Example: `20241016_120000_create_auth_sessions_table.sql`

## Running Migrations

Migrations are managed through the MigrationManager in the shared infrastructure.