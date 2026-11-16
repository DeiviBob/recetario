-- +goose Up
-- Búsqueda pública: dentro de cada nivel, la más nueva primero (ARQUITECTURA §6 y
-- §13). Con una palabra común (decenas de miles de coincidencias) el planner recorre
-- este índice ya ordenado y corta en cuanto junta la página, en lugar de rankear
-- todas las coincidencias. También lo usa el #tag exacto con tags comunes.
CREATE INDEX recetas_publica_actualizada ON recetas (actualizada_en DESC, id DESC)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';

-- +goose Down
DROP INDEX recetas_publica_actualizada;
