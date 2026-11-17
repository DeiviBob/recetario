# Plan del MVP

Una fase por sesión de Claude Code. Cada fase termina con `make lint test` en
verde y los criterios marcados. Debajo de cada fase hay un prompt sugerido para arrancar.

---

## Fase 0 — Esqueleto

- [x] Monorepo con la estructura de `CLAUDE.md`.
- [x] `docker-compose.yml` con Postgres 17; `Makefile` con todos los comandos de `CLAUDE.md`.
- [x] Backend: `cmd/server`, `plataforma/` (config por env, pool pgx, slog JSON,
      middlewares: request id, recover, log de acceso, timeout 10 s, límite de body 1 MB salvo `/media`).
- [x] Migración 0001: extensiones, función `normalizar`, tabla `usuarios` con fila `anonimo`.
- [x] `api/openapi.yaml` con `GET /salud`; `oapi-codegen` y `sqlc` cableados en `make gen`.
- [x] Respuestas de error problem+json centralizadas.
- [x] Frontend: Vite + React + TS strict + Tailwind + React Router + TanStack Query;
      proxy `/api` → `:8080`; cliente `openapi-fetch` con tipos generados; layout base.
- [x] `testdata/compartido/` ya viene con los casos. Armar el lector de casos en Go y en TS (helper de test) y un test que recorra `nick.json`.
- [x] golangci-lint, eslint, Vitest, Playwright configurados (un test trivial cada uno).

**Aceptación:** `make db-up migrate gen back` y `make front` muestran una página que llama a `/api/v1/salud` y dice "OK".
✅ Verificado el 2026-11-16 contra Postgres real (y estado de error con la API apagada). `make lint test` en verde.

> Prompt: *"Leé CLAUDE.md y docs/PLAN.md. Hacé la Fase 0. Proponé primero el plan y la lista de dependencias con versión."*

---

## Fase 1 — Usuarios y autenticación

- [x] Migración `sesiones`.
- [x] Dominio: validación y normalización de nick (con/sin `@`, reservados), política de contraseña.
- [x] argon2id, tokens de sesión, middleware que carga `UsuarioID` en el contexto.
- [x] `POST /auth/registro`, `/auth/ingreso`, `/auth/salida`, `GET /auth/yo`.
- [x] Rate limit en ingreso y registro; validación de `Origin`.
- [x] Front: `/registro` (con aviso de que la contraseña no se puede recuperar), `/ingresar`, rutas protegidas, menú con `@nick`, cerrar sesión.
- [x] Nick: pasa todos los casos de `testdata/compartido/nick.json` en Go y en TS.

**Aceptación:**
- Registrar `@David_93` guarda `david_93` y se muestra `@david_93`; `@anonimo` está reservado.
- Nick repetido → `409 nick_tomado`. Login fallido no distingue usuario inexistente.
- La cookie es `HttpOnly`; en DB no hay token en claro.
- Test e2e: registro → logout → ingreso.
✅ Verificado el 2026-11-16: tests de Go contra Postgres real (servicio y HTTP), Vitest,
Playwright contra la API real (`e2e/auth.spec.ts`) y prueba manual con `curl`. `make lint test` en verde.
Ajustes acordados al plan: límite de ingreso por (nick + IP) 10/min y por nick 100/hora;
el ingreso cierra la sesión previa; tope absoluto de sesión de 365 días (ver ARQUITECTURA §4 y §14).

---

## Fase 2 — Recetas (núcleo)

- [x] Migración `recetas` con columnas derivadas e índices (ARQUITECTURA §3).
- [x] Dominio: R1, R2, R3, R10, R12, R13, R14; tags, cantidad, unidades y escalado según
      ARQUITECTURA §5 y §5.1. Go y TS pasan **todos** los casos de
      `testdata/compartido/{tags,cantidad,escalado}.json`.
- [x] `POST/GET/PUT/DELETE /recetas`, `PUT /recetas/{id}/visibilidad`, `GET /mis/recetas` (cursor), `GET /mis/tags`.
- [x] `GET /recetas/{id}?porciones=N`.
- [x] Front: lista de mis recetas, detalle con selector −/+ instantáneo, editor completo
      (ingredientes con selector de unidad + "otra", pasos, observaciones, tags con sugerencias), parseo de `½`/`1,5`,
      manejo de `409 conflicto_version`, cambio de visibilidad.

