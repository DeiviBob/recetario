-- +goose Up
-- Revisión de índices de la Fase 9 (pg_stat_statements sobre k6, docs/PLAN.md): estos tres
-- índices de 00003 cubren todas las recetas vigentes, privadas incluidas, y ninguna query
-- los elige. Toda query que filtra nombre_busqueda, doc_busqueda o tags_busqueda restringe
-- a visibilidad = 'publica' (y usa recetas_nombre_trgm_publica, recetas_doc_publica o
-- recetas_tags_publica, de 00003/00006, sobre exactamente esas filas) o a usuario_id (y usa
-- recetas_usuario_actualizada). Los planes con y sin ellos sobre la base de carga son
-- iguales. Ocupaban 130 MB y cada guardado de receta escribía tres GIN de más.
DROP INDEX recetas_nombre_trgm;
DROP INDEX recetas_doc;
DROP INDEX recetas_tags;

-- +goose Down
CREATE INDEX recetas_tags ON recetas USING gin (tags_busqueda)
  WHERE eliminado_en IS NULL;
CREATE INDEX recetas_doc ON recetas USING gin (doc_busqueda)
  WHERE eliminado_en IS NULL;
CREATE INDEX recetas_nombre_trgm ON recetas USING gin (nombre_busqueda gin_trgm_ops)
  WHERE eliminado_en IS NULL;
