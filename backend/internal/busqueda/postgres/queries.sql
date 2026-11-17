-- Búsqueda (ARQUITECTURA §6). Un nivel por query y en orden: el servicio pide el
-- nivel 3 (nombre) y solo pasa al 2 (tags) y al 1 (cualquier campo) si le faltan
-- resultados para la página. Dentro de cada nivel, la más nueva primero (§13).
--
-- Públicas, en dos caminos (los elige el repositorio, sin depender de estimaciones):
--  * Ventana: entre las @ventana públicas más nuevas (recetas_publica_actualizada,
--    ya ordenado). Si ahí junta @limite, son exactamente las primeras: cualquier otra
--    coincidencia es más vieja. Usa doc_busqueda guardado (peso A = nombre, B = tags).
--  * Índice: si no alcanzó (palabra rara o mediana), por los GIN de cada campo:
--    recetas_nombre_ts_publica + recetas_nombre_trgm_publica (LIKE), recetas_tags_ts_publica
--    o recetas_doc_publica, con bitmap scan (el repositorio apaga el index scan ordenado).
-- Propias: recetas_usuario_actualizada (un usuario tiene de 20 a 600) y se filtra.
-- Los tsquery llegan armados por busqueda.Consulta (solo letras y dígitos).

-- name: Nivel3Ventana :many
SELECT r.id, r.nombre, r.usuario_id, r.visibilidad, r.porciones_base, r.tags, r.actualizada_en,
       COALESCE(r.fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM (SELECT * FROM recetas
      WHERE eliminado_en IS NULL AND visibilidad = 'publica'
      ORDER BY actualizada_en DESC, id DESC
      LIMIT @ventana) r
WHERE (r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts_nombre::text)) OR r.nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY r.actualizada_en DESC, r.id DESC
LIMIT @limite;

-- name: Nivel2Ventana :many
SELECT r.id, r.nombre, r.usuario_id, r.visibilidad, r.porciones_base, r.tags, r.actualizada_en,
       COALESCE(r.fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM (SELECT * FROM recetas
      WHERE eliminado_en IS NULL AND visibilidad = 'publica'
      ORDER BY actualizada_en DESC, id DESC
      LIMIT @ventana) r
WHERE r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts_tags::text))
  AND NOT (r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts_nombre::text)) OR r.nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY r.actualizada_en DESC, r.id DESC
LIMIT @limite;

-- name: Nivel1Ventana :many
SELECT r.id, r.nombre, r.usuario_id, r.visibilidad, r.porciones_base, r.tags, r.actualizada_en,
       COALESCE(r.fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM (SELECT * FROM recetas
      WHERE eliminado_en IS NULL AND visibilidad = 'publica'
      ORDER BY actualizada_en DESC, id DESC
      LIMIT @ventana) r
WHERE r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts::text))
  AND NOT (r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts_nombre::text)) OR r.nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
  AND NOT r.doc_busqueda @@ to_tsquery('spanish', normalizar(@ts_tags::text))
ORDER BY r.actualizada_en DESC, r.id DESC
LIMIT @limite;

-- name: Nivel3Indice :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND visibilidad = 'publica'
  AND (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: Nivel2Indice :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND visibilidad = 'publica'
  AND to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)) @@ to_tsquery('spanish', normalizar(@ts::text))
  AND NOT (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: Nivel1Indice :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND visibilidad = 'publica'
  AND doc_busqueda @@ to_tsquery('spanish', normalizar(@ts::text))
  AND NOT (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
  AND NOT to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)) @@ to_tsquery('spanish', normalizar(@ts::text))
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: Nivel3Mias :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND usuario_id = @usuario_id
  AND (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: Nivel2Mias :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND usuario_id = @usuario_id
  AND to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)) @@ to_tsquery('spanish', normalizar(@ts::text))
  AND NOT (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: Nivel1Mias :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND usuario_id = @usuario_id
  AND doc_busqueda @@ to_tsquery('spanish', normalizar(@ts::text))
  AND NOT (to_tsvector('spanish'::regconfig, nombre_busqueda) @@ to_tsquery('spanish', normalizar(@ts::text)) OR nombre_busqueda LIKE '%' || normalizar(@texto::text) || '%')
  AND NOT to_tsvector('spanish'::regconfig, unir_palabras(tags_busqueda)) @@ to_tsquery('spanish', normalizar(@ts::text))
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite;

-- name: TagPublicasVentana :many
-- #tag exacto (sin tildes) entre las @ventana públicas más nuevas, como la búsqueda: si
-- junta @limite después de @desde, son exactamente las primeras. Si no, TagPublicas.
SELECT r.id, r.nombre, r.usuario_id, r.visibilidad, r.porciones_base, r.tags, r.actualizada_en,
       COALESCE(r.fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM (SELECT * FROM recetas
      WHERE eliminado_en IS NULL AND visibilidad = 'publica'
      ORDER BY actualizada_en DESC, id DESC
      LIMIT @ventana) r
WHERE r.tags_busqueda @> ARRAY[normalizar(@tag::text)]
ORDER BY r.actualizada_en DESC, r.id DESC
LIMIT @limite OFFSET @desde;

-- name: TagPublicas :many
-- #tag exacto por recetas_tags_publica (el repositorio fuerza el bitmap scan). Sin forzarlo,
-- con un tag raro el planner recorría recetas_publica_actualizada entera (1,5 s, Fase 9).
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND visibilidad = 'publica'
  AND tags_busqueda @> ARRAY[normalizar(@tag::text)]
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite OFFSET @desde;

-- name: TagMias :many
SELECT id, nombre, usuario_id, visibilidad, porciones_base, tags, actualizada_en,
       COALESCE(fotos -> 0 ->> 'mediaId', '')::text AS portada
FROM recetas
WHERE eliminado_en IS NULL AND usuario_id = @usuario_id
  AND tags_busqueda @> ARRAY[normalizar(@tag::text)]
ORDER BY actualizada_en DESC, id DESC
LIMIT @limite OFFSET @desde;

-- name: Corregir :many
-- Corrector: para cada palabra, la más parecida del vocabulario (busqueda_vocabulario_trgm);
-- si está tal cual, ella misma (similarity 1). Si no hay ninguna parecida, la original.
SELECT p.palabra::text AS original,
       coalesce((SELECT v.palabra FROM busqueda_vocabulario v
                 WHERE v.palabra % normalizar(p.palabra)
                 ORDER BY similarity(v.palabra, normalizar(p.palabra)) DESC, v.apariciones DESC, v.palabra
                 LIMIT 1), p.palabra)::text AS corregida
FROM unnest(@palabras::text[]) WITH ORDINALITY AS p (palabra, n)
ORDER BY p.n;

-- name: Usuarios :many
-- Por nick: usuarios_nick_trgm (pg_trgm también sirve para un prefijo de 2 letras).
-- Los que empiezan con q primero, después los parecidos. Sin eliminados ni anonimo.
-- @prefijo llega con % y _ escapados (_ es válido en un nick).
SELECT nick
FROM usuarios
WHERE eliminado_en IS NULL AND nick <> 'anonimo'
  AND (nick LIKE @prefijo::text || '%' OR @q::text <% nick)
ORDER BY (nick LIKE @prefijo::text || '%') DESC, word_similarity(@q::text, nick) DESC, nick
LIMIT @limite;
