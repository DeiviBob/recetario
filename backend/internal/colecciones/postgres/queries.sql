-- Colecciones (ARQUITECTURA §7, Fase 6). Toda lectura filtra eliminado_en IS NULL.

-- name: BloquearUsuario :many
-- Serializa las altas de colecciones de un usuario (tope de 100). FOR NO KEY UPDATE no
-- choca con el FOR KEY SHARE que toman las FK de recetas o sesiones al insertar. Si hay
-- un borrado de cuenta en curso, espera y después no encuentra fila (cuenta eliminada).
SELECT id FROM usuarios WHERE id = @usuario_id AND eliminado_en IS NULL FOR NO KEY UPDATE;

-- name: ContarColeccionesDeUsuario :one
-- Index-only sobre colecciones_usuario_actualizada.
SELECT count(*)::int AS cantidad
FROM colecciones
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL;

-- name: CrearColeccion :exec
INSERT INTO colecciones (id, usuario_id, nombre, descripcion, creada_en, actualizada_en)
VALUES (@id, @usuario_id, @nombre, sqlc.narg(descripcion), @ahora, @ahora);

-- name: ColeccionPorID :one
SELECT id, usuario_id, nombre, descripcion, visibilidad, cantidad_recetas,
       creada_en, actualizada_en, version
FROM colecciones
WHERE id = @id AND eliminado_en IS NULL;

-- name: BloquearColeccion :one
-- Agregar, quitar y mover se serializan por colección: tocan el orden contiguo y
-- cantidad_recetas (ARQUITECTURA §7).
SELECT id, usuario_id, nombre, descripcion, visibilidad, cantidad_recetas,
       creada_en, actualizada_en, version
FROM colecciones
WHERE id = @id AND eliminado_en IS NULL
FOR UPDATE;

-- name: ActualizarColeccion :one
-- R13: solo si la versión coincide. 0 filas → conflicto (o ya no existe).
UPDATE colecciones
SET nombre = @nombre, descripcion = sqlc.narg(descripcion), visibilidad = @visibilidad,
    actualizada_en = @ahora, version = version + 1
WHERE id = @id AND version = @version AND eliminado_en IS NULL
RETURNING version;

-- name: EliminarColeccion :execrows
UPDATE colecciones SET eliminado_en = @ahora::timestamptz
WHERE id = @id AND eliminado_en IS NULL;

-- name: TocarColeccion :exec
-- Cambio de contenido: ajusta la cantidad y la sube en "mis colecciones". No cambia version.
UPDATE colecciones
SET cantidad_recetas = cantidad_recetas + @delta::int, actualizada_en = @ahora
WHERE id = @id;

-- name: ListarColeccionesDeUsuario :many
-- Mis colecciones: keyset sobre (actualizada_en, id) con colecciones_usuario_actualizada.
-- contiene_receta usa la PK de coleccion_recetas (uuid nulo = no se pidió).
SELECT c.id, c.usuario_id, c.nombre, c.descripcion, c.visibilidad, c.cantidad_recetas,
       c.creada_en, c.actualizada_en, c.version,
       EXISTS (SELECT 1 FROM coleccion_recetas cr
               WHERE cr.coleccion_id = c.id AND cr.receta_id = @receta_id) AS contiene_receta
FROM colecciones c
WHERE c.usuario_id = @usuario_id
  AND c.eliminado_en IS NULL
  AND (c.actualizada_en, c.id) < (@cursor_actualizada::timestamptz, @cursor_id::uuid)
ORDER BY c.actualizada_en DESC, c.id DESC
LIMIT @limite;

-- name: ListarPublicasDeUsuario :many
-- Perfil: lo mismo, solo públicas, con colecciones_usuario_publica.
SELECT id, usuario_id, nombre, descripcion, visibilidad, cantidad_recetas,
       creada_en, actualizada_en, version
FROM colecciones
WHERE usuario_id = @usuario_id
  AND eliminado_en IS NULL
  AND visibilidad = 'publica'
  AND (actualizada_en, id) < (@cursor_actualizada::timestamptz, @cursor_id::uuid)
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: ContarPublicasDeUsuario :one
SELECT count(*)::int AS cantidad
FROM colecciones
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL AND visibilidad = 'publica';

-- name: OrdenDeReceta :one
SELECT orden FROM coleccion_recetas
WHERE coleccion_id = @coleccion_id AND receta_id = @receta_id;

-- name: InsertarItem :exec
INSERT INTO coleccion_recetas (coleccion_id, receta_id, orden, agregada_en)
VALUES (@coleccion_id, @receta_id, @orden, @agregada_en);

-- name: BorrarItem :one
DELETE FROM coleccion_recetas
WHERE coleccion_id = @coleccion_id AND receta_id = @receta_id
RETURNING orden;

-- name: CompactarOrden :exec
-- Después de quitar: las que estaban detrás suben un lugar (orden sigue contiguo).
UPDATE coleccion_recetas SET orden = orden - 1
WHERE coleccion_id = @coleccion_id AND orden > @orden;

-- name: MoverItem :exec
-- La receta pasa de desde a hasta y las del medio se corren un lugar hacia el hueco.
UPDATE coleccion_recetas
SET orden = CASE
              WHEN receta_id = @receta_id THEN @hasta::int
              WHEN @desde::int < @hasta::int THEN orden - 1
              ELSE orden + 1
            END
WHERE coleccion_id = @coleccion_id
  AND orden BETWEEN LEAST(@desde::int, @hasta::int) AND GREATEST(@desde::int, @hasta::int);

-- name: ListarItems :many
-- Keyset por orden con coleccion_recetas_orden. Primera página: despues_de = -1.
SELECT receta_id, orden
FROM coleccion_recetas
WHERE coleccion_id = @coleccion_id AND orden > @despues_de
ORDER BY orden
LIMIT @limite;

-- name: EliminarColeccionesDe :exec
-- Borrado de cuenta (ARQUITECTURA §9): todas sus colecciones (≤ 100, colecciones_usuario_actualizada).
UPDATE colecciones SET eliminado_en = @eliminado_en::timestamptz
WHERE usuario_id = @usuario_id AND eliminado_en IS NULL;
