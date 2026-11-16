-- +goose Up
-- Corrector de errores de tipeo (ARQUITECTURA §6 y §13): las palabras distintas de
-- los nombres, tags e ingredientes de las recetas públicas (unas miles). Buscar
-- parecidos con trigramas en 670k recetas tardaba 250–310 ms ("tom" está en
-- cientos de miles de nombres); en este vocabulario, ~1 ms. Si la búsqueda exacta
-- no encuentra nada, cada palabra se cambia por la más parecida y se busca de nuevo.
-- Se refresca cada hora en el mismo proceso (REFRESH ... CONCURRENTLY: no bloquea).
CREATE MATERIALIZED VIEW busqueda_vocabulario AS
SELECT palabra, count(*)::int AS apariciones
FROM recetas,
     regexp_split_to_table(nombre_busqueda || ' ' || unir_palabras(tags_busqueda) || ' ' || ingredientes_busqueda,
                           '[^[:alnum:]]+') AS palabra
WHERE eliminado_en IS NULL AND visibilidad = 'publica' AND length(palabra) >= 3
GROUP BY palabra
WITH DATA;

CREATE UNIQUE INDEX busqueda_vocabulario_palabra ON busqueda_vocabulario (palabra);
CREATE INDEX busqueda_vocabulario_trgm ON busqueda_vocabulario USING gin (palabra gin_trgm_ops);

-- +goose Down
DROP MATERIALIZED VIEW busqueda_vocabulario;
