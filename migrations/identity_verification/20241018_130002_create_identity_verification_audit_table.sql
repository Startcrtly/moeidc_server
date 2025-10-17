-- Identity Verification Context: Create identity verification audit table
-- Migration: 20241018_130002_create_identity_verification_audit_table
-- Description: Create identity_verification_audit table for audit logging

-- Create identity_verification_audit table
CREATE TABLE IF NOT EXISTS identity_verification_audit (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    verification_id UUID NOT NULL REFERENCES identity_verifications(id) ON DELETE CASCADE,
    action VARCHAR(50) NOT NULL,
    actor_id UUID NOT NULL,
    actor_type VARCHAR(20) NOT NULL, -- 'user', 'admin', 'system'
    details JSONB,
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for identity_verification_audit (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_verification_id ON identity_verification_audit(verification_id);
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_actor_id ON identity_verification_audit(actor_id);
-- 支持跳跃扫描的复合索引: action, created_at (允许只通过created_at查询)
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_action_created ON identity_verification_audit(action, created_at);
-- 支持跳跃扫描的复合索引: actor_type, created_at (允许只通过created_at查询)
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_actor_type_created ON identity_verification_audit(actor_type, created_at);
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_created_at ON identity_verification_audit(created_at);
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_ip_address ON identity_verification_audit(ip_address);

-- Create GIN index for JSONB details column for efficient JSON queries
CREATE INDEX IF NOT EXISTS idx_identity_verification_audit_details_gin ON identity_verification_audit USING GIN (details);

-- Add constraints
ALTER TABLE identity_verification_audit ADD CONSTRAINT chk_identity_verification_audit_action_length 
    CHECK (length(action) >= 2);
ALTER TABLE identity_verification_audit ADD CONSTRAINT chk_identity_verification_audit_actor_type_valid 
    CHECK (actor_type IN ('user', 'admin', 'system'));

-- Add comments
COMMENT ON TABLE identity_verification_audit IS 'Audit log for identity verification operations';
COMMENT ON COLUMN identity_verification_audit.verification_id IS 'Reference to identity_verifications table';
COMMENT ON COLUMN identity_verification_audit.action IS 'Action performed (e.g., submit, verify, reject, view)';
COMMENT ON COLUMN identity_verification_audit.actor_id IS 'ID of the user/admin who performed the action';
COMMENT ON COLUMN identity_verification_audit.actor_type IS 'Type of actor: user, admin, or system';
COMMENT ON COLUMN identity_verification_audit.details IS 'Additional details about the action in JSON format';
COMMENT ON COLUMN identity_verification_audit.ip_address IS 'IP address from which the action was performed';
COMMENT ON COLUMN identity_verification_audit.user_agent IS 'User agent string of the client';

-- Create function to log audit events
CREATE OR REPLACE FUNCTION log_identity_verification_audit(
    p_verification_id UUID,
    p_action VARCHAR(50),
    p_actor_id UUID,
    p_actor_type VARCHAR(20),
    p_details JSONB DEFAULT NULL,
    p_ip_address INET DEFAULT NULL,
    p_user_agent TEXT DEFAULT NULL
)
RETURNS UUID AS $$
DECLARE
    audit_id UUID;
BEGIN
    INSERT INTO identity_verification_audit (
        verification_id,
        action,
        actor_id,
        actor_type,
        details,
        ip_address,
        user_agent
    ) VALUES (
        p_verification_id,
        p_action,
        p_actor_id,
        p_actor_type,
        p_details,
        p_ip_address,
        p_user_agent
    ) RETURNING id INTO audit_id;
    
    RETURN audit_id;
END;
$$ LANGUAGE plpgsql;

-- Create function to get audit trail for a verification
CREATE OR REPLACE FUNCTION get_verification_audit_trail(p_verification_id UUID)
RETURNS TABLE(
    id UUID,
    action VARCHAR(50),
    actor_id UUID,
    actor_type VARCHAR(20),
    details JSONB,
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMP
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        a.id,
        a.action,
        a.actor_id,
        a.actor_type,
        a.details,
        a.ip_address,
        a.user_agent,
        a.created_at
    FROM identity_verification_audit a
    WHERE a.verification_id = p_verification_id
    ORDER BY a.created_at DESC;
END;
$$ LANGUAGE plpgsql;