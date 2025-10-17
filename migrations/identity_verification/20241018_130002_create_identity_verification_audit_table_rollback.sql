-- Identity Verification Context: Rollback identity verification audit table
-- Migration: 20241018_130002_create_identity_verification_audit_table_rollback
-- Description: Rollback script for identity_verification_audit table creation

-- Drop functions
DROP FUNCTION IF EXISTS get_verification_audit_trail(UUID);
DROP FUNCTION IF EXISTS log_identity_verification_audit(UUID, VARCHAR(50), UUID, VARCHAR(20), JSONB, INET, TEXT);

-- Drop indexes
DROP INDEX IF EXISTS idx_identity_verification_audit_details_gin;
DROP INDEX IF EXISTS idx_identity_verification_audit_ip_address;
DROP INDEX IF EXISTS idx_identity_verification_audit_created_at;
DROP INDEX IF EXISTS idx_identity_verification_audit_actor_type_created;
DROP INDEX IF EXISTS idx_identity_verification_audit_action_created;
DROP INDEX IF EXISTS idx_identity_verification_audit_actor_id;
DROP INDEX IF EXISTS idx_identity_verification_audit_verification_id;

-- Drop table
DROP TABLE IF EXISTS identity_verification_audit;