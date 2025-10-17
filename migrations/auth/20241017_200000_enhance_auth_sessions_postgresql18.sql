-- Auth Context: Enhance auth sessions with PostgreSQL 18 features
-- Migration: 20241017_200000_enhance_auth_sessions_postgresql18
-- Description: Upgrade auth_sessions table with UUIDv7, virtual columns, and skip scan optimizations

-- Enable UUIDv7 extension if available (PostgreSQL 18+)
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Create UUIDv7 function for PostgreSQL 18 (fallback to gen_random_uuid for older versions)
CREATE OR REPLACE FUNCTION generate_uuid_v7()
RETURNS UUID AS $
BEGIN
    -- Try to use uuidv7() if available (PostgreSQL 18+)
    BEGIN
        RETURN uuidv7();
    EXCEPTION
        WHEN undefined_function THEN
            -- Fallback to gen_random_uuid() for older PostgreSQL versions
            RETURN gen_random_uuid();
    END;
END;
$ LANGUAGE plpgsql;

-- Add virtual generated columns for session status calculations
ALTER TABLE auth_sessions 
ADD COLUMN IF NOT EXISTS is_expired BOOLEAN 
GENERATED ALWAYS AS (expires_at < NOW()) STORED;

ALTER TABLE auth_sessions 
ADD COLUMN IF NOT EXISTS session_status VARCHAR(20) 
GENERATED ALWAYS AS (
    CASE 
        WHEN NOT is_active THEN 'inactive'
        WHEN expires_at < NOW() THEN 'expired'
        WHEN expires_at < NOW() + INTERVAL '1 hour' THEN 'expiring_soon'
        ELSE 'active'
    END
) STORED;

ALTER TABLE auth_sessions 
ADD COLUMN IF NOT EXISTS session_duration_minutes INTEGER 
GENERATED ALWAYS AS (
    EXTRACT(EPOCH FROM (expires_at - created_at)) / 60
) STORED;

-- Update existing records to use UUIDv7 for new sessions (keep existing IDs)
-- This will only affect new inserts via the default value change
ALTER TABLE auth_sessions ALTER COLUMN id SET DEFAULT generate_uuid_v7();

-- Optimize existing indexes for PostgreSQL 18 skip scan capabilities
-- Drop old indexes that don't support skip scan efficiently
DROP INDEX IF EXISTS idx_auth_sessions_user_active;

-- Create optimized multicolumn indexes for skip scan
-- This allows queries to skip missing prefix conditions efficiently
CREATE INDEX IF NOT EXISTS idx_auth_sessions_skip_scan_user_status 
ON auth_sessions(user_id, session_status, expires_at);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_skip_scan_status_user 
ON auth_sessions(session_status, user_id, created_at);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_skip_scan_active_expires 
ON auth_sessions(is_active, expires_at, user_id);

-- Create index on virtual generated columns for efficient queries
CREATE INDEX IF NOT EXISTS idx_auth_sessions_is_expired 
ON auth_sessions(is_expired) WHERE is_expired = true;

CREATE INDEX IF NOT EXISTS idx_auth_sessions_session_status 
ON auth_sessions(session_status);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_duration 
ON auth_sessions(session_duration_minutes) 
WHERE session_duration_minutes > 0;

-- Add comments for new columns
COMMENT ON COLUMN auth_sessions.is_expired IS 'Virtual column: true if session has expired';
COMMENT ON COLUMN auth_sessions.session_status IS 'Virtual column: current session status (active, inactive, expired, expiring_soon)';
COMMENT ON COLUMN auth_sessions.session_duration_minutes IS 'Virtual column: session duration in minutes';

-- Create function to demonstrate skip scan optimization usage
CREATE OR REPLACE FUNCTION get_user_sessions_with_skip_scan(
    p_user_id UUID DEFAULT NULL,
    p_status VARCHAR(20) DEFAULT NULL,
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    id UUID,
    session_id VARCHAR(64),
    user_id UUID,
    session_status VARCHAR(20),
    is_expired BOOLEAN,
    expires_at TIMESTAMP,
    created_at TIMESTAMP
) AS $
BEGIN
    -- This query can leverage skip scan optimization
    -- Even when p_user_id is NULL, PostgreSQL 18 can still use the index efficiently
    RETURN QUERY
    SELECT 
        s.id,
        s.session_id,
        s.user_id,
        s.session_status,
        s.is_expired,
        s.expires_at,
        s.created_at
    FROM auth_sessions s
    WHERE 
        (p_user_id IS NULL OR s.user_id = p_user_id)
        AND (p_status IS NULL OR s.session_status = p_status)
    ORDER BY s.created_at DESC
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Add function comment
COMMENT ON FUNCTION get_user_sessions_with_skip_scan IS 'Demonstrates PostgreSQL 18 skip scan optimization for session queries';