-- User Context: Create user profiles table
-- Migration: 20241016_120101_create_user_profiles_table
-- Description: Create user_profiles table for extended user information

-- Create user_profiles table
CREATE TABLE IF NOT EXISTS user_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    first_name VARCHAR(50),
    last_name VARCHAR(50),
    avatar_url VARCHAR(500),
    bio TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for user_profiles
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_profiles_user_id ON user_profiles(user_id);
CREATE INDEX IF NOT EXISTS idx_user_profiles_first_name ON user_profiles(first_name);
CREATE INDEX IF NOT EXISTS idx_user_profiles_last_name ON user_profiles(last_name);
CREATE INDEX IF NOT EXISTS idx_user_profiles_full_name ON user_profiles(first_name, last_name);

-- Add constraints
ALTER TABLE user_profiles ADD CONSTRAINT chk_user_profiles_first_name_length CHECK (first_name IS NULL OR length(first_name) >= 1);
ALTER TABLE user_profiles ADD CONSTRAINT chk_user_profiles_last_name_length CHECK (last_name IS NULL OR length(last_name) >= 1);
ALTER TABLE user_profiles ADD CONSTRAINT chk_user_profiles_avatar_url_format CHECK (avatar_url IS NULL OR avatar_url ~* '^https?://');
ALTER TABLE user_profiles ADD CONSTRAINT chk_user_profiles_bio_length CHECK (bio IS NULL OR length(bio) <= 1000);

-- Add comments
COMMENT ON TABLE user_profiles IS 'Extended user profile information';
COMMENT ON COLUMN user_profiles.user_id IS 'Reference to users table';
COMMENT ON COLUMN user_profiles.first_name IS 'User first name';
COMMENT ON COLUMN user_profiles.last_name IS 'User last name';
COMMENT ON COLUMN user_profiles.avatar_url IS 'URL to user avatar image';
COMMENT ON COLUMN user_profiles.bio IS 'User biography or description';

-- Create trigger for updated_at
CREATE TRIGGER trigger_user_profiles_updated_at
    BEFORE UPDATE ON user_profiles
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();