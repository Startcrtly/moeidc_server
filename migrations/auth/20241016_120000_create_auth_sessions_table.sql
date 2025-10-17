-- Auth Context: Create sessions table
-- Migration: 20241016_120000_create_auth_sessions_table
-- Description: Create auth_sessions table for session management

-- Create auth_sessions table
CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id VARCHAR(64) UNIQUE NOT NULL,
    user_id UUID NOT NULL,
    jwt_token TEXT NOT NULL,
    refresh_token VARCHAR(255),
    expires_at TIMESTAMP NOT NULL,
    is_active BOOLEAN DEFAULT true,
    client_info JSONB,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for auth_sessions (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_auth_sessions_session_id ON auth_sessions(session_id);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_id ON auth_sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires_at ON auth_sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_is_active ON auth_sessions(is_active);
-- 优化多列索引顺序以支持跳跃扫描: user_id, expires_at, is_active
CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_active ON auth_sessions(user_id, expires_at, is_active);

-- Add comments
COMMENT ON TABLE auth_sessions IS 'Authentication sessions for user login management';
COMMENT ON COLUMN auth_sessions.session_id IS 'Unique session identifier';
COMMENT ON COLUMN auth_sessions.user_id IS 'Reference to user ID';
COMMENT ON COLUMN auth_sessions.jwt_token IS 'JWT access token';
COMMENT ON COLUMN auth_sessions.refresh_token IS 'Refresh token for session renewal';
COMMENT ON COLUMN auth_sessions.expires_at IS 'Session expiration timestamp';
COMMENT ON COLUMN auth_sessions.is_active IS 'Whether the session is currently active';
COMMENT ON COLUMN auth_sessions.client_info IS 'Client information (browser, IP, etc.)';