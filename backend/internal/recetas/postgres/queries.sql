-- name: CrearReceta :exec
INSERT INTO recetas (
  id, usuario_id, visibilidad, nombre, porciones_base,
  ingredientes, pasos, observaciones, fotos, tags,
  tags_busqueda, nombre_busqueda, ingredientes_busqueda,
  creada_en, actualizada_en, version, basada_en_receta_id, basada_en_usuario_id
) VALUES (
  @id, @usuario_id, 'privada', @nombre, @porciones_base,
  @ingredientes, @pasos, @observaciones, @fotos, @tags::text[],
  ARRAY(SELECT normalizar(t) FROM unnest(@tags::text[]) WITH ORDINALITY AS x (t, n) ORDER BY n),
  normalizar(@nombre), normalizar(@ingredientes_busqueda::text),
  @creada_en, @creada_en, 1, sqlc.narg(basada_en_receta_id)::uuid, sqlc.narg(basada_en_usuario_id)::uuid
);

-- name: RecetaPorIDParaCopiar :one
-- La copia (Fase 8) la lee con FOR SHARE: una edición, un cambio de visibilidad o un
-- borrado simultáneos esperan, así que sus fotos no cambian mientras se duplican.
SELECT id, usuario_id, visibilidad, basada_en_receta_id, basada_en_usuario_id,
       nombre, porciones_base, ingredientes, pasos, observaciones, fotos, tags,
       creada_en, actualizada_en, version
FROM recetas
WHERE id = @id AND eliminado_en IS NULL
FOR SHARE;

-- name: RecetaPorID :one
SELECT id, usuario_id, visibilidad, basada_en_receta_id, basada_en_usuario_id,
       nombre, porciones_base, ingredientes, pasos, observaciones, fotos, tags,
       creada_en, actualizada_en, version
FROM recetas
WHERE id = @id AND eliminado_en IS NULL;

-- name: ActualizarReceta :one
-- R13: solo actualiza si la versión coincide. 0 filas → conflicto (o ya no existe, o ya no
-- es del usuario: el borrado de cuenta la pasó a anonimo sin subir version, R12/§9).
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
WHERE id = @id AND usuario_id = @usuario_id AND version = @version AND eliminado_en IS NULL
RETURNING version;

-- name: CambiarVisibilidad :one
UPDATE recetas SET
  visibilidad = @visibilidad,
  actualizada_en = @actualizada_en,
  version = version + 1
WHERE id = @id AND usuario_id = @usuario_id AND version = @version AND eliminado_en IS NULL
RETURNING version;

-- name: EliminarReceta :execrows
-- Con usuario_id: si el borrado de cuenta la anonimizó mientras tanto, no se toca (R12).
UPDATE recetas SET eliminado_en = @eliminado_en::timestamptz
WHERE id = @id AND usuario_id = @usuario_id AND eliminado_en IS NULL;

-- name: ListarRecetasDeUsuario :many
-- Keyset sobre (actualizada_en, id) con el índice recetas_usuario_actualizada.
-- La primera página pasa un cursor "infinito" (sin OR: así el índice acota el rango).
SELECT id, nombre, visibilidad, porciones_base, tags, actualizada_en,
       -- Portada = mediaId de la primera foto; '' si no tiene (sqlc no infiere nulos acá).
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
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

-- name: BorrarReferencias :exec
DELETE FROM receta_referencias WHERE receta_id = @receta_id;

-- name: InsertarReferencias :exec
INSERT INTO receta_referencias (receta_id, referenciada_id)
SELECT @receta_id, unnest(@ids::uuid[]);

-- name: ReferenciasGuardadas :many
SELECT referenciada_id FROM receta_referencias WHERE receta_id = @receta_id;

-- name: VisiblesPara :many
-- De los ids pedidos, los que el viewer puede ver (propios o públicos, no borrados).
-- Sin sesión, viewer = uuid nulo (ninguna receta es de ese usuario).
SELECT id, nombre
FROM recetas
WHERE id = ANY (@ids::uuid[])
  AND eliminado_en IS NULL
  AND (visibilidad = 'publica' OR usuario_id = @viewer);

