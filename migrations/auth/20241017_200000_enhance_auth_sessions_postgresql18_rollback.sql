-- Auth Context: Rollback auth sessions PostgreSQL 18 enhancements
-- Migration Rollback: 20241017_200000_enhance_auth_sessions_postgresql18
-- Description: Rollback UUIDv7, virtual columns, and skip scan optimizations

-- Drop the demonstration function
DROP FUNCTION IF EXISTS get_user_sessions_with_skip_scan(UUID, VARCHAR(20), INTEGER);

-- Drop new indexes
DROP INDEX IF EXISTS idx_auth_sessions_duration;
DROP INDEX IF EXISTS idx_auth_sessions_session_status;
DROP INDEX IF EXISTS idx_auth_sessions_is_expired;
DROP INDEX IF EXISTS idx_auth_sessions_skip_scan_active_expires;
DROP INDEX IF EXISTS idx_auth_sessions_skip_scan_status_user;
DROP INDEX IF EXISTS idx_auth_sessions_skip_scan_user_status;

-- Remove virtual generated columns
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS session_duration_minutes;
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS session_status;
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS is_expired;

-- Restore original default for id column
ALTER TABLE auth_sessions ALTER COLUMN id SET DEFAULT gen_random_uuid();

-- Recreate original index
CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_active ON auth_sessions(user_id, expires_at, is_active);

-- Drop the UUIDv7 function
DROP FUNCTION IF EXISTS generate_uuid_v7();

-- Note: We don't drop the uuid-ossp extension as it might be used by other parts of the system