**Aceptación:**
- [x] El ejemplo de §6 del spec se crea, se lee y escala a 2 porciones: 250 ml / 100 ml / "a gusto" igual.
- [x] `"Cocina Paraguaya"` → `cocina-paraguaya`; `#Salsa` y `salsa` no se duplican; 21 tags → 422.
- [x] Dos ediciones con la misma `version`: la segunda recibe 409.
- [x] Otro usuario no puede leer (404) ni editar una receta privada ajena.
- [x] Toda receta nueva es privada.

✅ Verificado el 2026-11-16: cada criterio tiene test en el servicio (Postgres real), en HTTP
(`recetas/http/handler_test.go`), en Vitest y en Playwright (`e2e/recetas.spec.ts`), más prueba
manual con `curl`. `make lint test` en verde. Los e2e corren en la base `recetario_e2e`, que
`make test-e2e` recrea en cada corrida (la de desarrollo no cambia).
Agregados acordados al editor: en el 409, "Recargar" (perdés tus cambios) o "Guardar igual"
(reenvía con `versionActual`); aviso de cambios sin guardar (`useBlocker` + `beforeunload`); el
texto pendiente de tags se agrega al salir del campo y al guardar.
Ajustes al spec y decisiones: ARQUITECTURA §13.11–13 y §14 (Fase 2). Fuera de alcance: referencias
(se guardan como texto común, Fase 3) y fotos (`fotos` siempre vacío, Fase 4).
`EXPLAIN ANALYZE` (`recetas/postgres/repositorio_test.go`, ~42k recetas, un usuario con 2000):
mis recetas → `Index Scan using recetas_usuario_actualizada` con el cursor como `Index Cond`,
sin `Sort`, 0,02 ms (primera página y una del medio); mis tags → `Bitmap Index Scan` por
usuario + `HashAggregate`, 0,7 ms.

---

## Fase 3 — Referencias entre recetas

- [x] Parser de `[[id|texto]]` en Go y TS; ambos pasan `testdata/compartido/referencias.json`.
- [x] Migración `receta_referencias`; recalcular en cada guardado.
- [x] R4, R5, R6 (aviso de ciclo), R7 (`409 receta_en_uso` + `?confirmar=true`), R8.
- [x] `referenciasResueltas` en el detalle; `GET /recetas/{id}/usada-en`.
- [x] Front: autocompletado al escribir `[[`, enlaces en lectura, "Esta receta usa",
      "Usada en", aviso de ciclo, diálogo de confirmación al borrar.
- [x] Agregado acordado: pasar a privada una receta que usan recetas de otras personas pide
      confirmación (`PUT /recetas/{id}/visibilidad?confirmar=true`, mismo `409 receta_en_uso`).

**Aceptación:**
- [x] Salsa crema → bechamel: la bechamel muestra "Usada en: Salsa crema".
- [x] Referenciarse a sí misma → 422. A↔B se guarda con aviso.
- [x] Bechamel pasa a privada (de otro usuario) → en la salsa crema aparece "receta no disponible".

✅ Verificado el 2026-11-16: cada criterio tiene test en el servicio contra Postgres real
(`recetas/servicio_referencias_test.go`), en HTTP (`recetas/http/referencias_test.go`), en Vitest
(`features/recetas/referencias.test.tsx`) y en Playwright contra la API real (`e2e/referencias.spec.ts`).
Parser: Go y TS pasan los 13 casos de `referencias.json` más extras compartidos a mano (uuid nulo,
recorte igual a `strings.TrimSpace`). `make lint test` en verde.
Decisiones acordadas: referencias viejas que dejaron de ser visibles se aceptan al volver a guardar;
"no disponible" conserva el texto del autor sin enlace; pasar a privada también confirma
(ARQUITECTURA §13.14–16). Dudas resueltas en §14 (Fase 3): tope de 50 referencias, profundidad 10 y
5000 caminos para ciclos, autocompletado provisorio `GET /recetas/referenciables`.
`EXPLAIN ANALYZE` (`recetas/postgres/repositorio_test.go`, ~42k recetas, un caldo usado por 5000 y
2 referencias al azar por receta): usada en → `receta_referencias_referenciada` en orden, sin `Sort`,
0,2 ms; lista del 409 → mismo índice, 0,1 ms; conteo de R7 → `Bitmap Index Scan` en
`receta_referencias_referenciada` + Hash Join con Seq Scan de `recetas` (el 12 % de la tabla), 6 ms;
ciclo → PK de `receta_referencias` y de `recetas` por salto, ~3700 caminos, 5 ms; visibles para →
PK, 0,01 ms; autocompletado → `recetas_nombre_trgm` (q largo, 3 ms) y `recetas_usuario_actualizada`
(q corto, 0,01 ms).

