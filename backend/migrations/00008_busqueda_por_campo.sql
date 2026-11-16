-- +goose Up
-- Búsqueda por campo (primera opción de ARQUITECTURA §6, sin reescribir la tabla):
-- índices GIN de expresión sobre el tsvector del nombre y el de los tags. Filtrar
-- doc_busqueda por peso (:A, :B) no tiene estadística propia (el planner veía
-- "cebolla" en el nombre de 255k recetas porque está en sus ingredientes) y una
-- palabra que no aparece en ningún nombre recorría todas las públicas (1,5 s).
-- Postgres junta estadísticas de las expresiones indexadas: con estos índices
-- estima bien cada nivel.
CREATE INDEX recetas_nombre_ts_publica ON recetas USING gin (to_tsvector('spanish'::regconfig, nombre_busqueda))
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';
CREATE INDEX recetas_tags_ts_publica ON recetas USING gin (to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)))
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';

-- +goose Down
DROP INDEX recetas_tags_ts_publica;
DROP INDEX recetas_nombre_ts_publica;
