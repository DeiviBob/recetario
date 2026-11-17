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

-- name: BorrarMedia :one
-- Solo si sigue sin receta: si se asoció entre que se listó y ahora, no se toca.
-- en_uso: otra fila (una copia, Fase 8) todavía usa los archivos (media_clave_pantalla).
-- El SELECT ve la tabla de antes del DELETE, por eso excluye la propia fila.
WITH borrada AS (
  DELETE FROM media WHERE id = @id AND receta_id IS NULL
  RETURNING clave_pantalla
)
SELECT EXISTS (SELECT 1 FROM borrada)::bool AS borrada,
       EXISTS (SELECT 1 FROM media m JOIN borrada b ON m.clave_pantalla = b.clave_pantalla
               WHERE m.id <> @id)::bool AS en_uso;

-- name: DuplicarMedia :many
-- Copia de una receta (Fase 8): por cada par (original, nuevo), una fila nueva de
-- usuario_id con las mismas claves de archivo, todavía sin receta (la asocia el guardado).
-- Solo de las que siguen en la receta de origen (bloqueada FOR SHARE por la copia).
INSERT INTO media (id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en)
SELECT p.nuevo, @usuario_id, NULL, m.clave_miniatura, m.clave_pantalla, m.ancho, m.alto, m.bytes, @ahora
FROM unnest(@originales::uuid[]) WITH ORDINALITY AS o (original, n)
JOIN unnest(@nuevos::uuid[]) WITH ORDINALITY AS p (nuevo, n) ON p.n = o.n
JOIN media m ON m.id = o.original
WHERE m.receta_id = @receta_origen::uuid
RETURNING id;

-- name: TransferirMedia :exec
-- Borrado de cuenta con recetas conservadas (R15): su media pasa al anónimo (media_receta).
UPDATE media SET usuario_id = @destino::uuid
WHERE receta_id = ANY (@receta_ids::uuid[]);

-- name: LiberarMediaDe :exec
-- Borrado de cuenta: toda la media que le queda al usuario (de recetas borradas ahora o
-- antes) queda sin receta y la limpieza la borra a las 24 h. Índice media_usuario.
UPDATE media SET receta_id = NULL, asociado_en = @ahora::timestamptz
WHERE usuario_id = @usuario_id AND receta_id IS NOT NULL;
