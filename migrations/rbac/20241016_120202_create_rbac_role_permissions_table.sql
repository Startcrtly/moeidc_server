-- RBAC Context: Create role permissions association table
-- Migration: 20241016_120202_create_rbac_role_permissions_table
-- Description: Create rbac_role_permissions table for role-permission associations

-- Create rbac_role_permissions table
CREATE TABLE IF NOT EXISTS rbac_role_permissions (
    role_id UUID NOT NULL REFERENCES rbac_roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES rbac_permissions(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT NOW(),
    PRIMARY KEY (role_id, permission_id)
);

-- Create indexes for rbac_role_permissions (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_rbac_role_permissions_role_id ON rbac_role_permissions(role_id);
-- 优化索引顺序以支持跳跃扫描: permission_id, role_id (允许只通过permission_id查询)
CREATE INDEX IF NOT EXISTS idx_rbac_role_permissions_permission_id ON rbac_role_permissions(permission_id, role_id);
CREATE INDEX IF NOT EXISTS idx_rbac_role_permissions_created_at ON rbac_role_permissions(created_at);

-- Add comments
COMMENT ON TABLE rbac_role_permissions IS 'Association table between roles and permissions';
COMMENT ON COLUMN rbac_role_permissions.role_id IS 'Reference to rbac_roles table';
COMMENT ON COLUMN rbac_role_permissions.permission_id IS 'Reference to rbac_permissions table';
COMMENT ON COLUMN rbac_role_permissions.created_at IS 'When the association was created';