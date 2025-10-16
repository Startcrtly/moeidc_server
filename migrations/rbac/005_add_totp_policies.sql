-- Migration: Add TOTP policy support to RBAC system
-- Description: Creates tables and data for TOTP policy management

-- Create TOTP policy configuration table
CREATE TABLE IF NOT EXISTS rbac_totp_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_name VARCHAR(100) NOT NULL UNIQUE,
    policy_type VARCHAR(20) NOT NULL CHECK (policy_type IN ('optional', 'required', 'enforced')),
    description TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    INDEX idx_rbac_totp_policies_role_name (role_name),
    INDEX idx_rbac_totp_policies_policy_type (policy_type)
);

-- Create TOTP policy audit log table
CREATE TABLE IF NOT EXISTS rbac_totp_policy_audit (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_name VARCHAR(100) NOT NULL,
    old_policy_type VARCHAR(20),
    new_policy_type VARCHAR(20) NOT NULL,
    changed_by VARCHAR(255) NOT NULL,
    change_reason TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    INDEX idx_rbac_totp_policy_audit_role_name (role_name),
    INDEX idx_rbac_totp_policy_audit_created_at (created_at),
    INDEX idx_rbac_totp_policy_audit_changed_by (changed_by)
);

-- Insert default TOTP policies for high-privilege roles
INSERT INTO rbac_totp_policies (role_name, policy_type, description) VALUES
('Admin', 'enforced', '管理员必须启用双因子认证'),
('SuperAdmin', 'enforced', '超级管理员必须启用双因子认证'),
('Moderator', 'required', '版主建议启用双因子认证'),
('Support', 'required', '客服人员建议启用双因子认证')
ON DUPLICATE KEY UPDATE 
    policy_type = VALUES(policy_type),
    description = VALUES(description),
    updated_at = CURRENT_TIMESTAMP;

-- Insert TOTP-related permissions if they don't exist
INSERT INTO rbac_permissions (id, code, name, description, resource, action, created_at) VALUES
(gen_random_uuid(), 'totp:enable', '启用双因子认证', '允许用户为自己的账户启用TOTP双因子认证', 'totp', 'enable', CURRENT_TIMESTAMP),
(gen_random_uuid(), 'totp:disable', '禁用双因子认证', '允许用户为自己的账户禁用TOTP双因子认证', 'totp', 'disable', CURRENT_TIMESTAMP),
(gen_random_uuid(), 'totp:manage_others', '管理他人双因子认证', '允许管理员管理其他用户的TOTP双因子认证设置', 'totp', 'manage', CURRENT_TIMESTAMP),
(gen_random_uuid(), 'totp:view_status', '查看双因子认证状态', '允许查看用户的TOTP双因子认证启用状态', 'totp', 'view', CURRENT_TIMESTAMP)
ON DUPLICATE KEY UPDATE 
    name = VALUES(name),
    description = VALUES(description),
    updated_at = CURRENT_TIMESTAMP;

-- Create function to automatically assign TOTP permissions to appropriate roles
DELIMITER //
CREATE OR REPLACE FUNCTION assign_totp_permissions_to_roles()
RETURNS VOID AS $$
DECLARE
    admin_role_id UUID;
    super_admin_role_id UUID;
    moderator_role_id UUID;
    user_role_id UUID;
    
    totp_enable_perm_id UUID;
    totp_disable_perm_id UUID;
    totp_manage_others_perm_id UUID;
    totp_view_status_perm_id UUID;