-- name: CicloDesde :one
-- R6: el camino más corto que vuelve a la receta (profundidad máx. 10, ARQUITECTURA §5).
-- La CTE se evalúa en anchura: los primeros 5000 caminos son los más cortos. Si el
-- tope se agota sin encontrar ciclo no hay aviso (es un aviso, no bloquea el guardado).
-- Una receta borrada no continúa el camino. Cada salto usa la PK (receta_id, …).
WITH RECURSIVE camino (id, ruta) AS (
  SELECT rr.referenciada_id, ARRAY[@receta_id::uuid, rr.referenciada_id]
  FROM receta_referencias rr
  WHERE rr.receta_id = @receta_id
  UNION ALL
  SELECT siguiente.referenciada_id, camino.ruta || siguiente.referenciada_id
  FROM camino
  JOIN recetas intermedia ON intermedia.id = camino.id AND intermedia.eliminado_en IS NULL
  JOIN receta_referencias siguiente ON siguiente.receta_id = camino.id
  WHERE camino.id <> @receta_id
    AND cardinality(camino.ruta) <= 10
    AND NOT siguiente.referenciada_id = ANY (camino.ruta[2:])
),
explorados AS (SELECT id, ruta FROM camino LIMIT 5000)
SELECT ruta::uuid[] AS ruta
FROM explorados
WHERE id = @receta_id::uuid
ORDER BY cardinality(ruta)
LIMIT 1;

-- name: UsadaEnPagina :many
-- "Usada en": recetas visibles para el viewer que referencian a @referenciada_id,
-- de la más nueva a la más vieja (UUIDv7), keyset con el índice receta_referencias_referenciada.
SELECT r.id, r.nombre, r.usuario_id
FROM receta_referencias rr
JOIN recetas r ON r.id = rr.receta_id
WHERE rr.referenciada_id = @referenciada_id
  AND rr.receta_id < @cursor_id::uuid
  AND r.eliminado_en IS NULL
  AND (r.visibilidad = 'publica' OR r.usuario_id = @viewer)
ORDER BY rr.receta_id DESC
LIMIT @limite;

-- name: ContarUsadaEn :one
-- R7: cuántas recetas no borradas la usan, separadas en visibles / ocultas para el viewer,
-- contando hasta @tope en cada una (el servicio pide tope + 1 para saber si hay "más de").
-- Sin tope, una base que usan 90k recetas tardaba 120 ms (Fase 5). excluir_usuario (o uuid
-- nulo) saca las de ese usuario (al pasar a privada, las del dueño no cuentan).
SELECT
  (SELECT count(*) FROM (
     SELECT 1 FROM receta_referencias rv JOIN recetas recv ON recv.id = rv.receta_id
     WHERE rv.referenciada_id = @referenciada_id AND recv.eliminado_en IS NULL AND recv.usuario_id <> @excluir_usuario
       AND (recv.visibilidad = 'publica' OR recv.usuario_id = @viewer)
     LIMIT @tope::int) AS v)::int AS visibles,
  (SELECT count(*) FROM (
     SELECT 1 FROM receta_referencias ro JOIN recetas reco ON reco.id = ro.receta_id
     WHERE ro.referenciada_id = @referenciada_id AND reco.eliminado_en IS NULL AND reco.usuario_id <> @excluir_usuario
       AND NOT (reco.visibilidad = 'publica' OR reco.usuario_id = @viewer)
     LIMIT @tope::int) AS o)::int AS ocultas;

-- name: UsadaEnVisibles :many
-- Las primeras (más nuevas) de ContarUsadaEn que el viewer puede ver, para el 409 receta_en_uso.
SELECT r.id, r.nombre
FROM receta_referencias rr
JOIN recetas r ON r.id = rr.receta_id
WHERE rr.referenciada_id = @referenciada_id
  AND r.eliminado_en IS NULL
  AND r.usuario_id <> @excluir_usuario
  AND (r.visibilidad = 'publica' OR r.usuario_id = @viewer)
ORDER BY rr.receta_id DESC
LIMIT @limite;

