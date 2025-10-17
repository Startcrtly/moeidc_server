-- Auth Context: Optimize token blacklist table indexes
-- Migration: 20241017_190000_optimize_token_blacklist_indexes
-- Description: Add optimized indexes for token blacklist performance improvements
-- Related to: Token Blacklist Optimization - Requirements 4.1, 4.2, 4.3

-- ============================================================================
-- 性能优化索引创建
-- ============================================================================

-- 1. 复合索引：token_hash + expires_at
-- 用途：优化同时检查token存在性和有效性的查询
-- 查询模式：WHERE token_hash = ? AND expires_at > NOW()
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_auth_token_blacklist_hash_expires 
ON auth_token_blacklist(token_hash, expires_at) 
WHERE expires_at > NOW();

-- 2. 部分索引：仅索引未过期的记录
-- 用途：优化统计有效记录数量的查询，减少索引大小
-- 查询模式：WHERE expires_at > NOW()
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_auth_token_blacklist_active_expires 
ON auth_token_blacklist(expires_at) 
WHERE expires_at > NOW();

-- 3. 复合索引：created_at + expires_at
-- 用途：优化按创建时间范围查询和清理操作
-- 查询模式：清理服务的批量操作和监控查询
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_auth_token_blacklist_created_expires 
ON auth_token_blacklist(created_at, expires_at);

-- 4. 哈希索引：token_hash（PostgreSQL 10+）
-- 用途：优化精确匹配查询的性能
-- 注意：仅在PostgreSQL支持时创建
DO $$ 
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_am WHERE amname = 'hash'
    ) THEN
        EXECUTE 'CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_auth_token_blacklist_hash_only 
                 ON auth_token_blacklist USING hash(token_hash)';
    END IF;
END $$;

-- ============================================================================
-- 索引统计信息更新
-- ============================================================================

-- 更新表统计信息以优化查询计划
ANALYZE auth_token_blacklist;

-- ============================================================================
-- 性能监控视图
-- ============================================================================

-- 创建索引使用情况监控视图
CREATE OR REPLACE VIEW auth_token_blacklist_index_stats AS
SELECT 
    schemaname,
    tablename,
    indexname,
    idx_tup_read,
    idx_tup_fetch,
    idx_scan,
    CASE 
        WHEN idx_scan = 0 THEN 0 
        ELSE ROUND((idx_tup_fetch::numeric / idx_scan), 2) 
    END as avg_tuples_per_scan
FROM pg_stat_user_indexes 
WHERE tablename = 'auth_token_blacklist'
ORDER BY idx_scan DESC;

-- 创建表大小和索引大小监控视图
CREATE OR REPLACE VIEW auth_token_blacklist_size_stats AS
SELECT 
    'auth_token_blacklist' as table_name,
    pg_size_pretty(pg_total_relation_size('auth_token_blacklist')) as total_size,
    pg_size_pretty(pg_relation_size('auth_token_blacklist')) as table_size,
    pg_size_pretty(pg_total_relation_size('auth_token_blacklist') - pg_relation_size('auth_token_blacklist')) as indexes_size,
    (SELECT COUNT(*) FROM auth_token_blacklist) as total_rows,
    (SELECT COUNT(*) FROM auth_token_blacklist WHERE expires_at > NOW()) as active_rows,
    (SELECT COUNT(*) FROM auth_token_blacklist WHERE expires_at <= NOW()) as expired_rows;

-- ============================================================================
-- 查询性能分析函数
-- ============================================================================

-- 创建查询计划分析函数
CREATE OR REPLACE FUNCTION analyze_token_blacklist_query_plan(
    p_token_hash VARCHAR(64) DEFAULT 'sample_hash_for_analysis'
)
RETURNS TABLE(
    query_type TEXT,
    execution_plan TEXT
) AS $$
BEGIN
    -- 分析主要查询的执行计划
    
    -- 1. 检查token是否在黑名单中
    query_type := 'Check if token is blacklisted';
    SELECT INTO execution_plan 
        string_agg(line, E'\n' ORDER BY line_number)
    FROM (
        SELECT row_number() OVER () as line_number, 
               unnest(string_to_array(
                   (EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) 
                    SELECT COUNT(*) FROM auth_token_blacklist 
                    WHERE token_hash = p_token_hash AND expires_at > NOW()
                   ), E'\n'
               )) as line
    ) t;
    RETURN NEXT;
    
    -- 2. 统计有效记录数量
    query_type := 'Count active blacklist entries';
    SELECT INTO execution_plan 
        string_agg(line, E'\n' ORDER BY line_number)
    FROM (
        SELECT row_number() OVER () as line_number, 
               unnest(string_to_array(
                   (EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) 
                    SELECT COUNT(*) FROM auth_token_blacklist 
                    WHERE expires_at > NOW()
                   ), E'\n'
               )) as line
    ) t;
    RETURN NEXT;
    
    -- 3. 清理过期记录
    query_type := 'Cleanup expired entries';
    SELECT INTO execution_plan 
        string_agg(line, E'\n' ORDER BY line_number)
    FROM (
        SELECT row_number() OVER () as line_number, 
               unnest(string_to_array(
                   (EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) 
                    DELETE FROM auth_token_blacklist 
                    WHERE expires_at <= NOW() 
                    LIMIT 1000
                   ), E'\n'
               )) as line
    ) t;
    RETURN NEXT;
    
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- 索引维护函数
-- ============================================================================

-- 创建索引重建函数（用于维护）
CREATE OR REPLACE FUNCTION rebuild_token_blacklist_indexes()
RETURNS TEXT AS $$
DECLARE
    index_name TEXT;
    result_msg TEXT := '';
