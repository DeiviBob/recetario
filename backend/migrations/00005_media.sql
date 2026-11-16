-- +goose Up
-- Fotos (ARQUITECTURA §8, spec R9). Solo se guardan las versiones re-codificadas
-- (miniatura y pantalla) sin metadatos: el original no (trae EXIF/GPS, §13).
-- receta_id NULL = subida y todavía no asociada (o quitada de su receta).
-- asociado_en registra el último cambio de asociación: la limpieza borra las que
-- llevan más de 24 h sin receta, contando desde ahí (o desde creado_en).
CREATE TABLE media (
  id              uuid PRIMARY KEY,
  usuario_id      uuid NOT NULL REFERENCES usuarios (id),
  receta_id       uuid NULL REFERENCES recetas (id),
  clave_miniatura text NOT NULL,
  clave_pantalla  text NOT NULL,
  ancho           int  NOT NULL CHECK (ancho > 0),
  alto            int  NOT NULL CHECK (alto > 0),
  bytes           int  NOT NULL CHECK (bytes > 0),
  creado_en       timestamptz NOT NULL,
  asociado_en     timestamptz NULL
);

-- Asociar / desasociar las fotos de una receta.
CREATE INDEX media_receta ON media (receta_id) WHERE receta_id IS NOT NULL;
-- Limpieza de huérfanas (tarea horaria).
CREATE INDEX media_huerfanas ON media ((coalesce(asociado_en, creado_en))) WHERE receta_id IS NULL;

-- +goose Down
DROP TABLE media;
