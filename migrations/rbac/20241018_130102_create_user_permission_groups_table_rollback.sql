-- RBAC Context: Rollback user permission groups table
-- Migration: 20241018_130102_create_user_permission_groups_table_rollback
-- Description: Rollback script for user_permission_groups table creation

-- Drop functions
DROP FUNCTION IF EXISTS get_user_effective_roles(UUID);
DROP FUNCTION IF EXISTS get_user_permission_groups(UUID);
DROP FUNCTION IF EXISTS remove_user_from_permission_group(UUID, UUID);
DROP FUNCTION IF EXISTS assign_user_to_permission_group(UUID, UUID, UUID, TIMESTAMP);
DROP FUNCTION IF EXISTS deactivate_expired_user_permission_groups();

-- Drop trigger
DROP TRIGGER IF EXISTS trigger_user_permission_groups_updated_at ON user_permission_groups;

-- Drop indexes
DROP INDEX IF EXISTS idx_user_permission_groups_assigned_at;
DROP INDEX IF EXISTS idx_user_permission_groups_expires_at;
DROP INDEX IF EXISTS idx_user_permission_groups_active_valid;
DROP INDEX IF EXISTS idx_user_permission_groups_group_active;
DROP INDEX IF EXISTS idx_user_permission_groups_user_active;
DROP INDEX IF EXISTS idx_user_permission_groups_assigned_by;
DROP INDEX IF EXISTS idx_user_permission_groups_group_id;
DROP INDEX IF EXISTS idx_user_permission_groups_user_id;

-- Drop table
DROP TABLE IF EXISTS user_permission_groups;