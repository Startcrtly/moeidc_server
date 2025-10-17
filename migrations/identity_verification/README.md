# Identity Verification Migrations

This directory contains database migrations for the Identity Verification context, which implements mandatory real-name verification functionality according to Chinese legal requirements.

## Migration Files

### Core Tables
- `20241018_130000_create_identity_verifications_table.sql` - Main identity verification records table
- `20241018_130001_create_encrypted_identity_data_table.sql` - Encrypted identity data storage (should be in separate secure database)
- `20241018_130002_create_identity_verification_audit_table.sql` - Audit logging for all identity verification operations

### Rollback Files
- `*_rollback.sql` - Corresponding rollback scripts for each migration

## Security Considerations

### Data Isolation
The `encrypted_identity_data` table should be deployed to a separate, secure database instance to ensure maximum privacy protection and compliance with data protection regulations.

### Encryption
- Real names and ID numbers are encrypted using AES-256-GCM
- Hashed versions are stored for search and deduplication purposes
- Encryption key versioning is supported for key rotation

### Access Control
- Only super administrators with 2FA verification can access complete identity information
- Regular administrators and auditors can only access desensitized information
- All access is logged in the audit table

## Key Features

### Performance Optimizations
- PostgreSQL 18 skip scan optimized indexes
- Partial indexes for common query patterns
- Efficient status checking functions

### Audit Trail
- Complete audit logging for all operations
- IP address and user agent tracking
- JSON details for flexible audit data

### Data Management
- Automatic expiration of old pending verifications
- Deduplication based on hashed ID numbers
- Search functionality using hashed real names

## Functions

### Status Checking
- `is_user_verified(user_id)` - Fast verification status check
- `expire_old_identity_verifications()` - Cleanup expired verifications

### Search and Deduplication
- `search_users_by_real_name_hash(hash)` - Search by hashed real name
- `id_number_exists(hash)` - Check for duplicate ID numbers

### Audit Logging
- `log_identity_verification_audit(...)` - Log audit events
- `get_verification_audit_trail(verification_id)` - Get complete audit history

## Usage

1. Deploy the main tables to your primary database
2. Deploy the `encrypted_identity_data` table to a separate, secure database instance
3. Configure appropriate access controls and encryption key management
4. Set up regular cleanup jobs for expired verifications
5. Implement monitoring for audit events

## Compliance

These migrations are designed to comply with:
- Chinese Network Security Law (网络安全法)
- Data Security Law (数据安全法)  
- Personal Information Protection Law (个人信息保护法)

The design implements data minimization, purpose limitation, and strict access controls as required by these regulations.