-- Identity Verification Context: Create identity verifications table
-- Migration: 20241018_130000_create_identity_verifications_table
-- Description: Create identity_verifications table for user identity verification management

-- Create identity_verifications table
CREATE TABLE IF NOT EXISTS identity_verifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE,
    status INTEGER NOT NULL DEFAULT 0, -- 0: pending, 1: verified, 2: rejected, 3: expired
    submitted_at TIMESTAMP NOT NULL DEFAULT NOW(),
    verified_at TIMESTAMP,
    rejected_at TIMESTAMP,
    rejection_reason TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    version INTEGER DEFAULT 1
);

-- Create indexes for identity_verifications (优化为支持PostgreSQL 18跳跃扫描)
CREATE UNIQUE INDEX IF NOT EXISTS idx_identity_verifications_user_id ON identity_verifications(user_id);
-- 支持跳跃扫描的复合索引: status, submitted_at (允许只通过submitted_at查询)
CREATE INDEX IF NOT EXISTS idx_identity_verifications_status_submitted ON identity_verifications(status, submitted_at);
-- 部分索引优化 - 只为待审核状态创建索引
CREATE INDEX IF NOT EXISTS idx_identity_verifications_pending ON identity_verifications(user_id) WHERE status = 0;
-- 部分索引优化 - 只为已验证状态创建索引
CREATE INDEX IF NOT EXISTS idx_identity_verifications_verified ON identity_verifications(user_id, verified_at) WHERE status = 1;
CREATE INDEX IF NOT EXISTS idx_identity_verifications_created_at ON identity_verifications(created_at);
CREATE INDEX IF NOT EXISTS idx_identity_verifications_updated_at ON identity_verifications(updated_at);

-- Add constraints
ALTER TABLE identity_verifications ADD CONSTRAINT chk_identity_verifications_status_valid 
    CHECK (status IN (0, 1, 2, 3));
ALTER TABLE identity_verifications ADD CONSTRAINT chk_identity_verifications_verified_at_status 
    CHECK ((status = 1 AND verified_at IS NOT NULL) OR (status != 1 AND verified_at IS NULL));
ALTER TABLE identity_verifications ADD CONSTRAINT chk_identity_verifications_rejected_at_status 
    CHECK ((status = 2 AND rejected_at IS NOT NULL) OR (status != 2 AND rejected_at IS NULL));
ALTER TABLE identity_verifications ADD CONSTRAINT chk_identity_verifications_rejection_reason 
    CHECK ((status = 2 AND rejection_reason IS NOT NULL AND length(rejection_reason) > 0) OR (status != 2));
ALTER TABLE identity_verifications ADD CONSTRAINT chk_identity_verifications_version_positive 
    CHECK (version > 0);

-- Add comments
COMMENT ON TABLE identity_verifications IS 'Identity verification records for users';
COMMENT ON COLUMN identity_verifications.user_id IS 'Reference to user ID (unique per user)';
COMMENT ON COLUMN identity_verifications.status IS 'Verification status: 0=pending, 1=verified, 2=rejected, 3=expired';
COMMENT ON COLUMN identity_verifications.submitted_at IS 'When the verification was first submitted';
COMMENT ON COLUMN identity_verifications.verified_at IS 'When the verification was approved (only for verified status)';
COMMENT ON COLUMN identity_verifications.rejected_at IS 'When the verification was rejected (only for rejected status)';
COMMENT ON COLUMN identity_verifications.rejection_reason IS 'Reason for rejection (required for rejected status)';
COMMENT ON COLUMN identity_verifications.version IS 'Optimistic locking version number';

-- Create trigger for updated_at
CREATE TRIGGER trigger_identity_verifications_updated_at
    BEFORE UPDATE ON identity_verifications
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Create function to automatically expire old pending verifications
CREATE OR REPLACE FUNCTION expire_old_identity_verifications()
RETURNS void AS $$
BEGIN
    UPDATE identity_verifications 
    SET status = 3, updated_at = NOW()
    WHERE status = 0 
      AND submitted_at < NOW() - INTERVAL '30 days';
END;
$$ LANGUAGE plpgsql;

-- Create function to check if user is verified (for fast status checks)
CREATE OR REPLACE FUNCTION is_user_verified(p_user_id UUID)
RETURNS BOOLEAN AS $$
DECLARE
    verification_status INTEGER;
BEGIN
    SELECT status INTO verification_status
    FROM identity_verifications
    WHERE user_id = p_user_id;
    
    RETURN COALESCE(verification_status = 1, false);
END;
$$ LANGUAGE plpgsql;