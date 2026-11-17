-- +goose Up
-- Borrado de cuenta (ARQUITECTURA §9, Fase 7). Las dos consultas del borrado que no
-- tenían índice: liberar toda la media de un usuario (también la de recetas que ya
-- había borrado, que no están en los índices parciales de recetas) y R15 sobre las
-- copias (basada_en_usuario_id). Sin ellos serían Seq Scan con bloqueos tomados.
CREATE INDEX media_usuario ON media (usuario_id);
CREATE INDEX recetas_basada_en_usuario ON recetas (basada_en_usuario_id)
  WHERE basada_en_usuario_id IS NOT NULL;

-- +goose Down
DROP INDEX recetas_basada_en_usuario;
DROP INDEX media_usuario;
