-- TOTP Context: Rollback TOTP recovery codes table
-- Migration Rollback: 20241016_140001_create_totp_recovery_codes_table
-- Description: Drop totp_recovery_codes table and related objects

-- ============================================================================
-- 删除外键约束
-- ============================================================================

-- 删除外键约束（如果存在）
ALTER TABLE IF EXISTS totp_recovery_codes 
DROP CONSTRAINT IF EXISTS fk_recovery_codes_user_totp;

-- ============================================================================
-- 删除索引
-- ============================================================================

-- 删除恢复代码表的索引
DROP INDEX IF EXISTS idx_recovery_codes_user_id;
DROP INDEX IF EXISTS idx_recovery_codes_hash;
DROP INDEX IF EXISTS idx_recovery_codes_used;
DROP INDEX IF EXISTS idx_recovery_codes_user_unused;

-- ============================================================================
-- 删除表
-- ============================================================================

-- 删除TOTP恢复代码表
DROP TABLE IF EXISTS totp_recovery_codes CASCADE;

-- ============================================================================
-- 回滚完成日志
-- ============================================================================

DO $
BEGIN
    RAISE NOTICE '=== TOTP Recovery Codes Table Rollback Completed ===';
    RAISE NOTICE 'Rollback: 20241016_140001_create_totp_recovery_codes_table';
    RAISE NOTICE 'Dropped totp_recovery_codes table and all related objects';
    RAISE NOTICE 'All recovery codes data has been removed';
    RAISE NOTICE '======================================================';
END $;