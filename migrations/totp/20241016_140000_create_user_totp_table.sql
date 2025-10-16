-- TOTP Context: Create user TOTP configuration table
-- Migration: 20241016_140000_create_user_totp_table
-- Description: Create user_totp table for TOTP configuration management

-- Create user_totp table
CREATE TABLE IF NOT EXISTS user_totp (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(255) NOT NULL UNIQUE,
    secret_key_encrypted TEXT NOT NULL,
    enabled BOOLEAN DEFAULT FALSE,
    backup_codes_count INTEGER DEFAULT 0,
    last_used_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for user_totp
CREATE INDEX IF NOT EXISTS idx_user_totp_user_id ON user_totp(user_id);
CREATE INDEX IF NOT EXISTS idx_user_totp_enabled ON user_totp(enabled);
CREATE INDEX IF NOT EXISTS idx_user_totp_last_used ON user_totp(last_used_at);

-- Add comments
COMMENT ON TABLE user_totp IS 'TOTP configuration for users';
COMMENT ON COLUMN user_totp.user_id IS 'Unique user identifier';
COMMENT ON COLUMN user_totp.secret_key_encrypted IS 'Encrypted TOTP secret key';
COMMENT ON COLUMN user_totp.enabled IS 'Whether TOTP is enabled for the user';
COMMENT ON COLUMN user_totp.backup_codes_count IS 'Number of remaining backup codes';
COMMENT ON COLUMN user_totp.last_used_at IS 'Last time TOTP was used for authentication';