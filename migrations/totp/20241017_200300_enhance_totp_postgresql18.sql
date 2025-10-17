-- TOTP Context: Enhance TOTP with PostgreSQL 18 features
-- Migration: 20241017_200300_enhance_totp_postgresql18
-- Description: Upgrade TOTP with SHA256crypt encryption, virtual columns, and optimized indexing

-- Create enhanced encryption functions using SHA256crypt for PostgreSQL 18
CREATE OR REPLACE FUNCTION encrypt_totp_secret_sha256(secret TEXT, user_salt TEXT)
RETURNS TEXT AS $
BEGIN
    -- Try to use SHA256crypt if available (PostgreSQL 18+)
    BEGIN
        -- Use SHA256crypt with user-specific salt for enhanced security
        RETURN crypt(secret, gen_salt('sha256') || user_salt);
    EXCEPTION
        WHEN undefined_function THEN
            -- Fallback to bcrypt for older PostgreSQL versions
            RETURN crypt(secret, gen_salt('bf', 12));
    END;
END;
$ LANGUAGE plpgsql;

-- Create decryption verification function
CREATE OR REPLACE FUNCTION verify_totp_secret_sha256(secret TEXT, encrypted_secret TEXT)
RETURNS BOOLEAN AS $
BEGIN
    RETURN crypt(secret, encrypted_secret) = encrypted_secret;
END;
$ LANGUAGE plpgsql;

-- Add virtual generated columns for TOTP status calculations
ALTER TABLE user_totp 
ADD COLUMN IF NOT EXISTS totp_status VARCHAR(30) 
GENERATED ALWAYS AS (
    CASE 
        WHEN NOT enabled THEN 'disabled'
        WHEN backup_codes_count = 0 THEN 'no_backup_codes'
        WHEN last_used_at IS NULL THEN 'never_used'
        WHEN last_used_at < NOW() - INTERVAL '90 days' THEN 'inactive'
        WHEN last_used_at < NOW() - INTERVAL '30 days' THEN 'rarely_used'
        ELSE 'active'
    END
) STORED;

ALTER TABLE user_totp 
ADD COLUMN IF NOT EXISTS security_score INTEGER 
GENERATED ALWAYS AS (
    CASE 
        WHEN NOT enabled THEN 0
        WHEN backup_codes_count = 0 THEN 30
        WHEN last_used_at IS NULL THEN 50
        WHEN last_used_at < NOW() - INTERVAL '90 days' THEN 60
        WHEN backup_codes_count < 5 THEN 80
        ELSE 100
    END
) STORED;

ALTER TABLE user_totp 
ADD COLUMN IF NOT EXISTS days_since_last_use INTEGER 
GENERATED ALWAYS AS (
    CASE 
        WHEN last_used_at IS NULL THEN NULL
        ELSE EXTRACT(DAYS FROM (NOW() - last_used_at))::INTEGER
    END
) STORED;

-- Add virtual generated columns for validation log analysis
ALTER TABLE totp_validation_log 
ADD COLUMN IF NOT EXISTS validation_result VARCHAR(20) 
GENERATED ALWAYS AS (
    CASE 
        WHEN success THEN 'success'
        WHEN error_reason IS NOT NULL THEN 'failed_with_reason'
        ELSE 'failed_unknown'
    END
) STORED;

ALTER TABLE totp_validation_log 
ADD COLUMN IF NOT EXISTS risk_score INTEGER 
GENERATED ALWAYS AS (
    CASE 
        WHEN success THEN 0
        WHEN validation_type = 'recovery_code' THEN 30
        WHEN error_reason LIKE '%brute%' OR error_reason LIKE '%rate%' THEN 80
        WHEN error_reason LIKE '%invalid%' THEN 20
        ELSE 40
    END
) STORED;

-- Optimize existing indexes for PostgreSQL 18 skip scan capabilities
-- Drop old indexes that don't support skip scan efficiently
DROP INDEX IF EXISTS idx_validation_log_user_success;

