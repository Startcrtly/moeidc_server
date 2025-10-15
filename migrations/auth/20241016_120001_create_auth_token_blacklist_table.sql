-- Auth Context: Create token blacklist table
-- Migration: 20241016_120001_create_auth_token_blacklist_table
-- Description: Create auth_token_blacklist table for JWT token blacklisting

-- Create auth_token_blacklist table
CREATE TABLE IF NOT EXISTS auth_token_blacklist (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash VARCHAR(64) UNIQUE NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for auth_token_blacklist
CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_token_blacklist_token_hash ON auth_token_blacklist(token_hash);
CREATE INDEX IF NOT EXISTS idx_auth_token_blacklist_expires_at ON auth_token_blacklist(expires_at);

-- Add comments
COMMENT ON TABLE auth_token_blacklist IS 'Blacklisted JWT tokens to prevent reuse';
COMMENT ON COLUMN auth_token_blacklist.token_hash IS 'SHA-256 hash of the blacklisted token';
COMMENT ON COLUMN auth_token_blacklist.expires_at IS 'Token expiration timestamp for cleanup';

-- Create cleanup function for expired tokens
CREATE OR REPLACE FUNCTION cleanup_expired_blacklisted_tokens()
RETURNS void AS $$
BEGIN
    DELETE FROM auth_token_blacklist WHERE expires_at < NOW();
END;
$$ LANGUAGE plpgsql;

-- Create scheduled cleanup (optional, can be managed by application)
-- This would typically be handled by a cron job or application scheduler