-- name: ReferenciablesPropias :many
-- Autocompletado de [[ con q corto: solo mis recetas (índice recetas_usuario_actualizada).
-- @patron ya viene normalizado y con % _ \ escapados.
SELECT id, nombre, usuario_id
FROM recetas
WHERE usuario_id = @usuario_id
  AND eliminado_en IS NULL
  AND id <> @excluir
  AND nombre_busqueda LIKE '%' || normalizar(@patron::text) || '%'
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: ReferenciablesPublicasVentana :many
-- Autocompletado de [[ (q de 3+ caracteres), públicas de otros: entre las @ventana más
-- nuevas (recetas_publica_actualizada, ya ordenado), como la búsqueda (Fase 5). Si junta
-- @limite son exactamente las más nuevas que coinciden; si no, ReferenciablesPublicasIndice.
SELECT r.id, r.nombre, r.usuario_id
FROM (SELECT * FROM recetas
      WHERE eliminado_en IS NULL AND visibilidad = 'publica'
      ORDER BY actualizada_en DESC, id DESC
      LIMIT @ventana::int) r
WHERE r.nombre_busqueda LIKE '%' || normalizar(@patron::text) || '%'
  AND r.usuario_id <> @usuario_id::uuid
  AND r.id <> @excluir::uuid
ORDER BY r.actualizada_en DESC, r.id DESC
LIMIT @limite::int;

-- name: ReferenciablesPublicasIndice :many
-- Lo mismo por recetas_nombre_trgm_publica (el repositorio fuerza el bitmap scan).
SELECT id, nombre, usuario_id
FROM recetas
WHERE eliminado_en IS NULL AND visibilidad = 'publica'
  AND nombre_busqueda LIKE '%' || normalizar(@patron::text) || '%'
  AND usuario_id <> @usuario_id
  AND id <> @excluir
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: ListarPublicasDeUsuario :many
-- Perfil público (Fase 6): keyset sobre (actualizada_en, id) con el índice parcial
-- recetas_usuario_publica. Mismo cursor "infinito" que ListarRecetasDeUsuario.
SELECT id, nombre, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE usuario_id = @usuario_id
  AND eliminado_en IS NULL
  AND visibilidad = 'publica'
  AND (actualizada_en, id) < (@cursor_actualizada::timestamptz, @cursor_id::uuid)
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: ContarPublicasDeUsuario :one
-- Cantidad del perfil: index-only sobre recetas_usuario_publica (un usuario tiene cientos).
SELECT count(*)::int AS cantidad
FROM recetas
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL AND visibilidad = 'publica';

-- name: ResumenesVisibles :many
-- Para las colecciones: de los ids pedidos, los que el viewer puede ver (propios o
-- públicos, no borrados), con lo que muestra una tarjeta. Búsqueda por PK.
SELECT id, usuario_id, nombre, porciones_base, tags,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE id = ANY (@ids::uuid[])
  AND eliminado_en IS NULL
  AND (visibilidad = 'publica' OR usuario_id = @viewer);

-- name: ContarVigentesDeUsuario :one
-- Tope de recetas por usuario (ARQUITECTURA §5): cuenta hasta @tope sobre
-- recetas_usuario_actualizada (index-only); no hace falta saber cuántas más hay.
SELECT count(*)::int AS cantidad
FROM (SELECT 1 FROM recetas WHERE usuario_id = @usuario_id AND eliminado_en IS NULL LIMIT @tope::int) t;

-- name: BloquearRecetasDeCuenta :exec
-- Borrado de cuenta (ARQUITECTURA §9): bloquea, en orden de id, las vigentes del usuario
-- y las copias de sus recetas (R15). Con un solo orden global, dos borrados de cuenta
-- con copias cruzadas no se bloquean mutuamente. recetas_usuario_actualizada +
-- recetas_basada_en_usuario (BitmapOr).
SELECT id FROM recetas
WHERE (usuario_id = @usuario_id AND eliminado_en IS NULL) OR basada_en_usuario_id = @usuario_id
ORDER BY id
FOR UPDATE;

-- name: AnonimizarPublicas :many
-- R15: las públicas vigentes pasan al autor anónimo. Sin tocar actualizada_en ni version
-- (no suben en la búsqueda, que ordena por la más nueva).
UPDATE recetas SET usuario_id = @anonimo
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL AND visibilidad = 'publica'
RETURNING id;

-- name: ReasignarBasadaEn :exec
-- R15: ninguna copia sigue mostrando el id del usuario eliminado (también las borradas).
UPDATE recetas SET basada_en_usuario_id = @anonimo
WHERE basada_en_usuario_id = @usuario_id;

-- name: EliminarVigentesDeUsuario :exec
-- Soft delete del resto (privadas, o todas sin conservar).
UPDATE recetas SET eliminado_en = @eliminado_en::timestamptz
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL;