-- Create skip scan optimized indexes for TOTP queries
CREATE INDEX IF NOT EXISTS idx_user_totp_skip_scan_status_enabled 
ON user_totp(totp_status, enabled, last_used_at);

CREATE INDEX IF NOT EXISTS idx_user_totp_skip_scan_enabled_security 
ON user_totp(enabled, security_score, backup_codes_count);

CREATE INDEX IF NOT EXISTS idx_user_totp_skip_scan_user_status 
ON user_totp(user_id, totp_status, created_at);

-- Create skip scan optimized indexes for validation log
CREATE INDEX IF NOT EXISTS idx_validation_log_skip_scan_user_result 
ON totp_validation_log(user_id, validation_result, created_at);

CREATE INDEX IF NOT EXISTS idx_validation_log_skip_scan_type_success 
ON totp_validation_log(validation_type, success, risk_score);

CREATE INDEX IF NOT EXISTS idx_validation_log_skip_scan_result_risk 
ON totp_validation_log(validation_result, risk_score, created_at);

-- Create indexes on virtual generated columns
CREATE INDEX IF NOT EXISTS idx_user_totp_totp_status 
ON user_totp(totp_status);

CREATE INDEX IF NOT EXISTS idx_user_totp_security_score 
ON user_totp(security_score) WHERE security_score < 100;

CREATE INDEX IF NOT EXISTS idx_user_totp_days_since_use 
ON user_totp(days_since_last_use) 
WHERE days_since_last_use IS NOT NULL AND days_since_last_use > 30;

CREATE INDEX IF NOT EXISTS idx_validation_log_validation_result 
ON totp_validation_log(validation_result);

CREATE INDEX IF NOT EXISTS idx_validation_log_risk_score 
ON totp_validation_log(risk_score) WHERE risk_score > 50;

-- Create time-based partitioning index for validation log (PostgreSQL 18 optimization)
CREATE INDEX IF NOT EXISTS idx_validation_log_created_at_partition 
ON totp_validation_log(created_at, user_id) 
WHERE created_at >= NOW() - INTERVAL '1 year';

-- Add comments for new columns
COMMENT ON COLUMN user_totp.totp_status IS 'Virtual column: current TOTP status based on usage and configuration';
COMMENT ON COLUMN user_totp.security_score IS 'Virtual column: TOTP security score (0-100)';
COMMENT ON COLUMN user_totp.days_since_last_use IS 'Virtual column: days since TOTP was last used';
COMMENT ON COLUMN totp_validation_log.validation_result IS 'Virtual column: categorized validation result';
COMMENT ON COLUMN totp_validation_log.risk_score IS 'Virtual column: risk score for validation attempt (0-100)';