BEGIN
    -- Get role IDs
    SELECT id INTO admin_role_id FROM rbac_roles WHERE name = 'Admin' LIMIT 1;
    SELECT id INTO super_admin_role_id FROM rbac_roles WHERE name = 'SuperAdmin' LIMIT 1;
    SELECT id INTO moderator_role_id FROM rbac_roles WHERE name = 'Moderator' LIMIT 1;
    SELECT id INTO user_role_id FROM rbac_roles WHERE name = 'User' LIMIT 1;
    
    -- Get permission IDs
    SELECT id INTO totp_enable_perm_id FROM rbac_permissions WHERE code = 'totp:enable' LIMIT 1;
    SELECT id INTO totp_disable_perm_id FROM rbac_permissions WHERE code = 'totp:disable' LIMIT 1;
    SELECT id INTO totp_manage_others_perm_id FROM rbac_permissions WHERE code = 'totp:manage_others' LIMIT 1;
    SELECT id INTO totp_view_status_perm_id FROM rbac_permissions WHERE code = 'totp:view_status' LIMIT 1;
    
    -- Assign permissions to SuperAdmin role (all TOTP permissions)
    IF super_admin_role_id IS NOT NULL THEN
        INSERT INTO rbac_role_permissions (role_id, permission_id, created_at) VALUES
        (super_admin_role_id, totp_enable_perm_id, CURRENT_TIMESTAMP),
        (super_admin_role_id, totp_disable_perm_id, CURRENT_TIMESTAMP),
        (super_admin_role_id, totp_manage_others_perm_id, CURRENT_TIMESTAMP),
        (super_admin_role_id, totp_view_status_perm_id, CURRENT_TIMESTAMP)
        ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;
    END IF;
    
    -- Assign permissions to Admin role (all TOTP permissions)
    IF admin_role_id IS NOT NULL THEN
        INSERT INTO rbac_role_permissions (role_id, permission_id, created_at) VALUES
        (admin_role_id, totp_enable_perm_id, CURRENT_TIMESTAMP),
        (admin_role_id, totp_disable_perm_id, CURRENT_TIMESTAMP),
        (admin_role_id, totp_manage_others_perm_id, CURRENT_TIMESTAMP),
        (admin_role_id, totp_view_status_perm_id, CURRENT_TIMESTAMP)
        ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;
    END IF;
    
    -- Assign permissions to Moderator role (enable, disable, view own)
    IF moderator_role_id IS NOT NULL THEN
        INSERT INTO rbac_role_permissions (role_id, permission_id, created_at) VALUES
        (moderator_role_id, totp_enable_perm_id, CURRENT_TIMESTAMP),
        (moderator_role_id, totp_disable_perm_id, CURRENT_TIMESTAMP),
        (moderator_role_id, totp_view_status_perm_id, CURRENT_TIMESTAMP)
        ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;
    END IF;
    
    -- Assign basic permissions to User role (enable, disable own)
    IF user_role_id IS NOT NULL THEN
        INSERT INTO rbac_role_permissions (role_id, permission_id, created_at) VALUES
        (user_role_id, totp_enable_perm_id, CURRENT_TIMESTAMP),
        (user_role_id, totp_disable_perm_id, CURRENT_TIMESTAMP)
        ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;
    END IF;
END;
$$ LANGUAGE plpgsql;
//
DELIMITER ;

-- Execute the function to assign permissions
SELECT assign_totp_permissions_to_roles();

-- Drop the function after use
DROP FUNCTION IF EXISTS assign_totp_permissions_to_roles();

-- Create trigger to audit TOTP policy changes
DELIMITER //
CREATE OR REPLACE FUNCTION audit_totp_policy_changes()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        INSERT INTO rbac_totp_policy_audit (
            role_name, 
            old_policy_type, 
            new_policy_type, 
            changed_by, 
            change_reason
        ) VALUES (
            NEW.role_name,
            OLD.policy_type,
            NEW.policy_type,
            COALESCE(current_setting('app.current_user_id', true), 'system'),
            'Policy updated via database'
        );
        RETURN NEW;
    ELSIF TG_OP = 'INSERT' THEN
        INSERT INTO rbac_totp_policy_audit (
            role_name, 
            old_policy_type, 
            new_policy_type, 
            changed_by, 
            change_reason
        ) VALUES (
            NEW.role_name,
            NULL,
            NEW.policy_type,
            COALESCE(current_setting('app.current_user_id', true), 'system'),
            'Policy created via database'
        );
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
//
DELIMITER ;

-- Create trigger
CREATE TRIGGER trigger_audit_totp_policy_changes
    AFTER INSERT OR UPDATE ON rbac_totp_policies
    FOR EACH ROW
    EXECUTE FUNCTION audit_totp_policy_changes();

-- Add comments for documentation
COMMENT ON TABLE rbac_totp_policies IS 'TOTP policy configuration for roles';
COMMENT ON COLUMN rbac_totp_policies.role_name IS 'Name of the role this policy applies to';
COMMENT ON COLUMN rbac_totp_policies.policy_type IS 'Type of TOTP policy: optional, required, or enforced';
COMMENT ON COLUMN rbac_totp_policies.description IS 'Human-readable description of the policy';

COMMENT ON TABLE rbac_totp_policy_audit IS 'Audit log for TOTP policy changes';
COMMENT ON COLUMN rbac_totp_policy_audit.role_name IS 'Name of the role whose policy was changed';
COMMENT ON COLUMN rbac_totp_policy_audit.old_policy_type IS 'Previous policy type (NULL for new policies)';
COMMENT ON COLUMN rbac_totp_policy_audit.new_policy_type IS 'New policy type';
COMMENT ON COLUMN rbac_totp_policy_audit.changed_by IS 'User ID who made the change';
COMMENT ON COLUMN rbac_totp_policy_audit.change_reason IS 'Reason for the policy change';