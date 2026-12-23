-- Run only against the existing local laboratory database.
BEGIN;
SELECT pg_advisory_xact_lock(540511);
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM users) THEN
  RAISE EXCEPTION 'At least one existing observer is required';
 END IF;
END $$;
INSERT INTO spectral_classes(status,name,description,image_key,video_key,pl_slope,pl_intercept,creator_id,created_at,updated_at)
SELECT 'published',
 'Цефеида F–G · тест ' || lpad(g::text,6,'0'),
 'Демонстрационная калибровка зависимости период–светимость. Синтетическая запись для проверки индексов.',
 '', '', -3.2 + ((g * 7919) % 12001)::double precision / 10000,
 -1.8 + ((g * 3571) % 14001)::double precision / 10000,
 (SELECT min(id) FROM users), now(), now()
FROM generate_series(1,110000) AS g
WHERE NOT EXISTS (SELECT 1 FROM spectral_classes s WHERE s.name='Цефеида F–G · тест ' || lpad(g::text,6,'0'));
ANALYZE spectral_classes;
COMMIT;
SELECT count(*) AS published_total, count(*) FILTER (WHERE name LIKE 'Цефеида F–G · тест %') AS demo_total FROM spectral_classes WHERE status='published';
