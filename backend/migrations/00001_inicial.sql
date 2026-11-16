-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- normalizar(text) = lower(unaccent(text)), IMMUTABLE para poder indexarla.
-- unaccent(text) a secas es STABLE porque depende del search_path; con el
-- diccionario y el esquema explícitos el resultado es fijo.
-- +goose StatementBegin
CREATE FUNCTION normalizar(t text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
AS $$
  SELECT lower(public.unaccent('public.unaccent'::regdictionary, t))
$$;
-- +goose StatementEnd

CREATE TABLE usuarios (
  id            uuid PRIMARY KEY,
  -- Sin '@' y siempre en minúsculas (lo garantiza el CHECK; el dominio es la fuente de la regla).
  nick          text NOT NULL UNIQUE CHECK (nick ~ '^[a-z0-9_]{3,30}$'),
  -- NULL = no puede ingresar (anónimo / eliminado).
  password_hash text NULL,
  creado_en     timestamptz NOT NULL DEFAULT now(),
  eliminado_en  timestamptz NULL
);

-- Búsqueda de usuarios por nick (Fase 5).
CREATE INDEX usuarios_nick_trgm ON usuarios USING gin (nick gin_trgm_ops)
  WHERE eliminado_en IS NULL;

-- Autor que reemplaza a los usuarios que borran su cuenta conservando recetas públicas.
INSERT INTO usuarios (id, nick, password_hash)
VALUES ('00000000-0000-7000-8000-000000000000', 'anonimo', NULL);

-- +goose Down
DROP TABLE usuarios;
DROP FUNCTION normalizar(text);
DROP EXTENSION IF EXISTS pg_trgm;
DROP EXTENSION IF EXISTS unaccent;