BEGIN
    -- 重建所有相关索引
    FOR index_name IN 
        SELECT indexname 
        FROM pg_indexes 
        WHERE tablename = 'auth_token_blacklist' 
        AND indexname LIKE 'idx_auth_token_blacklist_%'
    LOOP
        BEGIN
            EXECUTE format('REINDEX INDEX CONCURRENTLY %I', index_name);
            result_msg := result_msg || format('Rebuilt index: %s\n', index_name);
        EXCEPTION WHEN OTHERS THEN
            result_msg := result_msg || format('Failed to rebuild index %s: %s\n', index_name, SQLERRM);
        END;
    END LOOP;
    
    -- 更新统计信息
    ANALYZE auth_token_blacklist;
    result_msg := result_msg || 'Updated table statistics\n';
    
    RETURN result_msg;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- 性能基准测试函数
-- ============================================================================

-- 创建性能基准测试函数
CREATE OR REPLACE FUNCTION benchmark_token_blacklist_queries(
    p_iterations INTEGER DEFAULT 1000
)
RETURNS TABLE(
    operation TEXT,
    avg_duration_ms NUMERIC,
    min_duration_ms NUMERIC,
    max_duration_ms NUMERIC,
    total_duration_ms NUMERIC
) AS $$
DECLARE
    start_time TIMESTAMP;
    end_time TIMESTAMP;
    duration_ms NUMERIC;
    i INTEGER;
    test_hash VARCHAR(64);
    durations NUMERIC[];
BEGIN
    -- 测试1: 检查token是否在黑名单中
    durations := ARRAY[]::NUMERIC[];
    FOR i IN 1..p_iterations LOOP
        test_hash := 'test_hash_' || i::TEXT;
        start_time := clock_timestamp();
        PERFORM COUNT(*) FROM auth_token_blacklist 
        WHERE token_hash = test_hash AND expires_at > NOW();
        end_time := clock_timestamp();
        duration_ms := EXTRACT(EPOCH FROM (end_time - start_time)) * 1000;
        durations := array_append(durations, duration_ms);
    END LOOP;
    
    operation := 'Check token blacklist';
    avg_duration_ms := (SELECT AVG(d) FROM unnest(durations) d);
    min_duration_ms := (SELECT MIN(d) FROM unnest(durations) d);
    max_duration_ms := (SELECT MAX(d) FROM unnest(durations) d);
    total_duration_ms := (SELECT SUM(d) FROM unnest(durations) d);
    RETURN NEXT;
    
    -- 测试2: 统计有效记录
    durations := ARRAY[]::NUMERIC[];
    FOR i IN 1..p_iterations LOOP
        start_time := clock_timestamp();
        PERFORM COUNT(*) FROM auth_token_blacklist WHERE expires_at > NOW();
        end_time := clock_timestamp();
        duration_ms := EXTRACT(EPOCH FROM (end_time - start_time)) * 1000;
        durations := array_append(durations, duration_ms);
    END LOOP;
    
    operation := 'Count active entries';
    avg_duration_ms := (SELECT AVG(d) FROM unnest(durations) d);
    min_duration_ms := (SELECT MIN(d) FROM unnest(durations) d);
    max_duration_ms := (SELECT MAX(d) FROM unnest(durations) d);
    total_duration_ms := (SELECT SUM(d) FROM unnest(durations) d);
    RETURN NEXT;
    
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- 添加注释和文档
-- ============================================================================

-- 为新索引添加注释
COMMENT ON INDEX idx_auth_token_blacklist_hash_expires IS 
'复合索引：优化token_hash和expires_at的联合查询，仅索引未过期记录';

COMMENT ON INDEX idx_auth_token_blacklist_active_expires IS 
'部分索引：仅索引未过期记录的expires_at，优化统计查询并减少索引大小';

COMMENT ON INDEX idx_auth_token_blacklist_created_expires IS 
'复合索引：优化按创建时间和过期时间的范围查询，支持清理服务的批量操作';

-- 为监控视图添加注释
COMMENT ON VIEW auth_token_blacklist_index_stats IS 
'索引使用情况统计视图，用于监控索引性能和使用频率';

COMMENT ON VIEW auth_token_blacklist_size_stats IS 
'表和索引大小统计视图，用于监控存储使用情况和数据分布';

-- 为分析函数添加注释
COMMENT ON FUNCTION analyze_token_blacklist_query_plan(VARCHAR) IS 
'查询执行计划分析函数，用于验证索引是否被正确使用';

COMMENT ON FUNCTION rebuild_token_blacklist_indexes() IS 
'索引重建维护函数，用于定期维护索引性能';

COMMENT ON FUNCTION benchmark_token_blacklist_queries(INTEGER) IS 
'性能基准测试函数，用于测量查询性能和验证优化效果';

-- ============================================================================
-- 迁移完成日志
-- ============================================================================

-- 记录迁移执行信息
DO $$
BEGIN
    RAISE NOTICE '=== Token Blacklist Index Optimization Migration Completed ===';
    RAISE NOTICE 'Migration: 20241017_190000_optimize_token_blacklist_indexes';
    RAISE NOTICE 'Created indexes:';
    RAISE NOTICE '  - idx_auth_token_blacklist_hash_expires (composite, partial)';
    RAISE NOTICE '  - idx_auth_token_blacklist_active_expires (partial)';
    RAISE NOTICE '  - idx_auth_token_blacklist_created_expires (composite)';
    RAISE NOTICE '  - idx_auth_token_blacklist_hash_only (hash, conditional)';
    RAISE NOTICE 'Created monitoring views and analysis functions';
    RAISE NOTICE 'Updated table statistics';
    RAISE NOTICE '============================================================';
END $$;