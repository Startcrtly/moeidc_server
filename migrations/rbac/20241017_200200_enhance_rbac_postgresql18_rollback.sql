-- RBAC Context: Rollback RBAC PostgreSQL 18 enhancements
-- Migration Rollback: 20241017_200200_enhance_rbac_postgresql18
-- Description: Rollback parallel GIN indexes, virtual columns, and skip scan optimizations

-- Drop demonstration functions
DROP FUNCTION IF EXISTS search_permissions_with_gin(TEXT, INTEGER);
DROP FUNCTION IF EXISTS get_permission_aggregations(VARCHAR(50), INTEGER, INTEGER);
DROP FUNCTION IF EXISTS get_role_hierarchy_with_skip_scan(UUID, VARCHAR(50), BOOLEAN, INTEGER);

-- Drop new indexes
DROP INDEX IF EXISTS idx_rbac_role_permissions_skip_scan_hierarchy;
DROP INDEX IF EXISTS idx_rbac_permissions_category;
DROP INDEX IF EXISTS idx_rbac_permissions_role_count;
DROP INDEX IF EXISTS idx_rbac_roles_role_status;
DROP INDEX IF EXISTS idx_rbac_roles_permission_count;
DROP INDEX IF EXISTS idx_rbac_roles_skip_scan_active_count;
DROP INDEX IF EXISTS idx_rbac_roles_skip_scan_status_active;
DROP INDEX IF EXISTS idx_rbac_permissions_skip_scan_category_resource;
DROP INDEX IF EXISTS idx_rbac_permissions_skip_scan_resource_action;
DROP INDEX IF EXISTS idx_rbac_permissions_gin_text_search;
DROP INDEX IF EXISTS idx_rbac_role_permissions_gin_parallel;

-- Remove virtual generated columns
ALTER TABLE rbac_permissions DROP COLUMN IF EXISTS permission_category;
ALTER TABLE rbac_permissions DROP COLUMN IF EXISTS role_count;
ALTER TABLE rbac_roles DROP COLUMN IF EXISTS role_status;
ALTER TABLE rbac_roles DROP COLUMN IF EXISTS permission_count;

-- Recreate original indexes
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_resource_action ON rbac_permissions(resource, action);
CREATE INDEX IF NOT EXISTS idx_rbac_role_permissions_permission_id ON rbac_role_permissions(permission_id, role_id);