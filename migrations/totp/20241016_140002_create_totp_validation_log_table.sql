-- TOTP Context: Create TOTP validation log table
-- Migration: 20241016_140002_create_totp_validation_log_table
-- Description: Create totp_validation_log table for audit logging of TOTP validations

-- Create validation_type enum
DO $$ BEGIN
    CREATE TYPE totp_validation_type AS ENUM ('totp_code', 'recovery_code');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

-- Create totp_validation_log table
CREATE TABLE IF NOT EXISTS totp_validation_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(255) NOT NULL,
    validation_type totp_validation_type NOT NULL,
    success BOOLEAN NOT NULL,
    client_ip VARCHAR(45),
    user_agent TEXT,
    error_reason VARCHAR(255),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for totp_validation_log
CREATE INDEX IF NOT EXISTS idx_validation_log_user_id ON totp_validation_log(user_id);
CREATE INDEX IF NOT EXISTS idx_validation_log_created_at ON totp_validation_log(created_at);
CREATE INDEX IF NOT EXISTS idx_validation_log_success ON totp_validation_log(success);
CREATE INDEX IF NOT EXISTS idx_validation_log_type ON totp_validation_log(validation_type);
CREATE INDEX IF NOT EXISTS idx_validation_log_user_success ON totp_validation_log(user_id, success, created_at);

-- Add comments
COMMENT ON TABLE totp_validation_log IS 'Audit log for TOTP validation attempts';
COMMENT ON COLUMN totp_validation_log.user_id IS 'User ID who attempted validation';
COMMENT ON COLUMN totp_validation_log.validation_type IS 'Type of validation: totp_code or recovery_code';
COMMENT ON COLUMN totp_validation_log.success IS 'Whether the validation was successful';
COMMENT ON COLUMN totp_validation_log.client_ip IS 'Client IP address';
COMMENT ON COLUMN totp_validation_log.user_agent IS 'Client user agent string';
COMMENT ON COLUMN totp_validation_log.error_reason IS 'Reason for validation failure';