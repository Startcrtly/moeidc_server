-- RBAC Context: Create roles table
-- Migration: 20241016_120200_create_rbac_roles_table
-- Description: Create rbac_roles table for role management

-- Create rbac_roles table
CREATE TABLE IF NOT EXISTS rbac_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) UNIQUE NOT NULL,
    description TEXT,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    version INTEGER DEFAULT 1
);

-- Create indexes for rbac_roles
CREATE UNIQUE INDEX IF NOT EXISTS idx_rbac_roles_name ON rbac_roles(name);
CREATE INDEX IF NOT EXISTS idx_rbac_roles_is_active ON rbac_roles(is_active);
CREATE INDEX IF NOT EXISTS idx_rbac_roles_created_at ON rbac_roles(created_at);

-- Add constraints
ALTER TABLE rbac_roles ADD CONSTRAINT chk_rbac_roles_name_length CHECK (length(name) >= 2);
ALTER TABLE rbac_roles ADD CONSTRAINT chk_rbac_roles_version_positive CHECK (version > 0);

-- Add comments
COMMENT ON TABLE rbac_roles IS 'Roles for role-based access control';
COMMENT ON COLUMN rbac_roles.name IS 'Unique role name';
COMMENT ON COLUMN rbac_roles.description IS 'Role description';
COMMENT ON COLUMN rbac_roles.is_active IS 'Whether the role is active';
COMMENT ON COLUMN rbac_roles.version IS 'Optimistic locking version number';

-- Create trigger for updated_at
CREATE TRIGGER trigger_rbac_roles_updated_at
    BEFORE UPDATE ON rbac_roles
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();