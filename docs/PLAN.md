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

- [x] Revisar accesibilidad básica (foco, labels, contraste) y vista móvil.
- [x] e2e completo: registro → receta con referencia y foto → pública → otro usuario la busca, la agrega a su colección → el primero borra la cuenta conservando públicas.
- [x] Revisión de índices con `pg_stat_statements` sobre la carga de k6.
- [x] Actualizar `ARQUITECTURA.md` con lo que haya cambiado.
- [x] Agregados acordados: carga de toda la app con k6 (lecturas y escrituras); headers de seguridad,
      `make auditar` y revisión de visibilidad de todos los endpoints; axe en los e2e y proyecto
      `movil` (375 px); suite e2e 5 veces seguidas con 8 workers; barrido global de sesiones
      vencidas; repaso de ARQUITECTURA §14; `README.md`.

✅ Verificado el 2026-11-17 en la rama `fase-9-pulido`. `make lint test` en verde.

**Seguridad.** Headers en la API (`plataforma/http.EncabezadosSeguridad`, test en `middlewares_test.go`)
y en el SPA (`frontend/seguridad.ts`, servido por `vite preview`; los e2e fallan ante cualquier
violación de CSP o error de JS). `make auditar`: govulncheck encontró GO-2026-6859 (`net/http`,
carrera en `MaxBytesReader`, que usamos) y GO-2026-6809 (`crypto/x509`) en Go 1.27.2 → Go 1.27.4;
queda GO-2026-5932 (`x/crypto/openpgp`), no alcanzable. `npm audit --omit=dev`: 0.
Visibilidad: `cmd/server/visibilidad_test.go` recorre todos los GET y las escrituras con id como otra
persona y sin sesión (tabla en ARQUITECTURA §15.2). Encontró una fuga: el id de una receta oculta
viajaba en las referencias de una pública → ids de reemplazo para quien no es el autor (§13.37).

**Accesibilidad y celular.** `e2e/a11y.spec.ts` con axe (WCAG 2.2 AA) en ingresar, registro, mis recetas
(vacía, con datos, sin resultados), editor (con la lista de `[[` abierta y con errores), detalle (con foto,
referencia y "Usada en"), explorar (recetas y usuarios), tag, colecciones (lista, detalle con una no
disponible, diálogo), perfil y cada paso de eliminar la cuenta; en escritorio y a 375 px, sin scroll
horizontal. Teclado: saltar al contenido, foco visible, ingresar y crear una receta sin mouse, foco al
contenido al navegar. Arreglos: contraste del texto secundario (`stone-500` → `stone-600`), menú en
dos líneas a 375 px.

**Punta a punta.** `e2e/punta-a-punta.spec.ts` (escritorio y 375 px), todo por la interfaz: Ana se registra,
crea "Bechamel" y "Salsa crema" con `[[Bechamel]]` y foto, la publica → Beto la busca en Explorar, la abre
("Esta receta usa", foto) y la agrega a una colección nueva → Ana borra la cuenta con "Sí" → Beto la ve en
su colección, en la búsqueda y en el detalle como `@anonimo` sin enlace, con referencia y foto; Ana no
puede ingresar. axe en cada paso principal.

**Estabilidad.** `make test-e2e-estres` (la suite entera, 29 tests, recreando la base en cada corrida, 8 workers):
la primera tanda falló 1 de 5 (`auth.spec.ts` › "nick repetido y reservado": el test navegaba a
`/registro` sin esperar que terminara "Cerrar sesión"; el `goto` cortaba el `POST /auth/salida`, la sesión
seguía y la ruta de invitados redirigía a `/`). Arreglado esperando el resultado de la salida, y lo mismo
con los tildes optimistas del diálogo de colecciones seguidos de navegación (`a11y.spec.ts`,
`cuenta.spec.ts`, que tenían la misma carrera latente). Al repetir solo los specs nuevos (`--repeat-each`) salieron dos más: el test de teclado apretaba Tab
antes de que `/ingresar` mostrara el formulario (la ruta de invitados muestra "Cargando…" hasta que
responde `/auth/yo`), y la marca `k<Date.now()>` chocaba entre repeticiones que arrancan en el mismo
milisegundo; arreglados esperando el formulario y con `nickUnico`. Después: a11y + punta a punta
×10 en los dos proyectos con 8 workers, **80/80**; y la suite entera **15 corridas seguidas sin fallos**
(3 tandas de `make test-e2e-estres`, ~13,5 s cada corrida).