---

## Fase 4 — Fotos

- [x] Migración `media`; interfaz `Almacen` con disco local.
- [x] `POST /media`: validación por contenido, miniatura 320 + pantalla 1280, sin EXIF.
- [x] `GET /media/{id}/{tamano}` con control de visibilidad (R9).
- [x] Máx 10 fotos; la primera es portada; limpieza de media huérfana.
- [x] Front: subir, reordenar, quitar, descripción; portada en listas (miniatura).
- [x] Agregados acordados: presupuesto de memoria por píxeles (`MEDIA_MEMORIA_MB`, peso
      `ancho × alto × 10`, con test del pico real) y sesión + rate limit antes de leer el cuerpo.

**Aceptación:**
- [x] Una foto de una receta privada da 404 para otro usuario.
- [x] La portada aparece en las tarjetas.

✅ Verificado el 2026-11-16: cada criterio tiene test de punta a punta en Go con todos los módulos
reales (`cmd/server/fotos_test.go`), en el servicio y HTTP de media (`internal/media/…`), en Vitest
(`features/recetas/fotos.test.tsx`) y en Playwright contra la API real (`e2e/fotos.spec.ts`, que
además baja la versión servida y comprueba que no tiene EXIF ni el GPS del fixture y que la
orientación EXIF quedó aplicada: 400×200 con Orientation=6 → 200×400). `make lint test` en verde.
Decisiones: sin HEIC y sin guardar el original (ARQUITECTURA §13.17–19); dudas resueltas en §14 (Fase 4).
Pico de memoria medido procesando 4000×3000 con Orientation=6: ~90 MB contra 114 MB reservados.
`EXPLAIN ANALYZE` (`media/postgres/repositorio_test.go`, ~40k recetas, 120k fotos + 2000 sin receta):
limpieza → `Index Scan using media_huerfanas`, 0,07 ms; desasociar → `media_receta`, 0,06 ms;
asociar → `media_pkey`, 0,03 ms. El listado de "Mis recetas" sigue con el mismo plan (la portada
sale de la misma fila).

---

## Fase 5 — Búsqueda

- [x] `GET /buscar/recetas` con niveles nombre > tags > ingredientes (ARQUITECTURA §6).
- [x] Búsqueda en `GET /mis/recetas?q=` con la misma lógica.
- [x] Prefijo `#` = tag exacto; tildes y mayúsculas ignoradas (R11).
- [x] `GET /buscar/usuarios`.
- [x] `make seed` con `SEED_USUARIOS` (datos realistas en español) y script de carga k6 de búsqueda.
- [x] Front: `/explorar` (recetas / usuarios), `/tags/:tag`, tags tocables en todas partes,
      búsqueda con debounce de 250 ms.
- [x] Agregados acordados: 60 búsquedas/min por IP, `statement_timeout` de 2 s, hasta 8 palabras;
      corrector de errores de tipeo; dentro de cada nivel la más nueva primero; `409 receta_en_uso`
      con tope de 1000; autocompletado de `[[` por ventana.

**Aceptación:**
- [x] Con recetas "Salsa de tomate" (nombre), "Pizza" con `#tomate` y "Guiso" con ingrediente "tomate", buscar `tomate` las devuelve en ese orden.
- [x] `#limon` encuentra `#limón`; `LIMÓN` también.
- [x] Con 100k usuarios / ~2M recetas: p95 < 150 ms en local (dejar el resultado de `EXPLAIN ANALYZE` en el PR).

✅ Verificado el 2026-11-16. Los dos primeros criterios tienen test en el servicio contra Postgres
real (`busqueda/servicio_test.go`), de punta a punta en Go (`cmd/server/busqueda_test.go`), en Vitest
(`features/busqueda/busqueda.test.tsx`) y en Playwright (`e2e/busqueda.spec.ts`). `make lint test` en verde.

