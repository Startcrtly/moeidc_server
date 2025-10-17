-- Identity Verification Context: Create encrypted identity data table
-- Migration: 20241018_130001_create_encrypted_identity_data_table
-- Description: Create encrypted_identity_data table for storing encrypted user identity information

-- Create encrypted_identity_data table (should be in separate database instance for security)
CREATE TABLE IF NOT EXISTS encrypted_identity_data (
    verification_id UUID PRIMARY KEY REFERENCES identity_verifications(id) ON DELETE CASCADE,
    encrypted_real_name TEXT NOT NULL,
    encrypted_id_number TEXT NOT NULL,
    hashed_real_name VARCHAR(64) NOT NULL, -- SHA-256 hash for search purposes
    hashed_id_number VARCHAR(64) NOT NULL, -- SHA-256 hash for deduplication
    encryption_key_version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Create indexes for encrypted_identity_data
CREATE INDEX IF NOT EXISTS idx_encrypted_identity_data_verification_id ON encrypted_identity_data(verification_id);
-- Index for searching by hashed real name
CREATE INDEX IF NOT EXISTS idx_encrypted_identity_data_hashed_real_name ON encrypted_identity_data(hashed_real_name);
-- Unique index for preventing duplicate ID numbers
CREATE UNIQUE INDEX IF NOT EXISTS idx_encrypted_identity_data_hashed_id_number ON encrypted_identity_data(hashed_id_number);
CREATE INDEX IF NOT EXISTS idx_encrypted_identity_data_key_version ON encrypted_identity_data(encryption_key_version);
CREATE INDEX IF NOT EXISTS idx_encrypted_identity_data_created_at ON encrypted_identity_data(created_at);

-- Add constraints
ALTER TABLE encrypted_identity_data ADD CONSTRAINT chk_encrypted_identity_data_encrypted_real_name_length 
    CHECK (length(encrypted_real_name) > 0);
ALTER TABLE encrypted_identity_data ADD CONSTRAINT chk_encrypted_identity_data_encrypted_id_number_length 
    CHECK (length(encrypted_id_number) > 0);
ALTER TABLE encrypted_identity_data ADD CONSTRAINT chk_encrypted_identity_data_hashed_real_name_format 
    CHECK (hashed_real_name ~* '^[a-f0-9]{64}$');
ALTER TABLE encrypted_identity_data ADD CONSTRAINT chk_encrypted_identity_data_hashed_id_number_format 
    CHECK (hashed_id_number ~* '^[a-f0-9]{64}$');
ALTER TABLE encrypted_identity_data ADD CONSTRAINT chk_encrypted_identity_data_key_version_positive 
    CHECK (encryption_key_version > 0);

-- Add comments
COMMENT ON TABLE encrypted_identity_data IS 'Encrypted identity data for verified users (should be in separate secure database)';
COMMENT ON COLUMN encrypted_identity_data.verification_id IS 'Reference to identity_verifications table';
COMMENT ON COLUMN encrypted_identity_data.encrypted_real_name IS 'AES-256-GCM encrypted real name';
COMMENT ON COLUMN encrypted_identity_data.encrypted_id_number IS 'AES-256-GCM encrypted ID number';
COMMENT ON COLUMN encrypted_identity_data.hashed_real_name IS 'SHA-256 hash of real name for search purposes';
COMMENT ON COLUMN encrypted_identity_data.hashed_id_number IS 'SHA-256 hash of ID number for deduplication';
COMMENT ON COLUMN encrypted_identity_data.encryption_key_version IS 'Version of encryption key used';

-- Create trigger for updated_at
CREATE TRIGGER trigger_encrypted_identity_data_updated_at
    BEFORE UPDATE ON encrypted_identity_data
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Create function to search users by hashed real name
CREATE OR REPLACE FUNCTION search_users_by_real_name_hash(p_name_hash VARCHAR(64))
RETURNS TABLE(verification_id UUID, user_id UUID) AS $$
BEGIN
    RETURN QUERY
    SELECT eid.verification_id, iv.user_id
    FROM encrypted_identity_data eid
    JOIN identity_verifications iv ON eid.verification_id = iv.id
    WHERE eid.hashed_real_name = p_name_hash
      AND iv.status = 1; -- Only verified users
END;
$$ LANGUAGE plpgsql;

-- Create function to check if ID number already exists
CREATE OR REPLACE FUNCTION id_number_exists(p_id_number_hash VARCHAR(64))
RETURNS BOOLEAN AS $$
DECLARE
    exists_count INTEGER;
BEGIN
    SELECT COUNT(*) INTO exists_count
    FROM encrypted_identity_data eid
    JOIN identity_verifications iv ON eid.verification_id = iv.id
    WHERE eid.hashed_id_number = p_id_number_hash
      AND iv.status IN (0, 1); -- Pending or verified
    
    RETURN exists_count > 0;
END;
$$ LANGUAGE plpgsql;