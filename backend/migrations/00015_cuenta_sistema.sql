-- +goose Up
-- Cuenta de sistema (@recetario, catálogo de plantillas; ARQUITECTURA §13.38). es_sistema
-- marca la cuenta oficial: no se puede borrar (403 cuenta_sistema) y el perfil lo muestra.
-- tope_recetas es el tope de recetas vigentes de la cuenta (recetas.bloquearAlta); NULL =
-- sin tope, y solo una cuenta de sistema puede no tenerlo (el tope acota lo que bloquea y
-- escribe el borrado de cuenta, §9, y la de sistema no se borra). Los DEFAULT son
-- constantes: agregar las columnas no reescribe la tabla.
ALTER TABLE usuarios
  ADD COLUMN es_sistema boolean NOT NULL DEFAULT false,
  ADD COLUMN tope_recetas int NULL DEFAULT 5000,
  ADD CONSTRAINT usuarios_tope_recetas_positivo CHECK (tope_recetas IS NULL OR tope_recetas > 0),
  ADD CONSTRAINT usuarios_sin_tope_solo_sistema CHECK (tope_recetas IS NOT NULL OR es_sistema);

-- +goose Down
ALTER TABLE usuarios
  DROP COLUMN tope_recetas,
  DROP COLUMN es_sistema;