**Datos** (`make carga`, semilla 42): 100.000 usuarios, 1.957.973 recetas (671.234 públicas vigentes,
2 % borradas), 195.676 referencias, en **1 min 54 s**. Base de **4,3 GB** (tabla `recetas` 3,7 GB +
índices 512 MB). Peor caso del nivel 3: "salsa" en 71.805 nombres públicos, "pollo" en 83.760,
"torta" en 58.374; la receta base más usada la usan 90.719 recetas.

**k6** (`make carga-k6`, `grafana/k6:1.4.2`, 100 req/s durante 2 min, 12.013 solicitudes, 0 fallidas):
| Escenario | Tasa | p95 | máx |
|---|---|---|---|
| `GET /buscar/recetas` (comunes, prefijos, varias palabras, raras, tipeo, ingredientes, `#tag`, páginas 1–3) | 70/s | **32,5 ms** | 71 ms |
| `GET /buscar/usuarios` | 15/s | **14,2 ms** | 23 ms |
| `GET /mis/recetas?q=` (con sesión) | 15/s | **3,6 ms** | 21 ms |

**`EXPLAIN ANALYZE`** sobre la base de carga, caché caliente (`busqueda/postgres/carga_test.go` y
`recetas/postgres/carga_test.go`, con `CARGA_DATABASE_URL`; suma de todas las consultas de una búsqueda):
- Comunes ("salsa", "pollo", "torta", "pol", "sal"): 1 consulta, ventana sobre
  `recetas_publica_actualizada`, **0,05–0,08 ms**. "pollo" en la página 10: 0,6 ms.
- Varias palabras ("salsa de tomate", "torta de chocolate"): ventana + índice, 25–31 ms.
- Raras ("chipa guasu", "mbeju", "kiveve"): 0,6–13 ms. Ingredientes ("cebolla", "laurel",
  "comino", "pimienta"): 23–83 ms (la peor, "pimienta", 82,6 ms en 5 consultas).
- Tipeo con corrector ("tomte", "empanda", "lazaña"): 29–39 ms en 8 consultas. Sin nada parecido ("xyzzy"): 24 ms.
- `#tag` ("#salsa", "#vegetariano", "#keto", "#limón"): 0,07–0,9 ms.
- Mis recetas del usuario con más recetas ("salsa", "cebolla", "#salsa"): 0,05–2,1 ms. Usuarios: 10–16 ms.
- Recorrido para llegar ahí: la query de §6 tal cual daba 240–480 ms con palabras comunes
  (Seq Scan + 175 ms de JIT) y 1,5 s con ingredientes que no están en ningún nombre (el filtro
  por peso no tiene estadística). Se resolvió con la ventana, los índices de expresión por
  campo (00008), `jit = off` y el corrector en vez de trigramas (ARQUITECTURA §6, §13.20–25).
- `ContarUsadaEn` (Fase 3, pendiente de medir con datos reales): 120 ms con 90.719 referencias →
  **15 ms** con el tope de 1000. `UsadaEnVisibles` y "Usada en": 0,07 ms.
- Autocompletado de `[[` (`/recetas/referenciables`): 108–141 ms con "sal"/"salsa" → **0,2–2,6 ms**.

---

## Fase 6 — Colecciones y perfil público

- [x] Migraciones `colecciones`, `coleccion_recetas`.
- [x] CRUD, agregar/quitar/reordenar, visibilidad (privada por defecto).
- [x] Solo se agregan recetas propias o públicas; las que dejan de ser visibles → "no disponible".
- [x] `GET /usuarios/{nick}`, `/usuarios/{nick}/recetas`, `/usuarios/{nick}/colecciones`.
- [x] Front: `/colecciones`, `/colecciones/:id`, botón "Agregar a colección" en el detalle, `/@:nick`.
- [x] Agregados acordados: límites (100 colecciones, 500 recetas, nombre 100, descripción 1000);
      `version` solo en los datos; mover a una posición; agregar, quitar y mover bloquean la
      colección (test de concurrencia); `/explorar` enlaza a los perfiles.

**Aceptación:**
- [x] El perfil de otra persona muestra solo sus recetas y colecciones públicas.
- [x] Una colección privada ajena da 404.

