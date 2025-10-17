-- Identity Verification Context: Rollback encrypted identity data table
-- Migration: 20241018_130001_create_encrypted_identity_data_table_rollback
-- Description: Rollback script for encrypted_identity_data table creation

-- Drop functions
DROP FUNCTION IF EXISTS id_number_exists(VARCHAR(64));
DROP FUNCTION IF EXISTS search_users_by_real_name_hash(VARCHAR(64));

-- Drop trigger
DROP TRIGGER IF EXISTS trigger_encrypted_identity_data_updated_at ON encrypted_identity_data;

-- Drop indexes
DROP INDEX IF EXISTS idx_encrypted_identity_data_created_at;
DROP INDEX IF EXISTS idx_encrypted_identity_data_key_version;
DROP INDEX IF EXISTS idx_encrypted_identity_data_hashed_id_number;
DROP INDEX IF EXISTS idx_encrypted_identity_data_hashed_real_name;
DROP INDEX IF EXISTS idx_encrypted_identity_data_verification_id;

-- Drop table
DROP TABLE IF EXISTS encrypted_identity_data;