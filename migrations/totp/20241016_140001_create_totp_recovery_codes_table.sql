-- TOTP Context: Create TOTP recovery codes table
-- Migration: 20241016_140001_create_totp_recovery_codes_table
-- Description: Create totp_recovery_codes table for backup authentication codes

-- Create totp_recovery_codes table
CREATE TABLE IF NOT EXISTS totp_recovery_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(255) NOT NULL,
    code_hash VARCHAR(255) NOT NULL,
    used BOOLEAN DEFAULT FALSE,
    used_at TIMESTAMP NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for totp_recovery_codes
CREATE INDEX IF NOT EXISTS idx_recovery_codes_user_id ON totp_recovery_codes(user_id);
CREATE INDEX IF NOT EXISTS idx_recovery_codes_hash ON totp_recovery_codes(code_hash);
CREATE INDEX IF NOT EXISTS idx_recovery_codes_used ON totp_recovery_codes(used);
CREATE INDEX IF NOT EXISTS idx_recovery_codes_user_unused ON totp_recovery_codes(user_id, used);

-- Add foreign key constraint
ALTER TABLE totp_recovery_codes 
ADD CONSTRAINT fk_recovery_codes_user_totp 
FOREIGN KEY (user_id) REFERENCES user_totp(user_id) ON DELETE CASCADE;

-- Add comments
COMMENT ON TABLE totp_recovery_codes IS 'Recovery codes for TOTP backup authentication';
COMMENT ON COLUMN totp_recovery_codes.user_id IS 'Reference to user ID in user_totp table';
COMMENT ON COLUMN totp_recovery_codes.code_hash IS 'Hashed recovery code';
COMMENT ON COLUMN totp_recovery_codes.used IS 'Whether the recovery code has been used';
COMMENT ON COLUMN totp_recovery_codes.used_at IS 'Timestamp when the code was used';