-- Create function for TOTP security analysis using skip scan
CREATE OR REPLACE FUNCTION analyze_totp_security_with_skip_scan(
    p_user_id VARCHAR(255) DEFAULT NULL,
    p_min_security_score INTEGER DEFAULT 0,
    p_status VARCHAR(30) DEFAULT NULL,
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    user_id VARCHAR(255),
    totp_status VARCHAR(30),
    security_score INTEGER,
    enabled BOOLEAN,
    backup_codes_count INTEGER,
    days_since_last_use INTEGER,
    last_used_at TIMESTAMP,
    created_at TIMESTAMP
) AS $
BEGIN
    -- This query leverages skip scan optimization for flexible TOTP analysis
    RETURN QUERY
    SELECT 
        ut.user_id,
        ut.totp_status,
        ut.security_score,
        ut.enabled,
        ut.backup_codes_count,
        ut.days_since_last_use,
        ut.last_used_at,
        ut.created_at
    FROM user_totp ut
    WHERE 
        (p_user_id IS NULL OR ut.user_id = p_user_id)
        AND ut.security_score >= p_min_security_score
        AND (p_status IS NULL OR ut.totp_status = p_status)
    ORDER BY ut.security_score ASC, ut.created_at DESC
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Create function for validation log analysis with risk assessment
CREATE OR REPLACE FUNCTION analyze_validation_risks(
    p_user_id VARCHAR(255) DEFAULT NULL,
    p_min_risk_score INTEGER DEFAULT 50,
    p_hours_back INTEGER DEFAULT 24,
    p_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    user_id VARCHAR(255),
    validation_type totp_validation_type,
    validation_result VARCHAR(20),
    risk_score INTEGER,
    success BOOLEAN,
    client_ip VARCHAR(45),
    error_reason VARCHAR(255),
    created_at TIMESTAMP,
    attempts_in_hour BIGINT
) AS $
BEGIN
    RETURN QUERY
    SELECT 
        tvl.user_id,
        tvl.validation_type,
        tvl.validation_result,
        tvl.risk_score,
        tvl.success,
        tvl.client_ip,
        tvl.error_reason,
        tvl.created_at,
        COUNT(*) OVER (
            PARTITION BY tvl.user_id, tvl.client_ip 
            ORDER BY tvl.created_at 
            RANGE BETWEEN INTERVAL '1 hour' PRECEDING AND CURRENT ROW
        ) as attempts_in_hour
    FROM totp_validation_log tvl
    WHERE 
        tvl.created_at >= NOW() - (p_hours_back || ' hours')::INTERVAL
        AND (p_user_id IS NULL OR tvl.user_id = p_user_id)
        AND tvl.risk_score >= p_min_risk_score
    ORDER BY tvl.risk_score DESC, tvl.created_at DESC
    LIMIT p_limit;
END;
$ LANGUAGE plpgsql;

-- Create function to migrate existing TOTP secrets to SHA256crypt
CREATE OR REPLACE FUNCTION migrate_totp_secrets_to_sha256()
RETURNS INTEGER AS $
DECLARE
    totp_record RECORD;
    migrated_count INTEGER := 0;
BEGIN
    -- This function should be called manually with proper secret handling
    -- It's a placeholder for the migration process
    RAISE NOTICE 'TOTP secret migration requires careful handling of encrypted data';
    RAISE NOTICE 'Use encrypt_totp_secret_sha256() function for new TOTP secrets';
    RAISE NOTICE 'Ensure proper backup and testing before migrating existing secrets';
    RETURN 0;
END;
$ LANGUAGE plpgsql;

-- Create cleanup function for old validation logs with risk-based retention
CREATE OR REPLACE FUNCTION cleanup_validation_logs_with_risk_retention()
RETURNS INTEGER AS $
DECLARE
    deleted_count INTEGER;
BEGIN
    -- Keep high-risk logs longer (6 months), normal logs for 3 months
    DELETE FROM totp_validation_log 
    WHERE 
        (risk_score < 50 AND created_at < NOW() - INTERVAL '3 months')
        OR (risk_score >= 50 AND created_at < NOW() - INTERVAL '6 months');
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$ LANGUAGE plpgsql;

-- Add function comments
COMMENT ON FUNCTION encrypt_totp_secret_sha256 IS 'Encrypt TOTP secret using SHA256crypt (PostgreSQL 18+) or bcrypt fallback';
COMMENT ON FUNCTION verify_totp_secret_sha256 IS 'Verify TOTP secret against SHA256crypt or bcrypt encryption';
COMMENT ON FUNCTION analyze_totp_security_with_skip_scan IS 'Analyze TOTP security using PostgreSQL 18 skip scan optimization';
COMMENT ON FUNCTION analyze_validation_risks IS 'Analyze TOTP validation risks with temporal analysis';
COMMENT ON FUNCTION migrate_totp_secrets_to_sha256 IS 'Placeholder function for TOTP secret migration process';
COMMENT ON FUNCTION cleanup_validation_logs_with_risk_retention IS 'Cleanup validation logs with risk-based retention policy';