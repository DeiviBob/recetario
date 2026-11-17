-- name: CrearUsuario :exec
INSERT INTO usuarios (id, nick, password_hash, creado_en)
VALUES ($1, $2, $3, $4);

-- Para ingresar: solo cuentas vigentes. La unique de nick hace de índice.
-- name: UsuarioPorNick :one
SELECT id, nick, password_hash, es_sistema
FROM usuarios
WHERE nick = $1 AND eliminado_en IS NULL;

-- name: UsuarioPorID :one
SELECT id, nick
FROM usuarios
WHERE id = $1 AND eliminado_en IS NULL;

-- Autor visible de una receta: incluye cuentas eliminadas (se muestran como @anonimo).
-- name: AutorPorID :one
SELECT nick, (eliminado_en IS NOT NULL)::boolean AS eliminado
FROM usuarios
WHERE id = $1;

-- Lo mismo para varios autores a la vez (listados de recetas).
-- name: AutoresPorIDs :many
SELECT id, nick, (eliminado_en IS NOT NULL)::boolean AS eliminado
FROM usuarios
WHERE id = ANY (@ids::uuid[]);

-- name: CrearSesion :exec
INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
VALUES ($1, $2, $3, $4, $3);

-- Búsqueda por PK. Una sesión vale si no venció (30 días deslizantes), no pasó
-- el tope absoluto de 365 días y el usuario no está eliminado.
-- name: SesionVigente :one
SELECT s.usuario_id, u.nick, s.creada_en, s.expira_en, s.ultimo_uso_en
FROM sesiones s
JOIN usuarios u ON u.id = s.usuario_id
WHERE s.token_hash = sqlc.arg(token_hash)
  AND s.expira_en > sqlc.arg(ahora)
  AND s.creada_en > sqlc.arg(ahora)::timestamptz - interval '365 days'
  AND u.eliminado_en IS NULL;

-- name: TocarSesion :exec
UPDATE sesiones
SET ultimo_uso_en = sqlc.arg(ahora), expira_en = sqlc.arg(expira_en)
WHERE token_hash = sqlc.arg(token_hash);

-- name: BorrarSesion :exec
DELETE FROM sesiones WHERE token_hash = $1;

-- Usa el índice (usuario_id): se llama al ingresar para no acumular vencidas.
-- name: BorrarSesionesVencidas :exec
DELETE FROM sesiones
WHERE usuario_id = sqlc.arg(usuario_id)
  AND (expira_en <= sqlc.arg(ahora)
       OR creada_en <= sqlc.arg(ahora)::timestamptz - interval '365 days');

-- Barrido global (tarea de fondo, cada hora): un lote por llamada, por el índice
-- sesiones_expira_en. Solo expira_en: el CHECK de la tabla ya cubre el tope de 365 días
-- (expira_en <= creada_en + 365 días), y un OR con creada_en no usaría el índice.
-- = ANY(ARRAY(…)) y no IN (…): con IN el planner hacía un semi join por hash con Seq Scan
-- de toda la tabla; así el lote se borra por la PK.
-- name: BarrerSesionesVencidas :execrows
DELETE FROM sesiones
WHERE token_hash = ANY (ARRAY(
  SELECT v.token_hash FROM sesiones v
  WHERE v.expira_en <= sqlc.arg(ahora)
  LIMIT sqlc.arg(lote)
));

-- Borrado de cuenta (ARQUITECTURA §9): el hash para verificar la contraseña antes de
-- abrir la transacción (argon2 no corre con bloqueos tomados).
-- name: HashPorID :one
SELECT password_hash, es_sistema
FROM usuarios
WHERE id = $1 AND eliminado_en IS NULL;

-- Plazo para esperar bloqueos en la transacción del borrado (SET LOCAL lock_timeout).
-- name: FijarPlazoBloqueo :exec
SELECT set_config('lock_timeout', sqlc.arg(plazo)::text, true);

-- Primer bloqueo del borrado. FOR UPDATE (y no NO KEY UPDATE) choca también con el
-- KEY SHARE de las FK: un INSERT en curso que apunta al usuario termina antes o espera.
-- name: BloquearParaEliminar :one
SELECT password_hash
FROM usuarios
WHERE id = $1 AND eliminado_en IS NULL AND NOT es_sistema
FOR UPDATE;

-- name: MarcarEliminado :exec
UPDATE usuarios SET eliminado_en = sqlc.arg(ahora), password_hash = NULL
WHERE id = sqlc.arg(id);

-- Usa el índice (usuario_id).
-- name: BorrarSesionesDe :exec
DELETE FROM sesiones WHERE usuario_id = $1;

-- Para las altas de recetas (tope por usuario y carrera con el borrado): serializa las
-- altas del usuario y espera a un borrado en curso; después de esperarlo no encuentra fila.
-- Devuelve el tope de recetas de la cuenta (NULL = sin tope, solo cuentas de sistema).
-- name: BloquearVigente :one
SELECT tope_recetas FROM usuarios WHERE id = $1 AND eliminado_en IS NULL FOR NO KEY UPDATE;

-- Cuenta de sistema (cmd/cuenta-sistema, ARQUITECTURA §13.38): sin tope de recetas.
-- name: CrearUsuarioSistema :exec
INSERT INTO usuarios (id, nick, password_hash, creado_en, es_sistema, tope_recetas)
VALUES ($1, $2, $3, $4, true, NULL);

-- Incluye cuentas eliminadas: el nick de una cuenta eliminada no se libera.
-- name: EstadoDeNick :one
SELECT es_sistema, (eliminado_en IS NOT NULL)::boolean AS eliminado
FROM usuarios
WHERE nick = $1;

-- name: CambiarHashSistema :one
UPDATE usuarios SET password_hash = $2
WHERE nick = $1 AND es_sistema AND eliminado_en IS NULL
RETURNING id;
