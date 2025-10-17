-- User Context: Create UID mappings table
-- Migration: 20241018_130200_create_uid_mappings_table
-- Description: Create uid_mappings table for mapping UUIDs to user-friendly UIDs

-- Create uid_mappings table
CREATE TABLE IF NOT EXISTS uid_mappings (
    uid BIGSERIAL PRIMARY KEY,
    user_uuid UUID UNIQUE NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for uid_mappings (优化为支持PostgreSQL 18跳跃扫描)
CREATE UNIQUE INDEX IF NOT EXISTS idx_uid_mappings_user_uuid ON uid_mappings(user_uuid);
-- 优化索引以支持双向查询
CREATE UNIQUE INDEX IF NOT EXISTS idx_uid_mappings_uid ON uid_mappings(uid);
CREATE INDEX IF NOT EXISTS idx_uid_mappings_created_at ON uid_mappings(created_at);

-- Add constraints
ALTER TABLE uid_mappings ADD CONSTRAINT chk_uid_mappings_uid_positive 
    CHECK (uid > 0);

-- Add comments
COMMENT ON TABLE uid_mappings IS 'Mapping table between user UUIDs and user-friendly UIDs';
COMMENT ON COLUMN uid_mappings.uid IS 'Auto-incrementing user-friendly ID';
COMMENT ON COLUMN uid_mappings.user_uuid IS 'Reference to user UUID (unique)';
COMMENT ON COLUMN uid_mappings.created_at IS 'When the UID mapping was created';

-- Create function to generate UID for a user
CREATE OR REPLACE FUNCTION generate_uid_for_user(p_user_uuid UUID)
RETURNS BIGINT AS $$
DECLARE
    new_uid BIGINT;
BEGIN
    -- Insert new mapping and return the generated UID
    INSERT INTO uid_mappings (user_uuid)
    VALUES (p_user_uuid)
    ON CONFLICT (user_uuid) DO NOTHING
    RETURNING uid INTO new_uid;
    
    -- If no new row was inserted (conflict), get existing UID
    IF new_uid IS NULL THEN
        SELECT uid INTO new_uid
        FROM uid_mappings
        WHERE user_uuid = p_user_uuid;
    END IF;
    
    RETURN new_uid;
END;
$$ LANGUAGE plpgsql;

-- Create function to get UUID by UID
CREATE OR REPLACE FUNCTION get_uuid_by_uid(p_uid BIGINT)
RETURNS UUID AS $$
DECLARE
    user_uuid UUID;
BEGIN
    SELECT user_uuid INTO user_uuid
    FROM uid_mappings
    WHERE uid = p_uid;
    
    RETURN user_uuid;
END;
$$ LANGUAGE plpgsql;

-- Create function to get UID by UUID
CREATE OR REPLACE FUNCTION get_uid_by_uuid(p_user_uuid UUID)
RETURNS BIGINT AS $$
DECLARE
    user_uid BIGINT;
BEGIN
    SELECT uid INTO user_uid
    FROM uid_mappings
    WHERE user_uuid = p_user_uuid;
    
    RETURN user_uid;
END;
$$ LANGUAGE plpgsql;

-- Create function to get UID by UUID with auto-generation
CREATE OR REPLACE FUNCTION get_or_create_uid_by_uuid(p_user_uuid UUID)
RETURNS BIGINT AS $$
DECLARE
    user_uid BIGINT;
BEGIN
    -- Try to get existing UID
    SELECT uid INTO user_uid
    FROM uid_mappings
    WHERE user_uuid = p_user_uuid;
    
    -- If not found, generate new UID
    IF user_uid IS NULL THEN
        user_uid := generate_uid_for_user(p_user_uuid);
    END IF;
    
    RETURN user_uid;
END;
$$ LANGUAGE plpgsql;

-- Create function for batch UID generation
CREATE OR REPLACE FUNCTION generate_uids_for_users(p_user_uuids UUID[])
RETURNS TABLE(user_uuid UUID, uid BIGINT) AS $$
BEGIN
    RETURN QUERY
    WITH user_list AS (
        SELECT unnest(p_user_uuids) as uuid
    ),
    inserted_mappings AS (
        INSERT INTO uid_mappings (user_uuid)
        SELECT ul.uuid
        FROM user_list ul
        LEFT JOIN uid_mappings um ON um.user_uuid = ul.uuid
        WHERE um.user_uuid IS NULL
        ON CONFLICT (user_uuid) DO NOTHING
        RETURNING user_uuid, uid
    )
    SELECT 
        COALESCE(im.user_uuid, um.user_uuid) as user_uuid,
        COALESCE(im.uid, um.uid) as uid
    FROM user_list ul
    LEFT JOIN inserted_mappings im ON im.user_uuid = ul.uuid
    LEFT JOIN uid_mappings um ON um.user_uuid = ul.uuid
    ORDER BY uid;
END;
$$ LANGUAGE plpgsql;

-- Create function to get user info with UID
CREATE OR REPLACE FUNCTION get_user_with_uid(p_user_uuid UUID)
RETURNS TABLE(
    user_uuid UUID,
    uid BIGINT,
    username VARCHAR(50),
    email VARCHAR(255),
    is_active BOOLEAN,
    created_at TIMESTAMP
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        u.id as user_uuid,
        COALESCE(um.uid, generate_uid_for_user(u.id)) as uid,
        u.username,
        u.email,
        u.is_active,
        u.created_at
    FROM users u
    LEFT JOIN uid_mappings um ON um.user_uuid = u.id
    WHERE u.id = p_user_uuid;
END;
$$ LANGUAGE plpgsql;

-- Create function to search users by UID
CREATE OR REPLACE FUNCTION search_users_by_uid(p_uid_pattern TEXT)
RETURNS TABLE(
    user_uuid UUID,
    uid BIGINT,
    username VARCHAR(50),
    email VARCHAR(255),
    is_active BOOLEAN
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        u.id as user_uuid,
        um.uid,
        u.username,
        u.email,
        u.is_active
    FROM uid_mappings um
    JOIN users u ON u.id = um.user_uuid
    WHERE um.uid::TEXT LIKE p_uid_pattern
    ORDER BY um.uid;
END;
$$ LANGUAGE plpgsql;