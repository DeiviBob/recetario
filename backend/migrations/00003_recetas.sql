-- +goose Up
-- Recetas (ARQUITECTURA §3). El agregado se guarda en una fila: ingredientes,
-- pasos, observaciones y fotos en jsonb. Las columnas *_busqueda se recalculan
-- en cada guardado con normalizar() (la misma que usa la búsqueda, Fase 5).

-- unir_palabras(text[]) = array_to_string(a, ' '). array_to_string es STABLE (en
-- general depende de la salida de cada tipo), pero sobre text[] el resultado es
-- fijo: se declara IMMUTABLE para poder usarla en la columna generada.
-- +goose StatementBegin
CREATE FUNCTION unir_palabras(a text[]) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
AS $$
  SELECT array_to_string(a, ' ')
$$;
-- +goose StatementEnd

CREATE TABLE recetas (
  id                    uuid PRIMARY KEY,
  usuario_id            uuid NOT NULL REFERENCES usuarios (id),
  visibilidad           text NOT NULL DEFAULT 'privada' CHECK (visibilidad IN ('privada', 'publica')),
  basada_en_receta_id   uuid NULL,
  basada_en_usuario_id  uuid NULL,
  nombre                text NOT NULL CHECK (nombre <> ''),
  porciones_base        int  NOT NULL CHECK (porciones_base >= 1),
  ingredientes          jsonb NOT NULL CHECK (jsonb_typeof(ingredientes) = 'array'),
  pasos                 jsonb NOT NULL CHECK (jsonb_typeof(pasos) = 'array'),
  observaciones         jsonb NOT NULL CHECK (jsonb_typeof(observaciones) = 'array'),
  fotos                 jsonb NOT NULL CHECK (jsonb_typeof(fotos) = 'array' AND jsonb_array_length(fotos) <= 10),
  tags                  text[] NOT NULL CHECK (cardinality(tags) <= 20),
  tags_busqueda         text[] NOT NULL,
  nombre_busqueda       text NOT NULL,
  ingredientes_busqueda text NOT NULL,
  doc_busqueda          tsvector GENERATED ALWAYS AS (
                          setweight(to_tsvector('spanish'::regconfig, nombre_busqueda), 'A') ||
                          setweight(to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)), 'B') ||
                          setweight(to_tsvector('spanish'::regconfig, ingredientes_busqueda), 'C')
                        ) STORED,
  creada_en             timestamptz NOT NULL,
  actualizada_en        timestamptz NOT NULL,
  version               int NOT NULL DEFAULT 1 CHECK (version >= 1),
  eliminado_en          timestamptz NULL,
  CHECK ((basada_en_receta_id IS NULL) = (basada_en_usuario_id IS NULL))
);

-- Mis recetas (cursor por actualizada_en, id) y sugerencia de tags por usuario.
CREATE INDEX recetas_usuario_actualizada ON recetas (usuario_id, actualizada_en DESC, id DESC)
  WHERE eliminado_en IS NULL;
-- Perfil público (Fase 6).
CREATE INDEX recetas_usuario_visibilidad ON recetas (usuario_id, visibilidad, actualizada_en DESC)
  WHERE eliminado_en IS NULL;
-- Búsqueda (Fase 5).
CREATE INDEX recetas_doc_publica ON recetas USING gin (doc_busqueda)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';
CREATE INDEX recetas_doc ON recetas USING gin (doc_busqueda)
  WHERE eliminado_en IS NULL;
CREATE INDEX recetas_nombre_trgm ON recetas USING gin (nombre_busqueda gin_trgm_ops)
  WHERE eliminado_en IS NULL;
CREATE INDEX recetas_tags ON recetas USING gin (tags_busqueda)
  WHERE eliminado_en IS NULL;

-- +goose Down
DROP TABLE recetas;
DROP FUNCTION unir_palabras(text[]);
