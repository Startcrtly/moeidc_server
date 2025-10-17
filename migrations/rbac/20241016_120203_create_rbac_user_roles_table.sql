-- RBAC Context: Create user roles association table
-- Migration: 20241016_120203_create_rbac_user_roles_table
-- Description: Create rbac_user_roles table for user-role associations

-- Create rbac_user_roles table
CREATE TABLE IF NOT EXISTS rbac_user_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    role_id UUID NOT NULL REFERENCES rbac_roles(id) ON DELETE CASCADE,
    assigned_by UUID NOT NULL,
    assigned_at TIMESTAMP DEFAULT NOW(),
    expires_at TIMESTAMP,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    UNIQUE(user_id, role_id)
);

-- Create indexes for rbac_user_roles (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_user_id ON rbac_user_roles(user_id);
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_role_id ON rbac_user_roles(role_id);
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_assigned_by ON rbac_user_roles(assigned_by);
-- 优化多列索引顺序以支持跳跃扫描: user_id, expires_at, role_id (允许跳过role_id)
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_user_active ON rbac_user_roles(user_id, expires_at, is_active);
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_role_active ON rbac_user_roles(role_id, expires_at, is_active);
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_expires_at ON rbac_user_roles(expires_at);
CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_assigned_at ON rbac_user_roles(assigned_at);

-- Add constraints
ALTER TABLE rbac_user_roles ADD CONSTRAINT chk_rbac_user_roles_expires_at_future CHECK (expires_at IS NULL OR expires_at > assigned_at);

-- Add comments
COMMENT ON TABLE rbac_user_roles IS 'Association table between users and roles';
COMMENT ON COLUMN rbac_user_roles.user_id IS 'Reference to user ID';
COMMENT ON COLUMN rbac_user_roles.role_id IS 'Reference to rbac_roles table';
COMMENT ON COLUMN rbac_user_roles.assigned_by IS 'User ID who assigned this role';
COMMENT ON COLUMN rbac_user_roles.assigned_at IS 'When the role was assigned';
COMMENT ON COLUMN rbac_user_roles.expires_at IS 'When the role assignment expires (NULL for permanent)';
COMMENT ON COLUMN rbac_user_roles.is_active IS 'Whether the role assignment is currently active';

-- Create function to automatically deactivate expired roles
CREATE OR REPLACE FUNCTION deactivate_expired_user_roles()
RETURNS void AS $$
BEGIN
    UPDATE rbac_user_roles 
    SET is_active = false 
    WHERE expires_at IS NOT NULL 
      AND expires_at < NOW() 
      AND is_active = true;
END;
$$ LANGUAGE plpgsql;