-- Ids reales de la base de carga para k6 (carga/app.js). Lo corre carga/correr.sh antes de
-- resetear pg_stat_statements, así que estas consultas no cuentan en el informe.
SELECT json_build_object(
  'publicas', (SELECT json_agg(id) FROM (
      SELECT id FROM recetas TABLESAMPLE SYSTEM (1)
      WHERE visibilidad = 'publica' AND eliminado_en IS NULL LIMIT 3000) x),
  -- Las más usadas primero: masUsadas[0] es la base que usan decenas de miles.
  'masUsadas', (SELECT json_agg(referenciada_id ORDER BY n DESC) FROM (
      SELECT rr.referenciada_id, count(*) AS n
      FROM receta_referencias rr
      JOIN recetas r ON r.id = rr.referenciada_id AND r.eliminado_en IS NULL AND r.visibilidad = 'publica'
      GROUP BY 1 ORDER BY n DESC LIMIT 20) x),
  'colecciones', (SELECT json_agg(id) FROM (
      SELECT id FROM colecciones WHERE visibilidad = 'publica' AND eliminado_en IS NULL
      ORDER BY random() LIMIT 1000) x),
  'nicks', (SELECT json_agg(nick) FROM (
      SELECT nick FROM usuarios TABLESAMPLE SYSTEM (5)
      WHERE eliminado_en IS NULL AND password_hash IS NOT NULL LIMIT 1000) x)
);
