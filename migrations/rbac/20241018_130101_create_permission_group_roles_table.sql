-- RBAC Context: Create permission group roles association table
-- Migration: 20241018_130101_create_permission_group_roles_table
-- Description: Create permission_group_roles table for associating roles with permission groups

-- Create permission_group_roles table
CREATE TABLE IF NOT EXISTS permission_group_roles (
    permission_group_id UUID NOT NULL REFERENCES permission_groups(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES rbac_roles(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT NOW(),
    PRIMARY KEY (permission_group_id, role_id)
);

-- Create indexes for permission_group_roles (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_permission_group_roles_group_id ON permission_group_roles(permission_group_id);
-- 优化索引顺序以支持跳跃扫描: role_id, permission_group_id (允许只通过role_id查询)
CREATE INDEX IF NOT EXISTS idx_permission_group_roles_role_id ON permission_group_roles(role_id, permission_group_id);
CREATE INDEX IF NOT EXISTS idx_permission_group_roles_created_at ON permission_group_roles(created_at);

-- Add comments
COMMENT ON TABLE permission_group_roles IS 'Association table between permission groups and roles';
COMMENT ON COLUMN permission_group_roles.permission_group_id IS 'Reference to permission_groups table';
COMMENT ON COLUMN permission_group_roles.role_id IS 'Reference to rbac_roles table';
COMMENT ON COLUMN permission_group_roles.created_at IS 'When the association was created';

-- Create function to add role to permission group
CREATE OR REPLACE FUNCTION add_role_to_permission_group(p_group_id UUID, p_role_id UUID)
RETURNS BOOLEAN AS $$
BEGIN
    -- Check if group exists and is active
    IF NOT EXISTS (SELECT 1 FROM permission_groups WHERE id = p_group_id AND is_active = true) THEN
        RAISE EXCEPTION 'Permission group not found or inactive: %', p_group_id;
    END IF;
    
    -- Check if role exists and is active
    IF NOT EXISTS (SELECT 1 FROM rbac_roles WHERE id = p_role_id AND is_active = true) THEN
        RAISE EXCEPTION 'Role not found or inactive: %', p_role_id;
    END IF;
    
    -- Insert the association (ON CONFLICT DO NOTHING to handle duplicates)
    INSERT INTO permission_group_roles (permission_group_id, role_id)
    VALUES (p_group_id, p_role_id)
    ON CONFLICT (permission_group_id, role_id) DO NOTHING;
    
    RETURN TRUE;
EXCEPTION
    WHEN OTHERS THEN
        RETURN FALSE;
END;
$$ LANGUAGE plpgsql;

-- Create function to remove role from permission group
CREATE OR REPLACE FUNCTION remove_role_from_permission_group(p_group_id UUID, p_role_id UUID)
RETURNS BOOLEAN AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM permission_group_roles
    WHERE permission_group_id = p_group_id AND role_id = p_role_id;
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count > 0;
END;
$$ LANGUAGE plpgsql;

-- Create function to get all roles in a permission group (including inherited from parent groups)
CREATE OR REPLACE FUNCTION get_permission_group_all_roles(p_group_id UUID)
RETURNS TABLE(role_id UUID, role_name VARCHAR(100), source_group_id UUID, source_group_name VARCHAR(100)) AS $$
BEGIN
    RETURN QUERY
    WITH RECURSIVE group_hierarchy AS (
        -- Base case: the group itself
        SELECT id, name, 0 as level
        FROM permission_groups
        WHERE id = p_group_id AND is_active = true
        
        UNION ALL
        
        -- Recursive case: parent groups
        SELECT pg.id, pg.name, gh.level + 1
        FROM permission_groups pg
        JOIN group_hierarchy gh ON pg.id = (
            SELECT parent_id FROM permission_groups WHERE id = gh.id
        )
        WHERE pg.is_active = true AND gh.level < 10 -- Prevent infinite recursion
    )
    SELECT DISTINCT
        r.id as role_id,
        r.name as role_name,
        gh.id as source_group_id,
        gh.name as source_group_name
    FROM group_hierarchy gh
    JOIN permission_group_roles pgr ON pgr.permission_group_id = gh.id
    JOIN rbac_roles r ON r.id = pgr.role_id
    WHERE r.is_active = true
    ORDER BY source_group_name, role_name;
END;
$$ LANGUAGE plpgsql;

-- Create function to get direct roles in a permission group (not inherited)
CREATE OR REPLACE FUNCTION get_permission_group_direct_roles(p_group_id UUID)
RETURNS TABLE(role_id UUID, role_name VARCHAR(100)) AS $$
BEGIN
    RETURN QUERY
    SELECT r.id, r.name
    FROM permission_group_roles pgr
    JOIN rbac_roles r ON r.id = pgr.role_id
    WHERE pgr.permission_group_id = p_group_id
      AND r.is_active = true
    ORDER BY r.name;
END;
$$ LANGUAGE plpgsql;