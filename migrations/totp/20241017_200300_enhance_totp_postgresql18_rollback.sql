-- TOTP Context: Rollback TOTP PostgreSQL 18 enhancements
-- Migration Rollback: 20241017_200300_enhance_totp_postgresql18
-- Description: Rollback SHA256crypt encryption, virtual columns, and optimized indexing

-- Drop demonstration and utility functions
DROP FUNCTION IF EXISTS cleanup_validation_logs_with_risk_retention();
DROP FUNCTION IF EXISTS migrate_totp_secrets_to_sha256();
DROP FUNCTION IF EXISTS analyze_validation_risks(VARCHAR(255), INTEGER, INTEGER, INTEGER);
DROP FUNCTION IF EXISTS analyze_totp_security_with_skip_scan(VARCHAR(255), INTEGER, VARCHAR(30), INTEGER);
DROP FUNCTION IF EXISTS verify_totp_secret_sha256(TEXT, TEXT);
DROP FUNCTION IF EXISTS encrypt_totp_secret_sha256(TEXT, TEXT);

-- Drop new indexes
DROP INDEX IF EXISTS idx_validation_log_created_at_partition;
DROP INDEX IF EXISTS idx_validation_log_risk_score;
DROP INDEX IF EXISTS idx_validation_log_validation_result;
DROP INDEX IF EXISTS idx_user_totp_days_since_use;
DROP INDEX IF EXISTS idx_user_totp_security_score;
DROP INDEX IF EXISTS idx_user_totp_totp_status;
DROP INDEX IF EXISTS idx_validation_log_skip_scan_result_risk;
DROP INDEX IF EXISTS idx_validation_log_skip_scan_type_success;
DROP INDEX IF EXISTS idx_validation_log_skip_scan_user_result;
DROP INDEX IF EXISTS idx_user_totp_skip_scan_user_status;
DROP INDEX IF EXISTS idx_user_totp_skip_scan_enabled_security;
DROP INDEX IF EXISTS idx_user_totp_skip_scan_status_enabled;

-- Remove virtual generated columns from validation log
ALTER TABLE totp_validation_log DROP COLUMN IF EXISTS risk_score;
ALTER TABLE totp_validation_log DROP COLUMN IF EXISTS validation_result;

-- Remove virtual generated columns from user_totp
ALTER TABLE user_totp DROP COLUMN IF EXISTS days_since_last_use;
ALTER TABLE user_totp DROP COLUMN IF EXISTS security_score;
ALTER TABLE user_totp DROP COLUMN IF EXISTS totp_status;

-- Recreate original index
CREATE INDEX IF NOT EXISTS idx_validation_log_user_success ON totp_validation_log(user_id, success, created_at);