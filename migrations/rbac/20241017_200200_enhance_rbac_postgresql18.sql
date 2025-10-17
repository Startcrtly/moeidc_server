-- RBAC Context: Enhance RBAC with PostgreSQL 18 features
-- Migration: 20241017_200200_enhance_rbac_postgresql18
-- Description: Optimize RBAC with parallel GIN indexes, virtual columns, and skip scan optimizations

-- Add virtual generated columns for permission aggregations in roles
ALTER TABLE rbac_roles 
ADD COLUMN IF NOT EXISTS permission_count INTEGER 
GENERATED ALWAYS AS (
    (SELECT COUNT(*) FROM rbac_role_permissions rp WHERE rp.role_id = rbac_roles.id)
) STORED;

ALTER TABLE rbac_roles 
ADD COLUMN IF NOT EXISTS role_status VARCHAR(20) 
GENERATED ALWAYS AS (
    CASE 
        WHEN NOT is_active THEN 'inactive'
        WHEN permission_count = 0 THEN 'no_permissions'
        WHEN permission_count > 10 THEN 'high_privilege'
        WHEN permission_count > 5 THEN 'medium_privilege'
        ELSE 'low_privilege'
    END
) STORED;

-- Add virtual generated columns for permission usage statistics
ALTER TABLE rbac_permissions 
ADD COLUMN IF NOT EXISTS role_count INTEGER 
GENERATED ALWAYS AS (
    (SELECT COUNT(*) FROM rbac_role_permissions rp WHERE rp.permission_id = rbac_permissions.id)
) STORED;

ALTER TABLE rbac_permissions 
ADD COLUMN IF NOT EXISTS permission_category VARCHAR(50) 
GENERATED ALWAYS AS (
    CASE 
        WHEN resource IN ('user', 'profile') THEN 'user_management'
        WHEN resource IN ('role', 'permission') THEN 'access_control'
        WHEN resource IN ('auth', 'session') THEN 'authentication'
        WHEN resource IN ('totp', 'security') THEN 'security'
        ELSE 'general'
    END
) STORED;

-- Create parallel GIN indexes for role-permission lookups (PostgreSQL 18+)
-- These will be built in parallel for better performance

-- Drop existing indexes that will be replaced
DROP INDEX IF EXISTS idx_rbac_role_permissions_permission_id;

-- Create parallel GIN index for complex role-permission queries
-- This supports efficient lookups for permission aggregations
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_rbac_role_permissions_gin_parallel 
ON rbac_role_permissions USING GIN (
    (ARRAY[role_id::text, permission_id::text])
);

-- Create parallel GIN index for permission text search
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_rbac_permissions_gin_text_search 
ON rbac_permissions USING GIN (
    to_tsvector('english', coalesce(name, '') || ' ' || coalesce(description, '') || ' ' || coalesce(resource, '') || ' ' || coalesce(action, ''))
);

-- Create skip scan optimized indexes for role hierarchy queries
-- Drop old indexes that don't support skip scan efficiently
DROP INDEX IF EXISTS idx_rbac_permissions_resource_action;

-- Create optimized multicolumn indexes for skip scan
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_skip_scan_resource_action 
ON rbac_permissions(resource, action, permission_category);

CREATE INDEX IF NOT EXISTS idx_rbac_permissions_skip_scan_category_resource 
ON rbac_permissions(permission_category, resource, created_at);

-- Create skip scan indexes for roles
CREATE INDEX IF NOT EXISTS idx_rbac_roles_skip_scan_status_active 
ON rbac_roles(role_status, is_active, created_at);

CREATE INDEX IF NOT EXISTS idx_rbac_roles_skip_scan_active_count 
ON rbac_roles(is_active, permission_count, name);

-- Create indexes on virtual generated columns
CREATE INDEX IF NOT EXISTS idx_rbac_roles_permission_count 
ON rbac_roles(permission_count) WHERE permission_count > 0;

CREATE INDEX IF NOT EXISTS idx_rbac_roles_role_status 
ON rbac_roles(role_status);

CREATE INDEX IF NOT EXISTS idx_rbac_permissions_role_count 
ON rbac_permissions(role_count) WHERE role_count > 0;

CREATE INDEX IF NOT EXISTS idx_rbac_permissions_category 
ON rbac_permissions(permission_category);

-- Create composite index for role hierarchy queries with skip scan support
CREATE INDEX IF NOT EXISTS idx_rbac_role_permissions_skip_scan_hierarchy 
ON rbac_role_permissions(role_id, permission_id, created_at);

