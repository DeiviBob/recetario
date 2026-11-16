-- name: CrearUsuario :exec
INSERT INTO usuarios (id, nick, password_hash, creado_en)
VALUES ($1, $2, $3, $4);

-- Para ingresar: solo cuentas vigentes. La unique de nick hace de índice.
-- name: UsuarioPorNick :one
SELECT id, nick, password_hash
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