**Barrido de sesiones vencidas** (agregado): tarea cada hora, lotes de 1000 (`usuarios/servicio_test.go`:
2702 vencidas de dos usuarios en 3 lotes, una en el tope de 365 días, vigentes intactas). `EXPLAIN ANALYZE`
(`usuarios/postgres/repositorio_test.go`, 50k sesiones, ~500 vencidas): `Index Scan using sesiones_expira_en`
(lote) + `Bitmap Index Scan on sesiones_pkey` (borrado), 0,57 ms. Con `IN (…)` era Hash Semi Join +
Seq Scan de la tabla: se cambió a `= ANY(ARRAY(…))`.

**Carga de toda la app** (`make carga-k6`, `carga/app.js`, `grafana/k6:1.4.2`). Base recreada con `make carga`
(100.000 usuarios, 1.957.973 recetas, 49.176 colecciones con 810.051 ítems; migraciones al día con
`make carga-migrar`). 30 s de calentamiento y 3 min medidos, 12 escenarios a la vez, **160 req/s,
29.088 solicitudes, 0 fallidas, 100 % de checks**. Escrituras (~15 %) con 20 cuentas `k6_*` nuevas; el
ingreso corre en paralelo con todo lo demás. Corrida final (después de 00014 y del arreglo de `#tag`):

| Endpoint | Tasa | mediana | p95 | p99 | máx |
|---|---|---|---|---|---|
| `GET /buscar/recetas` (comunes, raras, tipeo, ingredientes, `#tag` comunes y raros, páginas 1–3) | 40/s | 3,9 | **35,2** | 43,0 | 148,9 |
| `GET /recetas/{id}` | 24/s | 0,9 | **2,0** | 3,6 | 45,1 |
| `GET /recetas/{id}?porciones=N` | 11/s | 0,9 | **2,1** | 3,9 | 23,4 |
| `GET /mis/recetas` · cursor · `?q=` | 15/s | 0,9 · 0,7 · 2,8 | **2,5 · 1,4 · 5,6** | 4,3 · 5,1 · 8,1 | 16,5 · 5,9 · 25,6 |
| `GET /usuarios/{nick}` · `/recetas` · `/colecciones` | 10/s | 1,4 · 1,2 · 1,6 | **2,9 · 2,8 · 3,2** | 5,6 · 3,8 · 4,9 | 24,9 |
| `GET /mis/colecciones` · `/colecciones/{id}` · `/recetas` | 10/s | 1,5 · 1,2 · 2,2 | **2,7 · 2,3 · 5,0** | 4,9 · 3,8 · 7,6 | 29,0 |
| `GET /recetas/{id}/usada-en` (30 % la base que usan 90k) | 5/s | 2,2 | **4,1** | 6,4 | 21,9 |
| `GET /buscar/usuarios` | 5/s | 9,3 | **17,9** | 22,9 | 40,7 |
| `POST /recetas` + `PUT /recetas/{id}` | 10/s | 5,1 · 3,2 | **8,4 · 4,7** | 13,0 · 6,3 | 58,7 |
| `POST /recetas/{id}/copias` | 5/s | 5,9 | **8,9** | 13,0 | 57,0 |
| `POST` + `DELETE /colecciones/{id}/recetas` | 5/s | 4,5 · 1,9 | **7,8 · 2,8** | 11,3 · 4,5 | 40,0 |
| `PUT /recetas/{id}/visibilidad` | 3/s | 2,8 | **8,0** | 10,0 | 45,4 |
| `POST /auth/ingreso` (argon2id, umbral 500 ms) | 2/s | 78,2 | **89,1** | 97,9 | 119,6 |

(ms). El ingreso no frena al resto: los demás p95 son iguales a los de la primera corrida y a los de la
Fase 5 (búsqueda 32,5 → 35,2 ms con el doble de tráfico total).

**`pg_stat_statements`** (`carga/informe.txt`, reseteado después del calentamiento). Top 10 por tiempo total:
| # | Query | llamadas | media | máx | total |
|---|---|---|---|---|---|
| 1 | `Nivel3Indice` (palabras raras o medianas en el nombre) | 2816 | 12,9 ms | 127,5 | 36,3 s |
| 2 | `Nivel3Ventana` | 6011 | 1,6 ms | 18,9 | 9,8 s |
| 3 | `Usuarios` (búsqueda de nicks, trigram) | 901 | 7,6 ms | 31,2 | 6,9 s |
| 4 | `Nivel2Indice` | 713 | 2,9 ms | 54,0 | 2,1 s |
| 5 | `Nivel2Ventana` | 713 | 2,1 ms | 5,9 | 1,5 s |
| 6 | `TagPublicasVentana` | 1465 | 1,0 ms | 10,0 | 1,5 s |
| 7 | `Nivel1Ventana` | 713 | 1,3 ms | 28,4 | 0,9 s |
| 8 | `CrearReceta` | 2722 | 0,2 ms | 5,0 | 0,5 s |
| 9 | `TagPublicas` (índice, tags raros) | 331 | 1,5 ms | 17,8 | 0,5 s |
| 10 | `AutoresPorIDs` | 9051 | 0,04 ms | 2,5 | 0,4 s |