✅ Verificado el 2026-11-16. Cada criterio tiene test en el servicio contra Postgres real
(`colecciones/servicio_test.go`, `recetas/servicio_perfil_test.go`, `usuarios/servicio_perfil_test.go`),
en HTTP (`colecciones/http/handler_test.go`), de punta a punta en Go con todos los módulos reales
(`cmd/server/colecciones_test.go`), en Vitest (`features/colecciones/colecciones.test.tsx`,
`features/perfil/perfil.test.tsx`) y en Playwright con dos personas (`e2e/colecciones.spec.ts`).
`make lint test` en verde. Visibilidad probada: privada ajena → 404 en lectura, ítems y escrituras
(igual que inexistente); pública ajena → se lee, escribir → 403; receta privada ajena, borrada o
inexistente → `422 receta_invalida`; la que deja de ser visible → `{disponible:false}` sin nombre
(el cuerpo HTTP no contiene el nombre) y con `recetaId` solo para el dueño.
Concurrencia: 20 agregados en paralelo → `orden` 0..19 sin repetidos y `cantidad_recetas = 20`;
con 499, dos en paralelo → una queda en 500 y la otra `demasiados_elementos` (5 corridas con `-race`).
Decisiones: ARQUITECTURA §13.26–29 y §14 (Fase 6).
`EXPLAIN ANALYZE` (`colecciones/postgres/repositorio_test.go`: 2000 usuarios × 3 colecciones + uno con
100, una colección de 500; `recetas/postgres/perfil_test.go`: ~42k recetas):
- Ítems de una colección (primera página y desde el medio): `Index Scan using coleccion_recetas_orden`,
  sin `Sort`, 0,01 ms. ¿Ya está? / `contieneReceta`: `coleccion_recetas_pkey`, 0,007 ms por colección.
- Tarjetas de una página (50 ids): `Bitmap Index Scan on recetas_pkey`, 0,08 ms.
- Mis colecciones con `contieneReceta` (100): `colecciones_usuario_actualizada` + Sort de 100 filas, 0,17 ms.
- Perfil: recetas públicas (primera página) `Index Scan using recetas_usuario_publica` sin `Sort`, 0,02 ms;
  página del medio con el cursor como `Index Cond` (bitmap + top-N), 0,09 ms; conteo 0,08 ms; colecciones
  públicas `colecciones_usuario_publica`, 0,02 ms.
- Mover de 250 a 0 en la de 500 (251 filas): 0,55 ms; compactar desde 100: 1,6 ms.
- Con `make seed` (500 usuarios: 216 colecciones, 3434 ítems): todas recorren su índice sin `Sort`,
  < 0,1 ms.

---

## Fase 7 — Eliminar cuenta

- [x] `DELETE /usuarios/yo` en una transacción (ARQUITECTURA §9).
- [x] Autores eliminados se muestran como `@anonimo` en todos lados.
- [x] Front: `/cuenta` con la pregunta de conservar públicas, contraseña y confirmación final.
- [x] Agregados acordados: tope de 5000 recetas por usuario (`422 demasiadas_recetas`, §13.30);
      cualquier falla dentro de la transacción → rollback y `503 tiempo_agotado` (§13.31); R15
      también con "No" (§13.32); 5 intentos por hora por usuario; media de la cuenta liberada para
      la limpieza; `@anonimo` sin perfil (404) ni enlace.

**Aceptación:**
- [x] Con "Sí": sus recetas públicas siguen en la búsqueda con autor `@anonimo`; las privadas desaparecen; sus sesiones dejan de valer.
- [x] Con "No": desaparecen todas; en colecciones de otros quedan "no disponible".
- [x] El usuario eliminado no puede ingresar y su nick no se puede volver a registrar.

✅ Verificado el 2026-11-16. Cada criterio tiene test de punta a punta en Go con todos los módulos
reales y dos personas (`cmd/server/cuenta_test.go`: Ana borra, Beto la referencia, la colecciona y
tiene una copia "basada en" ella; se verifica lo que ven Beto y alguien sin sesión: detalle,
`referenciasResueltas` sin nombre, colección, búsqueda, "Usada en", fotos, perfiles, `basadaEn`),
en el servicio (`usuarios/servicio_eliminar_test.go`, `colecciones/servicio_cuenta_test.go`), en
HTTP (`usuarios/http/handler_test.go`), en Vitest (`features/cuenta/cuenta.test.tsx`) y en
Playwright (`e2e/cuenta.spec.ts`), más prueba manual con `curl` (204 + `Set-Cookie: sesion=; Max-Age=0`).
`make lint test` en verde.
- Rollback: con una receta de Ana bloqueada desde otra conexión, el borrado da `503 tiempo_agotado`
  y nada cambia (recetas, media, colecciones, sesiones, hash, `basadaEn`); Ana sigue ingresando y su
  cookie vale. Sin el bloqueo, el mismo pedido funciona.
