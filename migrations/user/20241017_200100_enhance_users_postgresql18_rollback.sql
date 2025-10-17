-- User Context: Rollback users PostgreSQL 18 enhancements
-- Migration Rollback: 20241017_200100_enhance_users_postgresql18
-- Description: Rollback SHA256crypt hashing, virtual columns, and temporal constraints

-- Drop demonstration functions
DROP FUNCTION IF EXISTS get_valid_users_in_period(TIMESTAMP, TIMESTAMP, INTEGER);
DROP FUNCTION IF EXISTS migrate_user_passwords_to_sha256();
DROP FUNCTION IF EXISTS verify_password_sha256(TEXT, TEXT);
DROP FUNCTION IF EXISTS hash_password_sha256(TEXT);

-- Drop new indexes
DROP INDEX IF EXISTS idx_users_validity_period;
DROP INDEX IF EXISTS idx_users_profile_completeness;
DROP INDEX IF EXISTS idx_users_days_since_login;
DROP INDEX IF EXISTS idx_users_is_account_valid;
DROP INDEX IF EXISTS idx_users_account_status;
DROP INDEX IF EXISTS idx_users_skip_scan_validity;
DROP INDEX IF EXISTS idx_users_skip_scan_active_login;
DROP INDEX IF EXISTS idx_users_skip_scan_status_created;

-- Drop temporal constraints
DROP CONSTRAINT IF EXISTS chk_users_no_overlap_validity ON users;
DROP CONSTRAINT IF EXISTS chk_users_validity_period ON users;

-- Remove virtual generated columns and temporal columns
ALTER TABLE users DROP COLUMN IF EXISTS profile_completeness_score;
ALTER TABLE users DROP COLUMN IF EXISTS days_since_last_login;
ALTER TABLE users DROP COLUMN IF EXISTS is_account_valid;
ALTER TABLE users DROP COLUMN IF EXISTS valid_until;
ALTER TABLE users DROP COLUMN IF EXISTS valid_from;
ALTER TABLE users DROP COLUMN IF EXISTS account_status;

-- Recreate original index
CREATE INDEX IF NOT EXISTS idx_users_active_created ON users(is_active, created_at);