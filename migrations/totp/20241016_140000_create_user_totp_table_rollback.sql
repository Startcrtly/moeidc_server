-- TOTP Context: Rollback user TOTP configuration table
-- Migration Rollback: 20241016_140000_create_user_totp_table
-- Description: Drop user_totp table and related objects

-- ============================================================================
-- 删除索引
-- ============================================================================

-- 删除用户TOTP表的索引
DROP INDEX IF EXISTS idx_user_totp_user_id;
DROP INDEX IF EXISTS idx_user_totp_enabled;
DROP INDEX IF EXISTS idx_user_totp_last_used;

-- ============================================================================
-- 删除表
-- ============================================================================

-- 删除用户TOTP配置表
DROP TABLE IF EXISTS user_totp CASCADE;

-- ============================================================================
-- 回滚完成日志
-- ============================================================================

DO $
BEGIN
    RAISE NOTICE '=== User TOTP Table Rollback Completed ===';
    RAISE NOTICE 'Rollback: 20241016_140000_create_user_totp_table';
    RAISE NOTICE 'Dropped user_totp table and all related indexes';
    RAISE NOTICE 'All TOTP configuration data has been removed';
    RAISE NOTICE '================================================';
END $;