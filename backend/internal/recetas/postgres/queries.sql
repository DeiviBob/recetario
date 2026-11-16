-- name: CrearReceta :exec
INSERT INTO recetas (
  id, usuario_id, visibilidad, nombre, porciones_base,
  ingredientes, pasos, observaciones, fotos, tags,
  tags_busqueda, nombre_busqueda, ingredientes_busqueda,
  creada_en, actualizada_en, version
) VALUES (
  @id, @usuario_id, 'privada', @nombre, @porciones_base,
  @ingredientes, @pasos, @observaciones, @fotos, @tags::text[],
  ARRAY(SELECT normalizar(t) FROM unnest(@tags::text[]) WITH ORDINALITY AS x (t, n) ORDER BY n),
  normalizar(@nombre), normalizar(@ingredientes_busqueda::text),
  @creada_en, @creada_en, 1
);

-- name: RecetaPorID :one
SELECT id, usuario_id, visibilidad, basada_en_receta_id, basada_en_usuario_id,
       nombre, porciones_base, ingredientes, pasos, observaciones, fotos, tags,
       creada_en, actualizada_en, version
FROM recetas
WHERE id = @id AND eliminado_en IS NULL;

-- name: ActualizarReceta :one
-- R13: solo actualiza si la versión coincide. 0 filas → conflicto (o ya no existe).
UPDATE recetas SET
  nombre = @nombre,
  porciones_base = @porciones_base,
  ingredientes = @ingredientes,
  pasos = @pasos,
  observaciones = @observaciones,
  fotos = @fotos,
  tags = @tags::text[],
  tags_busqueda = ARRAY(SELECT normalizar(t) FROM unnest(@tags::text[]) WITH ORDINALITY AS x (t, n) ORDER BY n),
  nombre_busqueda = normalizar(@nombre),
  ingredientes_busqueda = normalizar(@ingredientes_busqueda::text),
  actualizada_en = @actualizada_en,
  version = version + 1
WHERE id = @id AND version = @version AND eliminado_en IS NULL
RETURNING version;

-- name: CambiarVisibilidad :one
UPDATE recetas SET
  visibilidad = @visibilidad,
  actualizada_en = @actualizada_en,
  version = version + 1
WHERE id = @id AND version = @version AND eliminado_en IS NULL
RETURNING version;

-- name: EliminarReceta :execrows
UPDATE recetas SET eliminado_en = @eliminado_en::timestamptz
WHERE id = @id AND eliminado_en IS NULL;

-- name: ListarRecetasDeUsuario :many
-- Keyset sobre (actualizada_en, id) con el índice recetas_usuario_actualizada.
-- La primera página pasa un cursor "infinito" (sin OR: así el índice acota el rango).
SELECT id, nombre, visibilidad, porciones_base, tags, actualizada_en
FROM recetas
WHERE usuario_id = @usuario_id
  AND eliminado_en IS NULL
  AND (actualizada_en, id) < (@cursor_actualizada::timestamptz, @cursor_id::uuid)
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: TagsDeUsuario :many
-- Sugerencias: tags que el usuario ya usó, los más usados primero.
-- El prefijo llega normalizado como tag (sin % ni _), así que no hace falta escaparlo para LIKE.
SELECT t.tag::text AS tag
FROM recetas r, unnest(r.tags) AS t (tag)
WHERE r.usuario_id = @usuario_id
  AND r.eliminado_en IS NULL
  AND normalizar(t.tag) LIKE normalizar(@prefijo::text) || '%'
GROUP BY t.tag
ORDER BY count(*) DESC, t.tag
LIMIT @limite;
