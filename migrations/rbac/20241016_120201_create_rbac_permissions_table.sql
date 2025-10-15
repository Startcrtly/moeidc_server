-- RBAC Context: Create permissions table
-- Migration: 20241016_120201_create_rbac_permissions_table
-- Description: Create rbac_permissions table for permission management

-- Create rbac_permissions table
CREATE TABLE IF NOT EXISTS rbac_permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(100) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    resource VARCHAR(50) NOT NULL,
    action VARCHAR(50) NOT NULL,
    description TEXT,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for rbac_permissions
CREATE UNIQUE INDEX IF NOT EXISTS idx_rbac_permissions_code ON rbac_permissions(code);
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_resource ON rbac_permissions(resource);
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_action ON rbac_permissions(action);
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_resource_action ON rbac_permissions(resource, action);
CREATE INDEX IF NOT EXISTS idx_rbac_permissions_name ON rbac_permissions(name);

-- Add constraints
ALTER TABLE rbac_permissions ADD CONSTRAINT chk_rbac_permissions_code_format CHECK (code ~* '^[a-z0-9_]+:[a-z0-9_]+$');
ALTER TABLE rbac_permissions ADD CONSTRAINT chk_rbac_permissions_name_length CHECK (length(name) >= 2);
ALTER TABLE rbac_permissions ADD CONSTRAINT chk_rbac_permissions_resource_length CHECK (length(resource) >= 2);
ALTER TABLE rbac_permissions ADD CONSTRAINT chk_rbac_permissions_action_length CHECK (length(action) >= 2);

-- Add comments
COMMENT ON TABLE rbac_permissions IS 'Permissions for role-based access control';
COMMENT ON COLUMN rbac_permissions.code IS 'Unique permission code in format resource:action';
COMMENT ON COLUMN rbac_permissions.name IS 'Human-readable permission name';
COMMENT ON COLUMN rbac_permissions.resource IS 'Resource type this permission applies to';
COMMENT ON COLUMN rbac_permissions.action IS 'Action that can be performed on the resource';
COMMENT ON COLUMN rbac_permissions.description IS 'Detailed permission description';