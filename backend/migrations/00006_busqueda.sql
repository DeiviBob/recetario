-- +goose Up
-- Búsqueda pública (ARQUITECTURA §6): índices parciales solo de recetas públicas
-- vigentes. Los de 00003 incluyen las privadas, y con 2M recetas el bitmap de un
-- nombre o tag común sería ~3 veces más grande (y después se filtra igual).
CREATE INDEX recetas_nombre_trgm_publica ON recetas USING gin (nombre_busqueda gin_trgm_ops)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';
CREATE INDEX recetas_tags_publica ON recetas USING gin (tags_busqueda)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';

-- +goose Down
DROP INDEX recetas_tags_publica;
DROP INDEX recetas_nombre_trgm_publica;