- Concurrencia (`cmd/server/cuenta_concurrencia_test.go`, `-race -count=5`): borrado contra edición,
  cambio de visibilidad y alta de la misma cuenta, y dos borrados con copias cruzadas: sin deadlocks
  ni 5xx, sin recetas vigentes de la cuenta borrada. Tope: con 4999, dos altas a la vez → una 201 y
  una 422 (`cmd/server/cuenta_tope_test.go`).
- Tiempo con 5000 recetas (2500 públicas), 2000 fotos y 50 colecciones, entre 40k de relleno: **127 ms**
  por la API (criterio < 4 s). Sobre la base de carga (2M recetas): 5000 sintéticas en ~330 ms
  (anonimizar las públicas, 293 ms, es lo más caro); el usuario real con más recetas (503) en ~50 ms.
- `EXPLAIN ANALYZE` (`cmd/server/cuenta_tope_test.go`, -v): bloquear recetas → BitmapOr de
  `recetas_usuario_actualizada` + `recetas_basada_en_usuario`, 2,4 ms; anonimizar → `recetas_usuario_publica`;
  borrar el resto → `recetas_usuario_actualizada`, 11,7 ms; R15 → `recetas_basada_en_usuario`, 0,01 ms;
  liberar media → `media_usuario`, 6,3 ms; transferir media → `media_receta`. Colecciones y sesiones, por
  ser tablas chicas en el test, van por Seq Scan (tienen índice por usuario).

## Fase 8 — Copiar receta (basadaEn)

- [x] `POST /recetas/{id}/copias`; la copia es privada y del usuario actual.
- [x] Front: botón "Guardar una copia" en recetas públicas ajenas; "Basada en … de @nick" en el detalle.

Verificado:
- Servicio (`internal/recetas/servicio_copias_test.go`): copia de pública ajena (privada, de quien copia,
  mismo contenido y tags, original intacta, otra persona → 404), privada ajena / borrada / inexistente
  → 404, sin sesión → 401, copia propia y copia de copia (basadaEn = la inmediata), referencias no
  visibles → texto (sin filas en `receta_referencias`; R7 de la autora no cuenta la copia), fotos con
  mediaId nuevo, "basada en" no disponible sin ids.
- HTTP (`internal/recetas/http/copias_test.go`): 201 con `basadaEn`/`basadaEnResuelta`; con la original
  privada el cuerpo no contiene el id de la original, el de la autora ni su nick.
- Media (`internal/media/servicio_copias_test.go`): `Duplicar` (mismas claves, de quien copia, solo las
  que siguen en la receta de origen), la limpieza no borra archivos que otra fila usa y la última fila
  se los lleva (también en la misma pasada).
- Punta a punta (`cmd/server/copias_test.go`): foto de la copia 200 para quien copió y 404 para la
  autora y sin sesión; la autora borra la cuenta con "No" y después de la limpieza la copia sigue
  sirviendo su foto; con "Sí" la copia muestra "de @anonimo"; tope de 5000 → 422; copiar (propia y
  ajena) mientras se borra la cuenta, `-race -count=5`: sin deadlocks (con el orden de bloqueos
  invertido el mismo test falla con 500).
- `EXPLAIN ANALYZE` (`internal/media/postgres/repositorio_test.go`, ~120k fotos): `BorrarMedia` por
  `media_pkey` + `media_clave_pantalla`; `DuplicarMedia` por `media_receta`. La original se lee por PK.
- Front: Vitest (`features/recetas/copias.test.tsx`) y e2e (`e2e/copias.spec.ts`: Ana publica con
  foto → Beto copia, ve "Basada en … de @ana" y su foto → Ana la pasa a privada → "Basada en una
  receta no disponible", la foto sigue).

---

## Fase 9 — Pulido

- [ ] Revisar accesibilidad básica (foco, labels, contraste) y vista móvil.
- [ ] e2e completo: registro → receta con referencia y foto → pública → otro usuario la busca, la agrega a su colección → el primero borra la cuenta conservando públicas.
- [ ] Revisión de índices con `pg_stat_statements` sobre la carga de k6.
- [ ] Actualizar `ARQUITECTURA.md` con lo que haya cambiado.
