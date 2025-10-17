-- RBAC Context: Rollback permission groups table
-- Migration: 20241018_130100_create_permission_groups_table_rollback
-- Description: Rollback script for permission_groups table creation

-- Drop functions
DROP FUNCTION IF EXISTS get_permission_group_parents(UUID);
DROP FUNCTION IF EXISTS get_permission_group_children(UUID);
DROP FUNCTION IF EXISTS check_permission_group_circular_reference(UUID, UUID);

-- Drop trigger
DROP TRIGGER IF EXISTS trigger_permission_groups_updated_at ON permission_groups;

-- Drop indexes
DROP INDEX IF EXISTS idx_permission_groups_created_at;
DROP INDEX IF EXISTS idx_permission_groups_active;
DROP INDEX IF EXISTS idx_permission_groups_active_created;
DROP INDEX IF EXISTS idx_permission_groups_parent_id;
DROP INDEX IF EXISTS idx_permission_groups_name;

-- Drop table
DROP TABLE IF EXISTS permission_groups;