Todo con 100 % de caché y ninguna tabla leída en secuencia (`seq_scan = 0` en todas). Lo más caro sigue
siendo la búsqueda pública (ya analizada en la Fase 5); el resto está por debajo de 0,3 ms de media.

**Índices sin uso en la primera corrida** y decisión (criterio: solo se borra si otro índice cubre
exactamente las mismas consultas, con migración nueva y `EXPLAIN` antes y después):
| Índice | Tamaño | Qué query lo usa | Decisión |
|---|---|---|---|
| `recetas_nombre_trgm` (00003, todas las vigentes) | 70 MB | Ninguna. Las que filtran `nombre_busqueda LIKE` restringen a públicas (`ReferenciablesPublicasIndice`, `Nivel3Indice` → `recetas_nombre_trgm_publica`, las mismas filas) o a un usuario (`ReferenciablesPropias`, `Nivel*Mias` → `recetas_usuario_actualizada`) | **Se borra** (00014): `recetas_nombre_trgm_publica` y `recetas_usuario_actualizada` lo cubren |
| `recetas_doc` (00003) | 47 MB | Ninguna: `Nivel1Indice` → `recetas_doc_publica`; `Nivel1Mias` → por usuario | **Se borra** (00014): lo cubren `recetas_doc_publica` y `recetas_usuario_actualizada` |
| `recetas_tags` (00003) | 13 MB | Ninguna: `TagPublicas` → `recetas_tags_publica`; `TagMias`, `TagsDeUsuario` → por usuario | **Se borra** (00014): lo cubren `recetas_tags_publica` y `recetas_usuario_actualizada` |
| `recetas_tags_publica` (00006) | 5,8 MB | `TagPublicas` con tags raros | **Se queda.** No se usaba porque el planner prefería recorrer `recetas_publica_actualizada` entera: `#carga` (5 recetas) tardaba **1530 ms**. Ahora `#tag` va por ventana y, si no alcanza, por este índice con bitmap: **1,2 ms** (0,03 ms la consulta del índice). En la segunda corrida se usa |
| `recetas_basada_en_usuario` (00011) | 96 kB | `BloquearRecetasDeCuenta` (BitmapOr) y `ReasignarBasadaEn` (R15): borrado de cuenta | Se queda (k6 no borra cuentas) |
| `media_pkey`, `media_huerfanas`, `media_clave_pantalla`, `media_usuario` | 8 kB c/u (la base de carga no tiene fotos) | `MediaPorID` / `AsociarMedia` (GET y guardar fotos); `MediaHuerfanas` (limpieza); `BorrarMedia` (archivos compartidos, Fase 8); `LiberarMediaDe` / `TransferirMedia` (borrado de cuenta) | Se quedan (k6 no sube fotos ni borra cuentas; sus `EXPLAIN` están en las Fases 4, 7 y 8) |
| `busqueda_vocabulario_palabra` | 16 kB | `REFRESH MATERIALIZED VIEW CONCURRENTLY` lo exige (único) | Se queda |
| `goose_db_version_pkey` | 16 kB | goose | Se queda |

`EXPLAIN ANALYZE` antes y después de 00014 sobre la base de carga (las queries que podían usar los tres
borrados, con el usuario de 503 recetas): `TagMias #salsa` 0,17 → 0,23 ms, `Nivel3Mias salsa` 0,36 → 0,35,
`Nivel1Mias cebolla` 0,18 → 0,11, `ReferenciablesPropias sal` 0,05 → 0,03 (las cuatro por
`recetas_usuario_actualizada`, mismo plan); `ReferenciablesPublicasIndice chipa` 28,6 → 26,5 ms
(`recetas_nombre_trgm_publica`, mismo plan). Ningún plan cambió. **Índices faltantes:** ninguno; el único
camino lento (`#tag` raro) tenía índice y no lo usaba.

**Mis recetas con el tope de 5000** (después de 00014; cuenta `carga_5000` generada en la base de carga
con 5000 recetas tomadas de las existentes, mitad públicas: 525 con "salsa" en el nombre, 821 con
`#salsa`). Por el servicio (`busqueda/postgres/carga_test.go`), suma de las consultas de la búsqueda:
| Pedido | página 1 | página 10 | Plan |
|---|---|---|---|
| `GET /mis/recetas?q=salsa` | **0,2 ms** | **2,2 ms** | `Index Scan using recetas_usuario_actualizada`, `Index Cond: usuario_id`, filtro por nombre; corta en la página (21 / 201 filas, 170 / 1818 descartadas) |
| `GET /mis/recetas?tag=salsa` | **0,03 ms** | **0,2 ms** | ídem con `Filter: tags_busqueda @> '{salsa}'` (94 / 1068 descartadas) |
| `GET /mis/recetas?tag=vegetariano` | 0,06 ms | 0,3 ms | ídem |
| `GET /mis/recetas?q=xyzzy` (no está: recorre las 5000 en los 3 niveles) | **18,6 ms** | 18,9 ms | ídem, 5000 filas descartadas por nivel (4,6 + 13,3 + 0,7 ms) |

