-- +goose Up
-- Copias de recetas (Fase 8, ARQUITECTURA §8): la media de una copia es una fila nueva
-- que apunta a las mismas claves de archivo que la original. La limpieza borra los
-- archivos solo si ninguna otra fila usa la clave; este índice responde esa pregunta.
-- Alcanza con clave_pantalla: las dos claves de una foto viajan siempre juntas.
CREATE INDEX media_clave_pantalla ON media (clave_pantalla);

-- +goose Down
DROP INDEX media_clave_pantalla;
