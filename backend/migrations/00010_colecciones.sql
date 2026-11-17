-- +goose Up
-- Colecciones (ARQUITECTURA §3 y §7, Fase 6). Cada colección es de un usuario y tiene
-- su propia visibilidad (nueva = privada). coleccion_recetas no tiene FK a recetas:
-- una receta que se borra o pasa a privada queda en la colección como "no disponible".
-- cantidad_recetas está desnormalizado: el tope de 500 se controla con la colección
-- bloqueada (SELECT … FOR UPDATE) y el listado no necesita COUNT.
CREATE TABLE colecciones (
  id               uuid PRIMARY KEY,
  usuario_id       uuid NOT NULL REFERENCES usuarios (id),
  nombre           text NOT NULL CHECK (char_length(nombre) BETWEEN 1 AND 100),
  descripcion      text NULL CHECK (descripcion IS NULL OR char_length(descripcion) BETWEEN 1 AND 1000),
  visibilidad      text NOT NULL DEFAULT 'privada' CHECK (visibilidad IN ('privada', 'publica')),
  cantidad_recetas int  NOT NULL DEFAULT 0 CHECK (cantidad_recetas BETWEEN 0 AND 500),
  creada_en        timestamptz NOT NULL,
  actualizada_en   timestamptz NOT NULL,
  version          int NOT NULL DEFAULT 1 CHECK (version >= 1),
  eliminado_en     timestamptz NULL
);

-- Mis colecciones (cursor por actualizada_en, id) y tope de 100 por usuario.
CREATE INDEX colecciones_usuario_actualizada ON colecciones (usuario_id, actualizada_en DESC, id DESC)
  WHERE eliminado_en IS NULL;
-- Colecciones públicas del perfil.
CREATE INDEX colecciones_usuario_publica ON colecciones (usuario_id, actualizada_en DESC, id DESC)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';

-- orden es contiguo 0..n-1 dentro de cada colección (lo mantiene el servicio).
CREATE TABLE coleccion_recetas (
  coleccion_id uuid NOT NULL REFERENCES colecciones (id),
  receta_id    uuid NOT NULL,
  orden        int  NOT NULL CHECK (orden >= 0),
  agregada_en  timestamptz NOT NULL,
  PRIMARY KEY (coleccion_id, receta_id)
);

-- Ítems de una colección en orden (cursor por orden).
CREATE INDEX coleccion_recetas_orden ON coleccion_recetas (coleccion_id, orden);

-- Perfil público: recetas públicas de un usuario con cursor (actualizada_en, id).
-- Reemplaza a recetas_usuario_visibilidad (00003), que no tenía id para el keyset.
CREATE INDEX recetas_usuario_publica ON recetas (usuario_id, actualizada_en DESC, id DESC)
  WHERE eliminado_en IS NULL AND visibilidad = 'publica';
DROP INDEX recetas_usuario_visibilidad;

-- +goose Down
CREATE INDEX recetas_usuario_visibilidad ON recetas (usuario_id, visibilidad, actualizada_en DESC)
  WHERE eliminado_en IS NULL;
DROP INDEX recetas_usuario_publica;
DROP TABLE coleccion_recetas;
DROP TABLE colecciones;
