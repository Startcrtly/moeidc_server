-- RBAC Context: Rollback permission group roles table
-- Migration: 20241018_130101_create_permission_group_roles_table_rollback
-- Description: Rollback script for permission_group_roles table creation

-- Drop functions
DROP FUNCTION IF EXISTS get_permission_group_direct_roles(UUID);
DROP FUNCTION IF EXISTS get_permission_group_all_roles(UUID);
DROP FUNCTION IF EXISTS remove_role_from_permission_group(UUID, UUID);
DROP FUNCTION IF EXISTS add_role_to_permission_group(UUID, UUID);

-- Drop indexes
DROP INDEX IF EXISTS idx_permission_group_roles_created_at;
DROP INDEX IF EXISTS idx_permission_group_roles_role_id;
DROP INDEX IF EXISTS idx_permission_group_roles_group_id;

-- Drop table
DROP TABLE IF EXISTS permission_group_roles;