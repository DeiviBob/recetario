-- +goose Up
-- Sesiones opacas (ARQUITECTURA §4). El token vive solo en la cookie; acá se
-- guarda su SHA-256. Vence a los 30 días sin uso y como máximo a los 365 días de creada.
CREATE TABLE sesiones (
  token_hash    bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
  usuario_id    uuid NOT NULL REFERENCES usuarios (id),
  creada_en     timestamptz NOT NULL,
  expira_en     timestamptz NOT NULL,
  ultimo_uso_en timestamptz NOT NULL,
  CHECK (expira_en <= creada_en + interval '365 days')
);

-- Cerrar todas las sesiones de un usuario (borrado de cuenta, limpieza al ingresar).
CREATE INDEX sesiones_usuario_id ON sesiones (usuario_id);

-- +goose Down
DROP TABLE sesiones;