-- Add comments for new columns
COMMENT ON COLUMN rbac_roles.permission_count IS 'Virtual column: number of permissions assigned to this role';
COMMENT ON COLUMN rbac_roles.role_status IS 'Virtual column: role status based on permissions and activity';
COMMENT ON COLUMN rbac_permissions.role_count IS 'Virtual column: number of roles using this permission';
COMMENT ON COLUMN rbac_permissions.permission_category IS 'Virtual column: categorized permission type';

-- Create function for efficient role hierarchy queries using skip scan
CREATE OR REPLACE FUNCTION get_role_hierarchy_with_skip_scan(
    p_role_id UUID DEFAULT NULL,
    p_permission_category VARCHAR(50) DEFAULT NULL,
    p_include_inactive BOOLEAN DEFAULT FALSE,
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    role_id UUID,
    role_name VARCHAR(100),
    role_status VARCHAR(20),
    permission_count INTEGER,
    permission_id UUID,
    permission_code VARCHAR(100),
    permission_category VARCHAR(50),
    resource VARCHAR(50),
    action VARCHAR(50)
) AS $
BEGIN
    -- This query leverages skip scan optimization for flexible filtering
    RETURN QUERY
    SELECT 
        r.id as role_id,
        r.name as role_name,
        r.role_status,
        r.permission_count,
        p.id as permission_id,
        p.code as permission_code,
        p.permission_category,
        p.resource,
        p.action
    FROM rbac_roles r
    JOIN rbac_role_permissions rp ON r.id = rp.role_id
    JOIN rbac_permissions p ON rp.permission_id = p.id
    WHERE 
        (p_role_id IS NULL OR r.id = p_role_id)
        AND (p_permission_category IS NULL OR p.permission_category = p_permission_category)
        AND (p_include_inactive OR r.is_active = true)
    ORDER BY r.name, p.resource, p.action
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Create function for permission aggregation queries
CREATE OR REPLACE FUNCTION get_permission_aggregations(
    p_resource VARCHAR(50) DEFAULT NULL,
    p_min_role_count INTEGER DEFAULT 1,
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    permission_id UUID,
    permission_code VARCHAR(100),
    permission_name VARCHAR(100),
    resource VARCHAR(50),
    action VARCHAR(50),
    permission_category VARCHAR(50),
    role_count INTEGER,
    roles_using_permission TEXT[]
) AS $
BEGIN
    RETURN QUERY
    SELECT 
        p.id as permission_id,
        p.code as permission_code,
        p.name as permission_name,
        p.resource,
        p.action,
        p.permission_category,
        p.role_count,
        ARRAY(
            SELECT r.name 
            FROM rbac_roles r 
            JOIN rbac_role_permissions rp ON r.id = rp.role_id 
            WHERE rp.permission_id = p.id AND r.is_active = true
            ORDER BY r.name
        ) as roles_using_permission
    FROM rbac_permissions p
    WHERE 
        (p_resource IS NULL OR p.resource = p_resource)
        AND p.role_count >= p_min_role_count
    ORDER BY p.role_count DESC, p.resource, p.action
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Create function to demonstrate parallel GIN index usage for text search
CREATE OR REPLACE FUNCTION search_permissions_with_gin(
    p_search_text TEXT,
    p_limit INTEGER DEFAULT 50
)
RETURNS TABLE (
    permission_id UUID,
    permission_code VARCHAR(100),
    permission_name VARCHAR(100),
    resource VARCHAR(50),
    action VARCHAR(50),
    description TEXT,
    relevance_rank REAL
) AS $
BEGIN
    RETURN QUERY
    SELECT 
        p.id as permission_id,
        p.code as permission_code,
        p.name as permission_name,
        p.resource,
        p.action,
        p.description,
        ts_rank(
            to_tsvector('english', coalesce(p.name, '') || ' ' || coalesce(p.description, '') || ' ' || coalesce(p.resource, '') || ' ' || coalesce(p.action, '')),
            plainto_tsquery('english', p_search_text)
        ) as relevance_rank
    FROM rbac_permissions p
    WHERE to_tsvector('english', coalesce(p.name, '') || ' ' || coalesce(p.description, '') || ' ' || coalesce(p.resource, '') || ' ' || coalesce(p.action, ''))
          @@ plainto_tsquery('english', p_search_text)
    ORDER BY relevance_rank DESC, p.name
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Add function comments
COMMENT ON FUNCTION get_role_hierarchy_with_skip_scan IS 'Get role hierarchy using PostgreSQL 18 skip scan optimization';
COMMENT ON FUNCTION get_permission_aggregations IS 'Get permission usage statistics with role aggregations';
COMMENT ON FUNCTION search_permissions_with_gin IS 'Full-text search permissions using parallel GIN indexes';