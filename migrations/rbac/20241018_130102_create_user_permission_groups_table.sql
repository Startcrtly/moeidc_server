-- RBAC Context: Create user permission groups association table
-- Migration: 20241018_130102_create_user_permission_groups_table
-- Description: Create user_permission_groups table for assigning users to permission groups

-- Create user_permission_groups table
CREATE TABLE IF NOT EXISTS user_permission_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    permission_group_id UUID NOT NULL REFERENCES permission_groups(id) ON DELETE CASCADE,
    assigned_by UUID NOT NULL,
    assigned_at TIMESTAMP DEFAULT NOW(),
    expires_at TIMESTAMP,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    UNIQUE(user_id, permission_group_id)
);

-- Create indexes for user_permission_groups (优化为支持PostgreSQL 18跳跃扫描)
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_user_id ON user_permission_groups(user_id);
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_group_id ON user_permission_groups(permission_group_id);
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_assigned_by ON user_permission_groups(assigned_by);
-- 优化多列索引顺序以支持跳跃扫描: user_id, is_active, expires_at (允许跳过expires_at)
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_user_active ON user_permission_groups(user_id, is_active, expires_at);
-- 优化多列索引顺序以支持跳跃扫描: permission_group_id, is_active, expires_at (允许跳过expires_at)
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_group_active ON user_permission_groups(permission_group_id, is_active, expires_at);
-- 部分索引优化 - 只为活跃且未过期的分配创建索引
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_active_valid ON user_permission_groups(user_id, permission_group_id) 
    WHERE is_active = true AND (expires_at IS NULL OR expires_at > NOW());
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_expires_at ON user_permission_groups(expires_at);
CREATE INDEX IF NOT EXISTS idx_user_permission_groups_assigned_at ON user_permission_groups(assigned_at);

-- Add constraints
ALTER TABLE user_permission_groups ADD CONSTRAINT chk_user_permission_groups_expires_at_future 
    CHECK (expires_at IS NULL OR expires_at > assigned_at);

-- Add comments
COMMENT ON TABLE user_permission_groups IS 'Association table between users and permission groups';
COMMENT ON COLUMN user_permission_groups.user_id IS 'Reference to user ID';
COMMENT ON COLUMN user_permission_groups.permission_group_id IS 'Reference to permission_groups table';
COMMENT ON COLUMN user_permission_groups.assigned_by IS 'User ID who assigned this permission group';
COMMENT ON COLUMN user_permission_groups.assigned_at IS 'When the permission group was assigned';
COMMENT ON COLUMN user_permission_groups.expires_at IS 'When the permission group assignment expires (NULL for permanent)';
COMMENT ON COLUMN user_permission_groups.is_active IS 'Whether the permission group assignment is currently active';

-- Create trigger for updated_at
CREATE TRIGGER trigger_user_permission_groups_updated_at
    BEFORE UPDATE ON user_permission_groups
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Create function to automatically deactivate expired user permission groups
CREATE OR REPLACE FUNCTION deactivate_expired_user_permission_groups()
RETURNS void AS $$
BEGIN
    UPDATE user_permission_groups 
    SET is_active = false, updated_at = NOW()
    WHERE expires_at IS NOT NULL 
      AND expires_at < NOW() 
      AND is_active = true;
END;
$$ LANGUAGE plpgsql;

-- Create function to assign user to permission group
CREATE OR REPLACE FUNCTION assign_user_to_permission_group(
    p_user_id UUID,
    p_group_id UUID,
    p_assigned_by UUID,
    p_expires_at TIMESTAMP DEFAULT NULL
)
RETURNS UUID AS $$
DECLARE
    assignment_id UUID;
BEGIN
    -- Check if permission group exists and is active
    IF NOT EXISTS (SELECT 1 FROM permission_groups WHERE id = p_group_id AND is_active = true) THEN
        RAISE EXCEPTION 'Permission group not found or inactive: %', p_group_id;
    END IF;
    
    -- Insert or update the assignment
    INSERT INTO user_permission_groups (
        user_id,
        permission_group_id,
        assigned_by,
        expires_at,
        is_active
    ) VALUES (
        p_user_id,
        p_group_id,
        p_assigned_by,
        p_expires_at,
        true
    )
    ON CONFLICT (user_id, permission_group_id) 
    DO UPDATE SET
        assigned_by = EXCLUDED.assigned_by,
        assigned_at = NOW(),
        expires_at = EXCLUDED.expires_at,
        is_active = true,
        updated_at = NOW()
    RETURNING id INTO assignment_id;
    
    RETURN assignment_id;
END;
$$ LANGUAGE plpgsql;

-- Create function to remove user from permission group
CREATE OR REPLACE FUNCTION remove_user_from_permission_group(p_user_id UUID, p_group_id UUID)
RETURNS BOOLEAN AS $$
DECLARE
    updated_count INTEGER;
BEGIN
    UPDATE user_permission_groups
    SET is_active = false, updated_at = NOW()
    WHERE user_id = p_user_id 
      AND permission_group_id = p_group_id 
      AND is_active = true;
    
    GET DIAGNOSTICS updated_count = ROW_COUNT;
    RETURN updated_count > 0;
END;
$$ LANGUAGE plpgsql;

-- Create function to get user's active permission groups
CREATE OR REPLACE FUNCTION get_user_permission_groups(p_user_id UUID)
RETURNS TABLE(
    group_id UUID,
    group_name VARCHAR(100),
    group_description TEXT,
    assigned_at TIMESTAMP,
    expires_at TIMESTAMP,
    assigned_by UUID
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        pg.id,
        pg.name,
        pg.description,
        upg.assigned_at,
        upg.expires_at,
        upg.assigned_by
    FROM user_permission_groups upg
    JOIN permission_groups pg ON pg.id = upg.permission_group_id
    WHERE upg.user_id = p_user_id
      AND upg.is_active = true
      AND pg.is_active = true
      AND (upg.expires_at IS NULL OR upg.expires_at > NOW())
    ORDER BY pg.name;
END;
$$ LANGUAGE plpgsql;

-- Create function to get all effective roles for a user (direct roles + permission group roles)
CREATE OR REPLACE FUNCTION get_user_effective_roles(p_user_id UUID)
RETURNS TABLE(
    role_id UUID,
    role_name VARCHAR(100),
    source_type VARCHAR(20), -- 'direct' or 'group'
    source_id UUID,
    source_name VARCHAR(100)
) AS $$
BEGIN
    RETURN QUERY
    -- Direct role assignments
    SELECT 
        r.id as role_id,
        r.name as role_name,
        'direct'::VARCHAR(20) as source_type,
        r.id as source_id,
        r.name as source_name
    FROM rbac_user_roles ur
    JOIN rbac_roles r ON r.id = ur.role_id
    WHERE ur.user_id = p_user_id
      AND ur.is_active = true
      AND r.is_active = true
      AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
    
    UNION
    
    -- Roles from permission groups (including inherited from parent groups)
    SELECT DISTINCT
        pgr.role_id,
        pgr.role_name,
        'group'::VARCHAR(20) as source_type,
        pgr.source_group_id as source_id,
        pgr.source_group_name as source_name
    FROM user_permission_groups upg
    CROSS JOIN LATERAL get_permission_group_all_roles(upg.permission_group_id) pgr
    WHERE upg.user_id = p_user_id
      AND upg.is_active = true
      AND (upg.expires_at IS NULL OR upg.expires_at > NOW())
    
    ORDER BY role_name, source_type;
END;
$$ LANGUAGE plpgsql;