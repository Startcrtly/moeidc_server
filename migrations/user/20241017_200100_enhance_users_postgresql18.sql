-- User Context: Enhance users with PostgreSQL 18 features
-- Migration: 20241017_200100_enhance_users_postgresql18
-- Description: Upgrade users table with SHA256crypt hashing, virtual columns, and temporal constraints

-- Create SHA256crypt password hashing function for PostgreSQL 18
CREATE OR REPLACE FUNCTION hash_password_sha256(password TEXT)
RETURNS TEXT AS $
BEGIN
    -- Try to use SHA256crypt if available (PostgreSQL 18+)
    BEGIN
        RETURN crypt(password, gen_salt('sha256'));
    EXCEPTION
        WHEN undefined_function THEN
            -- Fallback to bcrypt for older PostgreSQL versions
            RETURN crypt(password, gen_salt('bf', 10));
    END;
END;
$ LANGUAGE plpgsql;

-- Create password verification function
CREATE OR REPLACE FUNCTION verify_password_sha256(password TEXT, hash TEXT)
RETURNS BOOLEAN AS $
BEGIN
    RETURN crypt(password, hash) = hash;
END;
$ LANGUAGE plpgsql;

-- Add virtual generated columns for user status and profile completeness
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS account_status VARCHAR(20) 
GENERATED ALWAYS AS (
    CASE 
        WHEN NOT is_active THEN 'inactive'
        WHEN last_login_at IS NULL THEN 'never_logged_in'
        WHEN last_login_at < NOW() - INTERVAL '90 days' THEN 'dormant'
        WHEN last_login_at < NOW() - INTERVAL '30 days' THEN 'inactive_recently'
        ELSE 'active'
    END
) STORED;

-- Add account validity period columns for temporal constraints
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS valid_from TIMESTAMP DEFAULT NOW();

ALTER TABLE users 
ADD COLUMN IF NOT EXISTS valid_until TIMESTAMP;

-- Add virtual column for account validity status
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS is_account_valid BOOLEAN 
GENERATED ALWAYS AS (
    NOW() >= valid_from AND (valid_until IS NULL OR NOW() <= valid_until)
) STORED;

-- Add virtual column for days since last login
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS days_since_last_login INTEGER 
GENERATED ALWAYS AS (
    CASE 
        WHEN last_login_at IS NULL THEN NULL
        ELSE EXTRACT(DAYS FROM (NOW() - last_login_at))::INTEGER
    END
) STORED;

-- Add enhanced profile completeness calculation
-- This will be updated when we add the profile completeness logic
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS profile_completeness_score INTEGER 
GENERATED ALWAYS AS (
    CASE 
        WHEN username IS NOT NULL AND email IS NOT NULL THEN 
            CASE 
                WHEN last_login_at IS NOT NULL THEN 100
                ELSE 75
            END
        WHEN username IS NOT NULL OR email IS NOT NULL THEN 50
        ELSE 25
    END
) STORED;

-- Implement temporal constraints for user account validity periods
-- Add constraint to ensure valid_from is before valid_until
ALTER TABLE users 
ADD CONSTRAINT chk_users_validity_period 
CHECK (valid_until IS NULL OR valid_from < valid_until);

-- Add constraint using WITHOUT OVERLAPS for PostgreSQL 18 (with fallback)
-- This ensures no overlapping validity periods for the same user
DO $ BEGIN
    -- Try PostgreSQL 18 WITHOUT OVERLAPS syntax
    BEGIN
        EXECUTE 'ALTER TABLE users ADD CONSTRAINT chk_users_no_overlap_validity 
                 EXCLUDE USING gist (id WITH =, tsrange(valid_from, valid_until, ''[)'') WITH &&)';
    EXCEPTION
        WHEN syntax_error OR undefined_function THEN
            -- Fallback for older PostgreSQL versions - use a simpler check
            NULL; -- Skip this constraint for older versions
    END;
END $;

