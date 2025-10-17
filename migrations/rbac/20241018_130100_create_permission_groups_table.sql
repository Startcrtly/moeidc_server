-- RBAC Context: Create permission groups table
-- Migration: 20241018_130100_create_permission_groups_table
-- Description: Create permission_groups table for managing role groups with hierarchical structure

-- Create permission_groups table
CREATE TABLE IF NOT EXISTS permission_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) UNIQUE NOT NULL,
    description TEXT,
    parent_id UUID REFERENCES permission_groups(id) ON DELETE SET NULL,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    version INTEGER DEFAULT 1
);

-- Create indexes for permission_groups (优化为支持PostgreSQL 18跳跃扫描)
CREATE UNIQUE INDEX IF NOT EXISTS idx_permission_groups_name ON permission_groups(name);
CREATE INDEX IF NOT EXISTS idx_permission_groups_parent_id ON permission_groups(parent_id);
-- 支持跳跃扫描的复合索引: is_active, created_at (允许只通过created_at查询)
CREATE INDEX IF NOT EXISTS idx_permission_groups_active_created ON permission_groups(is_active, created_at);
-- 部分索引优化 - 只为活跃的权限组创建索引
CREATE INDEX IF NOT EXISTS idx_permission_groups_active ON permission_groups(id, parent_id) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_permission_groups_created_at ON permission_groups(created_at);

-- Add constraints
ALTER TABLE permission_groups ADD CONSTRAINT chk_permission_groups_name_length 
    CHECK (length(name) >= 2);
ALTER TABLE permission_groups ADD CONSTRAINT chk_permission_groups_version_positive 
    CHECK (version > 0);
-- Prevent self-reference
ALTER TABLE permission_groups ADD CONSTRAINT chk_permission_groups_no_self_reference 
    CHECK (id != parent_id);

-- Add comments
COMMENT ON TABLE permission_groups IS 'Permission groups for organizing roles hierarchically';
COMMENT ON COLUMN permission_groups.name IS 'Unique permission group name';
COMMENT ON COLUMN permission_groups.description IS 'Description of the permission group';
COMMENT ON COLUMN permission_groups.parent_id IS 'Parent group ID for hierarchical structure (NULL for root groups)';
COMMENT ON COLUMN permission_groups.is_active IS 'Whether the permission group is active';
COMMENT ON COLUMN permission_groups.version IS 'Optimistic locking version number';

-- Create trigger for updated_at
CREATE TRIGGER trigger_permission_groups_updated_at
    BEFORE UPDATE ON permission_groups
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Create function to check for circular references in hierarchy
CREATE OR REPLACE FUNCTION check_permission_group_circular_reference(p_group_id UUID, p_parent_id UUID)
RETURNS BOOLEAN AS $$
DECLARE
    current_parent_id UUID;
    max_depth INTEGER := 10; -- Prevent infinite loops
    depth INTEGER := 0;
BEGIN
    -- If parent_id is NULL, no circular reference possible
    IF p_parent_id IS NULL THEN
        RETURN FALSE;
    END IF;
    
    -- If trying to set parent to self, it's circular
    IF p_group_id = p_parent_id THEN
        RETURN TRUE;
    END IF;
    
    -- Traverse up the hierarchy to check for circular reference
    current_parent_id := p_parent_id;
    
    WHILE current_parent_id IS NOT NULL AND depth < max_depth LOOP
        -- If we find the original group in the parent chain, it's circular
        IF current_parent_id = p_group_id THEN
            RETURN TRUE;
        END IF;
        
        -- Get the parent of current parent
        SELECT parent_id INTO current_parent_id
        FROM permission_groups
        WHERE id = current_parent_id;
        
        depth := depth + 1;
    END LOOP;
    
    RETURN FALSE;
END;
$$ LANGUAGE plpgsql;

-- Create function to get all child groups (recursive)
CREATE OR REPLACE FUNCTION get_permission_group_children(p_group_id UUID)
RETURNS TABLE(group_id UUID, group_name VARCHAR(100), level INTEGER) AS $$
BEGIN
    RETURN QUERY
    WITH RECURSIVE group_hierarchy AS (
        -- Base case: direct children
        SELECT id, name, 1 as level
        FROM permission_groups
        WHERE parent_id = p_group_id AND is_active = true
        
        UNION ALL
        
        -- Recursive case: children of children
        SELECT pg.id, pg.name, gh.level + 1
        FROM permission_groups pg
        JOIN group_hierarchy gh ON pg.parent_id = gh.group_id
        WHERE pg.is_active = true AND gh.level < 10 -- Prevent infinite recursion
    )
    SELECT group_hierarchy.group_id, group_hierarchy.group_name, group_hierarchy.level
    FROM group_hierarchy
    ORDER BY level, group_name;
END;
$$ LANGUAGE plpgsql;

-- Create function to get all parent groups (recursive)
CREATE OR REPLACE FUNCTION get_permission_group_parents(p_group_id UUID)
RETURNS TABLE(group_id UUID, group_name VARCHAR(100), level INTEGER) AS $$
BEGIN
    RETURN QUERY
    WITH RECURSIVE group_hierarchy AS (
        -- Base case: direct parent
        SELECT pg.id, pg.name, 1 as level
        FROM permission_groups pg
        JOIN permission_groups child ON child.parent_id = pg.id
        WHERE child.id = p_group_id AND pg.is_active = true
        
        UNION ALL
        
        -- Recursive case: parents of parents
        SELECT pg.id, pg.name, gh.level + 1
        FROM permission_groups pg
        JOIN group_hierarchy gh ON pg.id = (
            SELECT parent_id FROM permission_groups WHERE id = gh.group_id
        )
        WHERE pg.is_active = true AND gh.level < 10 -- Prevent infinite recursion
    )
    SELECT group_hierarchy.group_id, group_hierarchy.group_name, group_hierarchy.level
    FROM group_hierarchy
    ORDER BY level DESC, group_name;
END;
$$ LANGUAGE plpgsql;