-- name: CrearMedia :exec
INSERT INTO media (id, usuario_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en)
VALUES (@id, @usuario_id, @clave_miniatura, @clave_pantalla, @ancho, @alto, @bytes, @creado_en);

-- name: MediaPorID :one
SELECT id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en
FROM media
WHERE id = @id;

-- name: AsociarMedia :many
-- Solo las del usuario que están libres o ya eran de esta receta (R9: una foto es de una receta).
UPDATE media SET
  asociado_en = CASE WHEN receta_id IS DISTINCT FROM @receta_id::uuid THEN @ahora::timestamptz ELSE asociado_en END,
  receta_id = @receta_id::uuid
WHERE id = ANY (@ids::uuid[])
  AND usuario_id = @usuario_id
  AND (receta_id IS NULL OR receta_id = @receta_id::uuid)
RETURNING id;

-- name: DesasociarMedia :exec
-- Fotos quitadas de la receta: quedan huérfanas y la limpieza las borra a las 24 h.
UPDATE media SET receta_id = NULL, asociado_en = @ahora::timestamptz
WHERE receta_id = @receta_id::uuid
  AND NOT (id = ANY (@conservar::uuid[]));

-- name: MediaHuerfanas :many
-- Usa el índice parcial media_huerfanas.
SELECT id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en
FROM media
WHERE receta_id IS NULL
  AND coalesce(asociado_en, creado_en) < @limite::timestamptz
ORDER BY coalesce(asociado_en, creado_en)
LIMIT @max;

-- name: BorrarMedia :execrows
-- Solo si sigue sin receta: si se asoció entre que se listó y ahora, no se toca.
DELETE FROM media WHERE id = @id AND receta_id IS NULL;

-- name: TransferirMedia :exec
-- Borrado de cuenta con recetas conservadas (R15): su media pasa al anónimo (media_receta).
UPDATE media SET usuario_id = @destino::uuid
WHERE receta_id = ANY (@receta_ids::uuid[]);

-- name: LiberarMediaDe :exec
-- Borrado de cuenta: toda la media que le queda al usuario (de recetas borradas ahora o
-- antes) queda sin receta y la limpieza la borra a las 24 h. Índice media_usuario.
UPDATE media SET receta_id = NULL, asociado_en = @ahora::timestamptz
WHERE usuario_id = @usuario_id AND receta_id IS NOT NULL;