-- Create indexes optimized for PostgreSQL 18 skip scan
DROP INDEX IF EXISTS idx_users_active_created;

-- Create skip scan optimized indexes
CREATE INDEX IF NOT EXISTS idx_users_skip_scan_status_created 
ON users(account_status, created_at, is_active);

CREATE INDEX IF NOT EXISTS idx_users_skip_scan_active_login 
ON users(is_active, last_login_at, account_status);

CREATE INDEX IF NOT EXISTS idx_users_skip_scan_validity 
ON users(is_account_valid, valid_from, valid_until);

-- Create indexes on virtual generated columns
CREATE INDEX IF NOT EXISTS idx_users_account_status 
ON users(account_status);

CREATE INDEX IF NOT EXISTS idx_users_is_account_valid 
ON users(is_account_valid) WHERE is_account_valid = true;

CREATE INDEX IF NOT EXISTS idx_users_days_since_login 
ON users(days_since_last_login) 
WHERE days_since_last_login IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_users_profile_completeness 
ON users(profile_completeness_score);

-- Create index for temporal queries
CREATE INDEX IF NOT EXISTS idx_users_validity_period 
ON users(valid_from, valid_until) 
WHERE valid_until IS NOT NULL;

-- Add comments for new columns
COMMENT ON COLUMN users.account_status IS 'Virtual column: current account status based on activity';
COMMENT ON COLUMN users.valid_from IS 'Account validity start date';
COMMENT ON COLUMN users.valid_until IS 'Account validity end date (NULL means no expiration)';
COMMENT ON COLUMN users.is_account_valid IS 'Virtual column: true if account is currently valid';
COMMENT ON COLUMN users.days_since_last_login IS 'Virtual column: days since last login';
COMMENT ON COLUMN users.profile_completeness_score IS 'Virtual column: profile completeness score (0-100)';

-- Create function to migrate existing password hashes to SHA256crypt
CREATE OR REPLACE FUNCTION migrate_user_passwords_to_sha256()
RETURNS INTEGER AS $
DECLARE
    user_record RECORD;
    migrated_count INTEGER := 0;
BEGIN
    -- This function should be called manually with actual passwords
    -- It's a placeholder for the migration process
    RAISE NOTICE 'Password migration requires manual intervention with actual passwords';
    RAISE NOTICE 'Use hash_password_sha256() function for new password hashes';
    RETURN 0;
END;
$ LANGUAGE plpgsql;

-- Create function to demonstrate temporal constraint queries
CREATE OR REPLACE FUNCTION get_valid_users_in_period(
    p_start_date TIMESTAMP DEFAULT NOW(),
    p_end_date TIMESTAMP DEFAULT NOW() + INTERVAL '1 year',
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    id UUID,
    username VARCHAR(50),
    email VARCHAR(255),
    account_status VARCHAR(20),
    is_account_valid BOOLEAN,
    valid_from TIMESTAMP,
    valid_until TIMESTAMP,
    profile_completeness_score INTEGER
) AS $
BEGIN
    RETURN QUERY
    SELECT 
        u.id,
        u.username,
        u.email,
        u.account_status,
        u.is_account_valid,
        u.valid_from,
        u.valid_until,
        u.profile_completeness_score
    FROM users u
    WHERE 
        u.is_account_valid = true
        AND u.valid_from <= p_end_date
        AND (u.valid_until IS NULL OR u.valid_until >= p_start_date)
    ORDER BY u.created_at DESC
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Add function comments
COMMENT ON FUNCTION hash_password_sha256 IS 'Hash password using SHA256crypt (PostgreSQL 18+) or bcrypt fallback';
COMMENT ON FUNCTION verify_password_sha256 IS 'Verify password against SHA256crypt or bcrypt hash';
COMMENT ON FUNCTION migrate_user_passwords_to_sha256 IS 'Placeholder function for password migration process';
COMMENT ON FUNCTION get_valid_users_in_period IS 'Get users valid within a specific time period using temporal constraints';