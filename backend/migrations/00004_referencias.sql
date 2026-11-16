-- +goose Up
-- Referencias entre recetas (spec §2, ARQUITECTURA §3): derivado de los
-- [[id|texto]] de cada receta, se reescribe entero en cada guardado.
-- referenciada_id no tiene FK: puede apuntar a una receta borrada o que dejó de
-- ser visible (se muestra como "receta no disponible", R7/R8).
CREATE TABLE receta_referencias (
  receta_id       uuid NOT NULL REFERENCES recetas (id) ON DELETE CASCADE,
  referenciada_id uuid NOT NULL,
  PRIMARY KEY (receta_id, referenciada_id),
  CHECK (receta_id <> referenciada_id)  -- R5
);

-- "Usada en" y R7: por receta referenciada, keyset sobre receta_id.
CREATE INDEX receta_referencias_referenciada ON receta_referencias (referenciada_id, receta_id);

-- +goose Down
DROP TABLE receta_referencias;
