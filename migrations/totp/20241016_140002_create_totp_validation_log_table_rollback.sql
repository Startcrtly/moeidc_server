-- TOTP Context: Rollback TOTP validation log table
-- Migration Rollback: 20241016_140002_create_totp_validation_log_table
-- Description: Drop totp_validation_log table and related objects

-- ============================================================================
-- 删除索引
-- ============================================================================

-- 删除验证日志表的索引
DROP INDEX IF EXISTS idx_validation_log_user_id;
DROP INDEX IF EXISTS idx_validation_log_created_at;
DROP INDEX IF EXISTS idx_validation_log_success;
DROP INDEX IF EXISTS idx_validation_log_type;
DROP INDEX IF EXISTS idx_validation_log_user_success;

-- ============================================================================
-- 删除表
-- ============================================================================

-- 删除TOTP验证日志表
DROP TABLE IF EXISTS totp_validation_log CASCADE;

-- ============================================================================
-- 删除枚举类型
-- ============================================================================

-- 删除验证类型枚举
DROP TYPE IF EXISTS totp_validation_type CASCADE;

-- ============================================================================
-- 回滚完成日志
-- ============================================================================

DO $
BEGIN
    RAISE NOTICE '=== TOTP Validation Log Table Rollback Completed ===';
    RAISE NOTICE 'Rollback: 20241016_140002_create_totp_validation_log_table';
    RAISE NOTICE 'Dropped totp_validation_log table and all related objects';
    RAISE NOTICE 'Dropped totp_validation_type enum type';
    RAISE NOTICE 'All validation log data has been removed';
    RAISE NOTICE '========================================================';
END $;