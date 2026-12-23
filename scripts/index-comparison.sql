-- Temporarily drop only the two indexes introduced by this assignment.
CREATE INDEX IF NOT EXISTS idx_cepheid_published_slope ON spectral_classes (pl_slope) WHERE status = 'published';
CREATE INDEX IF NOT EXISTS idx_cepheid_published_intercept ON spectral_classes (pl_intercept) WHERE status = 'published';
ANALYZE spectral_classes;
\echo WITH INDEX
EXPLAIN (ANALYZE, BUFFERS) SELECT * FROM spectral_classes
WHERE status='published' AND pl_slope BETWEEN -3.1901 AND -3.1900 ORDER BY id LIMIT 12;
BEGIN;
DROP INDEX idx_cepheid_published_slope, idx_cepheid_published_intercept;
\echo WITHOUT INDEX
EXPLAIN (ANALYZE, BUFFERS) SELECT * FROM spectral_classes
WHERE status='published' AND pl_slope BETWEEN -3.1901 AND -3.1900 ORDER BY id LIMIT 12;
ROLLBACK;
