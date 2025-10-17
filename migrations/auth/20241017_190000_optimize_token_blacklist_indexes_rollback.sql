-- Auth Context: Rollback token blacklist table index optimizations
-- Migration Rollback: 20241017_190000_optimize_token_blacklist_indexes
-- Description: Remove optimized indexes and monitoring objects for token blacklist

-- ============================================================================
-- 回滚索引优化
-- ============================================================================

-- 删除性能优化索引
DROP INDEX CONCURRENTLY IF EXISTS idx_auth_token_blacklist_hash_expires;
DROP INDEX CONCURRENTLY IF EXISTS idx_auth_token_blacklist_active_expires;
DROP INDEX CONCURRENTLY IF EXISTS idx_auth_token_blacklist_created_expires;
DROP INDEX CONCURRENTLY IF EXISTS idx_auth_token_blacklist_hash_only;

-- ============================================================================
-- 删除监控视图
-- ============================================================================

DROP VIEW IF EXISTS auth_token_blacklist_index_stats;
DROP VIEW IF EXISTS auth_token_blacklist_size_stats;

-- ============================================================================
-- 删除分析和维护函数
-- ============================================================================

DROP FUNCTION IF EXISTS analyze_token_blacklist_query_plan(VARCHAR);
DROP FUNCTION IF EXISTS rebuild_token_blacklist_indexes();
DROP FUNCTION IF EXISTS benchmark_token_blacklist_queries(INTEGER);

-- ============================================================================
-- 更新统计信息
-- ============================================================================

-- 更新表统计信息
ANALYZE auth_token_blacklist;

-- ============================================================================
-- 回滚完成日志
-- ============================================================================

DO $$
BEGIN
    RAISE NOTICE '=== Token Blacklist Index Optimization Rollback Completed ===';
    RAISE NOTICE 'Rollback: 20241017_190000_optimize_token_blacklist_indexes';
    RAISE NOTICE 'Removed optimized indexes and monitoring objects';
    RAISE NOTICE 'Table reverted to basic index structure';
    RAISE NOTICE '==============================================================';
END $$;