El peor caso de mis recetas es una palabra que no está: 18,9 ms con 5000 recetas (criterio < 150 ms).

---

## Fase 10 — Secciones dentro de la receta y cantidades con rango

Una sección es parte de la receta ("Para el relleno", "Para la masa"), no otra receta (eso son las
referencias `[[…]]`). Sin migración de datos: ingredientes y pasos ya son JSONB.

- [x] `seccion` opcional en ingredientes y pasos (independientes): se recorta, vacía → `null`, 1–100
      caracteres, hasta 20 títulos distintos por lista (`demasiadas_secciones`); los ítems seguidos
      con el mismo título forman un grupo y el mismo título en dos tramos son dos grupos.
- [x] Las recetas sin secciones se ven exactamente como antes; sin migración de datos.
- [x] `cantidadMax` opcional: `0 < cantidad < cantidadMax ≤ 1.000.000`, sin cantidad no hay máximo
      (`rango_invalido`). Carga en el front: `60-70`, `60 – 70`, `60 a 70`, `1/2-1`, `½ a 1`.
- [x] Escalado de rangos (ARQUITECTURA §5.1 y §13.40): los dos extremos con las reglas de siempre; en
      métricas la unidad la decide el máximo (salvo mínimo en 0 → cada uno en la suya); extremos
      iguales → un valor; plural según el máximo; guion corto. Casos en `cantidad.json` y
      `escalado.json`, en Go y en TS.
- [x] Detalle: ingredientes agrupados con sus títulos; pasos numerados de corrido con los títulos
      intercalados; el selector −/+ escala los rangos.
- [x] Editor: "Agregar sección" en ingredientes y en pasos, títulos editables, subir/bajar/quitar
      sección (sus ítems pasan a la anterior o quedan sin sección), accesible con teclado.
- [x] Copias conservan secciones y rangos; la búsqueda no indexa los títulos; referencias y fotos no cambian.
- [x] e2e con 3 secciones de ingredientes, 2 de pasos y un rango; `make lint test` en verde.
- [ ] `docs/spec-receta.md` §1, R2 y §5: el archivo está en solo lectura; el cambio está listo
      para aplicar (lo vigente mientras tanto: ARQUITECTURA §13.39 y §13.40, que mandan sobre el spec).

Verificado:
- Dominio (`internal/recetas/dominio_secciones_test.go`, `dominio_cantidad_test.go`): recorte y `null`
  de `seccion`, 100/101 caracteres, 20 distintas en 25 tramos vale y 21 → `demasiadas_secciones`;
  rango sin cantidad / invertido / igual → `rango_invalido`, máximo > 1M → `cantidad_invalida`.
- Casos compartidos: 21 de carga de rangos en `cantidad.json` y 23 de escalado en `escalado.json`
  (incluidos `4 g–4 kg` y `3–1500 ml` sin escalar), los mismos en Go y en Vitest.
- Servicio (`servicio_secciones_test.go`, Postgres real): crear y leer con 3 + 2 secciones y un rango,
  `?porciones=8` → `120–140 ml` y `cantidadMaxEscalada`; editar quitando secciones y rango deja el
  JSONB sin las claves; una receta guardada como en la Fase 9 se lee con `null`; validación; la copia
  conserva secciones y rango.
- HTTP (`internal/recetas/http/secciones_test.go`): `seccion`, `cantidadMax` y `cantidadMaxEscalada`
  en `null` en recetas viejas; recorte; 422 con `ingredientes[0].cantidadMax`, `ingredientes[0].seccion`
  y `pasos`.
- Front: `shared/reglas/secciones.test.ts` (grupos y numeración), `editor/borrador.test.ts` (ida y vuelta,
  título vacío al volver a `null`, agregar / renombrar / mover / quitar sección, límites, errores del
  422 en el título), `features/recetas/secciones.test.tsx` (detalle con `<h3>` y `<ol start>`, −/+ con
  el rango, receta sin secciones igual que antes; editor: agregar con Enter y el foco al título nuevo,
  quitar con el foco al título anterior, rango inválido).
- e2e (`e2e/secciones.spec.ts`, escritorio y 375 px): todo por la interfaz, axe en el editor con
  secciones y en el detalle.
