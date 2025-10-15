-- DragonflyDB Context: Create cache structure
-- Migration: 20241016_120300_create_dragonfly_cache_structure
-- Description: Initialize DragonflyDB cache structure and key patterns

-- Note: DragonflyDB is a Redis-compatible in-memory database
-- This file documents the key patterns and data structures used

-- Key Patterns Documentation:
-- 
-- Auth Context Keys:
-- auth:session:{session_id} - Session data (Hash)
-- auth:user_sessions:{user_id} - User's active sessions (Set)
-- auth:blacklist:{token_hash} - Blacklisted tokens (String with TTL)
-- auth:login_attempts:{ip} - Login attempt tracking (String with TTL)
-- 
-- User Context Keys:
-- user:profile:{user_id} - User profile cache (Hash)
-- user:preferences:{user_id} - User preferences (Hash)
-- user:activity:{user_id} - User activity tracking (Sorted Set)
-- user:online - Currently online users (Set)
-- 
-- RBAC Context Keys:
-- rbac:user_roles:{user_id} - User's roles (Set)
-- rbac:role_permissions:{role_id} - Role's permissions (Set)
-- rbac:user_permissions:{user_id} - Cached user permissions (Set with TTL)
-- rbac:permission_cache:{user_id}:{resource} - Resource-specific permissions (String with TTL)
-- 
-- Cache Indexes:
-- index:users:active - Active users index (Set)
-- index:sessions:active - Active sessions index (Set)
-- index:roles:active - Active roles index (Set)
-- 
-- Statistics Keys:
-- stats:daily:{date} - Daily statistics (Hash)
-- stats:hourly:{date}:{hour} - Hourly statistics (Hash)
-- stats:counters - Global counters (Hash)

-- DragonflyDB Configuration Commands (to be executed via client):
-- These are not SQL commands but DragonflyDB/Redis commands

-- Set memory policy
-- CONFIG SET maxmemory-policy allkeys-lru

-- Set save policy for persistence
-- CONFIG SET save "900 1 300 10 60 10000"

-- Set key expiration scanning
-- CONFIG SET hz 10

-- Enable keyspace notifications for cache invalidation
-- CONFIG SET notify-keyspace-events "Ex"

-- Performance tuning
-- CONFIG SET tcp-keepalive 300
-- CONFIG SET timeout 0

-- Logging configuration
-- CONFIG SET loglevel notice

-- This migration creates the logical structure documentation
-- Actual key creation happens through application code