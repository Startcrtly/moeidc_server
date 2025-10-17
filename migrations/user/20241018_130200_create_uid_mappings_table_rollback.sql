-- User Context: Rollback UID mappings table
-- Migration: 20241018_130200_create_uid_mappings_table_rollback
-- Description: Rollback script for uid_mappings table creation

-- Drop functions
DROP FUNCTION IF EXISTS search_users_by_uid(TEXT);
DROP FUNCTION IF EXISTS get_user_with_uid(UUID);
DROP FUNCTION IF EXISTS generate_uids_for_users(UUID[]);
DROP FUNCTION IF EXISTS get_or_create_uid_by_uuid(UUID);
DROP FUNCTION IF EXISTS get_uid_by_uuid(UUID);
DROP FUNCTION IF EXISTS get_uuid_by_uid(BIGINT);
DROP FUNCTION IF EXISTS generate_uid_for_user(UUID);

-- Drop indexes
DROP INDEX IF EXISTS idx_uid_mappings_created_at;
DROP INDEX IF EXISTS idx_uid_mappings_uid;
DROP INDEX IF EXISTS idx_uid_mappings_user_uuid;

-- Drop table
DROP TABLE IF EXISTS uid_mappings;