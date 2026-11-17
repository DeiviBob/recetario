-- Informe de la prueba de carga (Fase 9): lo corre carga/correr.sh después de k6, sobre la
-- base de carga. pg_stat_statements y pg_stat_* se resetean antes de la corrida medida.
\pset footer off
\echo '== Top 10 queries por tiempo total (pg_stat_statements)'
SELECT round(total_exec_time::numeric, 0) AS total_ms, calls,
       round(mean_exec_time::numeric, 3) AS media_ms, round(max_exec_time::numeric, 1) AS max_ms,
       round((100 * shared_blks_hit / nullif(shared_blks_hit + shared_blks_read, 0))::numeric, 1) AS cache_pct,
       left(regexp_replace(query, '\s+', ' ', 'g'), 140) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
ORDER BY total_exec_time DESC LIMIT 10;

\echo '== Top 10 por tiempo medio (con al menos 50 llamadas)'
SELECT round(mean_exec_time::numeric, 3) AS media_ms, calls, round(max_exec_time::numeric, 1) AS max_ms,
       left(regexp_replace(query, '\s+', ' ', 'g'), 140) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database()) AND calls >= 50
ORDER BY mean_exec_time DESC LIMIT 10;

\echo '== Índices sin uso durante la corrida'
SELECT relname AS tabla, indexrelname AS indice, pg_size_pretty(pg_relation_size(indexrelid)) AS tamano
FROM pg_stat_user_indexes WHERE idx_scan = 0
ORDER BY pg_relation_size(indexrelid) DESC;

\echo '== Índices usados'
SELECT relname AS tabla, indexrelname AS indice, idx_scan, idx_tup_read
FROM pg_stat_user_indexes WHERE idx_scan > 0 ORDER BY idx_scan DESC;

\echo '== Tablas: lecturas secuenciales vs por índice'
SELECT relname AS tabla, seq_scan, seq_tup_read, idx_scan, n_live_tup
FROM pg_stat_user_tables ORDER BY seq_tup_read DESC LIMIT 10;
