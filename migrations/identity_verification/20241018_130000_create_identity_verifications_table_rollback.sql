-- Identity Verification Context: Rollback identity verifications table
-- Migration: 20241018_130000_create_identity_verifications_table_rollback
-- Description: Rollback script for identity_verifications table creation

-- Drop functions
DROP FUNCTION IF EXISTS is_user_verified(UUID);
DROP FUNCTION IF EXISTS expire_old_identity_verifications();

-- Drop trigger
DROP TRIGGER IF EXISTS trigger_identity_verifications_updated_at ON identity_verifications;

-- Drop indexes
DROP INDEX IF EXISTS idx_identity_verifications_updated_at;
DROP INDEX IF EXISTS idx_identity_verifications_created_at;
DROP INDEX IF EXISTS idx_identity_verifications_verified;
DROP INDEX IF EXISTS idx_identity_verifications_pending;
DROP INDEX IF EXISTS idx_identity_verifications_status_submitted;
DROP INDEX IF EXISTS idx_identity_verifications_user_id;

-- Drop table
DROP TABLE IF EXISTS identity_verifications;