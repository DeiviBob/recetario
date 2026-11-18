# Arquitectura — Recetario (MVP)

## 1. Visión y capacidad

**Objetivo:** 100.000 usuarios registrados.

Estimación (para dimensionar, no para prometer):

| Dato | Supuesto | Resultado |
|---|---|---|
| Usuarios activos por día | 10 % | 10.000 |
| Recetas por usuario | ~20 | ~2.000.000 recetas |
| Pico de tráfico | 10× el promedio | ~100–300 req/s |

Una instancia de Go con PostgreSQL bien indexado aguanta eso con margen. Por
eso: **monolito modular**, sin microservicios, sin Redis ni cola en el MVP.
La modularidad está pensada para que, si un día hace falta, `busqueda` o
`media` se separen sin tocar el resto.

```
Navegador (React SPA)
      │  /api/v1  (JSON, cookie de sesión)
      ▼
Go API ── usuarios ─ recetas ─ colecciones ─ busqueda ─ media
      │                                            │
      ▼                                            ▼
 PostgreSQL 17                              Almacén de archivos
 (unaccent, pg_trgm)                        (disco local en dev; interfaz lista para S3)
```

## 2. Módulos

| Módulo | Responsabilidad | Expone a otros |
|---|---|---|
| `usuarios` | registro, login, sesiones, perfil, búsqueda de usuarios, borrado de cuenta | `NickDe`/`NicksDe(ctx, ids)` → nick visible; `IDPublicoDeNick(ctx, nick)`; `Sesiones` |
| `recetas` | CRUD, validación R1–R14, tags, referencias, escalado, copias, recetas públicas del perfil | `PuedeVerReceta(ctx, viewer, id)`; `ResumenesVisibles(ctx, viewer, ids)`; `ContarPublicasDe(ctx, id)` |
| `colecciones` | colecciones personales, orden, visibilidad, colecciones públicas del perfil | `ContarPublicasDe(ctx, id)` |
| `busqueda` | búsqueda en mis recetas y en públicas, sugerencia de tags | — (lee tablas de recetas vía su propio repositorio de solo lectura) |
| `media` | subida, redimensionado, entrega con control de visibilidad | `Asociar(ctx, mediaIds, recetaId)`; `Duplicar(ctx, usuario, recetaOrigen, mediaIds)` (copias, Fase 8) |

Borrado de cuenta (§9) es un caso de uso de `usuarios` que llama a
`recetas.AnonimizarOEliminarDe(usuarioId, conservarPublicas, anonimo)` (que a su vez mueve o
libera la media por su puerto `Fotos`) y a `colecciones.EliminarDe(usuarioId)` dentro de
**una transacción** (el `pgx.Tx` viaja en el contexto vía `plataforma/db`). usuarios los
recibe con `UsarBorrado`, igual que los contadores del perfil. recetas usa
`usuarios.BloquearVigente` al crear (tope por usuario y carrera con el borrado).

El perfil público (Fase 6) se reparte por módulo: `GET /usuarios/{nick}` (usuarios, con los
contadores de recetas y colecciones vía el puerto `usuarios.ContadorPublicas`),
`/usuarios/{nick}/recetas` (recetas) y `/usuarios/{nick}/colecciones` (colecciones); los
dos últimos resuelven el nick con `usuarios.IDPublicoDeNick`. usuarios recibe los
contadores después de crear recetas y colecciones (`UsarContadores`), que dependen de él.

## 3. Modelo de datos

Extensiones: `unaccent`, `pg_trgm`. (No se usa `citext`: el nick se guarda
siempre en minúsculas y un `CHECK` lo garantiza.)
Función `normalizar(text)` = `lower(unaccent(text))`, declarada `IMMUTABLE`
para poder indexarla. Llama a `public.unaccent('public.unaccent'::regdictionary, …)`
con esquema y diccionario explícitos: `unaccent(text)` a secas es `STABLE` porque
depende del `search_path`.

```sql
usuarios (
  id            uuid PK,
  nick          text UNIQUE NOT NULL         -- sin '@', siempre en minúsculas
                CHECK (nick ~ '^[a-z0-9_]{3,30}$'),
  password_hash text NULL,                   -- NULL = no puede ingresar (anónimo / eliminado)
  creado_en     timestamptz NOT NULL,
  eliminado_en  timestamptz NULL,
  es_sistema    boolean NOT NULL DEFAULT false, -- cuenta oficial (@recetario, §13.38): no se borra
  tope_recetas  int NULL DEFAULT 5000,       -- tope de recetas vigentes (§5); NULL = sin tope
                CHECK (tope_recetas IS NULL OR tope_recetas > 0),
                CHECK (tope_recetas IS NOT NULL OR es_sistema)  -- solo la de sistema puede no tener
)
-- índice trigram en nick para buscar usuarios: GIN (nick gin_trgm_ops) WHERE eliminado_en IS NULL
-- fila fija: id = 00000000-0000-7000-8000-000000000000, nick = 'anonimo' (en migración)

sesiones (
  token_hash   bytea PK,                     -- SHA-256 del token; el token solo vive en la cookie
  usuario_id   uuid NOT NULL → usuarios,
  creada_en    timestamptz, expira_en timestamptz, ultimo_uso_en timestamptz,
  CHECK (expira_en <= creada_en + interval '365 days')   -- tope absoluto (§4)
)
-- índice (usuario_id) para cerrar todas las sesiones de un usuario

recetas (
  id                    uuid PK,
  usuario_id            uuid NOT NULL → usuarios,
  visibilidad           text NOT NULL CHECK (visibilidad IN ('privada','publica')) DEFAULT 'privada',
  basada_en_receta_id   uuid NULL,
  basada_en_usuario_id  uuid NULL,
  nombre                text NOT NULL,
  porciones_base        int  NOT NULL CHECK (porciones_base >= 1),
  ingredientes          jsonb NOT NULL,      -- [{id, orden, nombre, cantidad, cantidadMax?, unidad, nota, seccion?}]
  pasos                 jsonb NOT NULL,      -- [{id, orden, texto, seccion?}]   (? = solo si tiene valor, Fase 10)
  observaciones         jsonb NOT NULL,      -- [{id, texto}]
  fotos                 jsonb NOT NULL,      -- [{id, orden, mediaId, descripcion}]  máx 10
  tags                  text[] NOT NULL,     -- normalizados §3 del spec (con tildes)
  -- derivados (los calcula el servicio al guardar):
  tags_busqueda         text[] NOT NULL,     -- normalizar(tag)
  nombre_busqueda       text NOT NULL,       -- normalizar(nombre)
  ingredientes_busqueda text NOT NULL,       -- normalizar(nombres de ingredientes unidos por ' ')
  doc_busqueda          tsvector GENERATED ALWAYS AS (
                           setweight(to_tsvector('spanish', nombre_busqueda), 'A') ||
                           setweight(to_tsvector('spanish', unir_palabras(tags_busqueda)), 'B') ||
                           setweight(to_tsvector('spanish', ingredientes_busqueda), 'C')
                        ) STORED,
  creada_en, actualizada_en timestamptz NOT NULL,
  version               int NOT NULL DEFAULT 1,
  eliminado_en          timestamptz NULL
)
-- índices (todos parciales WHERE eliminado_en IS NULL):
--   (usuario_id, actualizada_en DESC, id DESC)            mis recetas
--   GIN (doc_busqueda) WHERE visibilidad='publica'        búsqueda pública (recetas_doc_publica)
--   GIN (nombre_busqueda gin_trgm_ops) WHERE visibilidad='publica'   parcial de nombre (00006)
--   GIN (tags_busqueda) WHERE visibilidad='publica'       tag exacto (#salsa) (00006)
--   (los mismos tres sin filtro de visibilidad, de 00003, se borraron en 00014: la búsqueda
--    propia va por recetas_usuario_actualizada y ninguna query los elegía; PLAN Fase 9)
--   (usuario_id, actualizada_en DESC, id DESC) WHERE visibilidad='publica'   perfil público
--     (recetas_usuario_publica, 00010; reemplaza a recetas_usuario_visibilidad, sin id para el keyset)

receta_referencias (                         -- derivado de [[id|texto]] (spec §2)
  receta_id      uuid → recetas,
  referenciada_id uuid,                      -- sin FK: puede apuntar a una borrada (R7/R8)
  PRIMARY KEY (receta_id, referenciada_id),  -- también sirve para cada salto del ciclo (R6)
  CHECK (receta_id <> referenciada_id)       -- R5
)
-- índice (referenciada_id, receta_id) para "Usada en" (keyset por receta_id) y R7

colecciones (
  id uuid PK, usuario_id uuid → usuarios,
  nombre text NOT NULL CHECK (1..100 caracteres), descripcion text NULL CHECK (1..1000),
  visibilidad text NOT NULL DEFAULT 'privada' CHECK (privada | publica),
  cantidad_recetas int NOT NULL DEFAULT 0 CHECK (0..500),   -- desnormalizado (tope y listado sin COUNT)
  creada_en, actualizada_en timestamptz, version int, eliminado_en timestamptz NULL
)
-- índices (parciales WHERE eliminado_en IS NULL): (usuario_id, actualizada_en DESC, id DESC)
--   mis colecciones; el mismo AND visibilidad='publica' para el perfil
coleccion_recetas (
  coleccion_id uuid → colecciones, receta_id uuid,  -- sin FK dura: puede quedar "no disponible"
  orden int NOT NULL CHECK (>= 0),                   -- contiguo 0..n-1 (lo mantiene el servicio)
  agregada_en timestamptz,
  PRIMARY KEY (coleccion_id, receta_id)              -- "¿ya está?" y contieneReceta
)
-- índice (coleccion_id, orden): ítems en orden con cursor

media (
  id uuid PK, usuario_id uuid → usuarios, receta_id uuid NULL → recetas,  -- NULL = sin receta (todavía o quitada)
  clave_miniatura text, clave_pantalla text,   -- sin clave_original: el original no se guarda (§13.17)
  ancho int, alto int, bytes int,              -- ancho/alto del original ya orientado
  creado_en timestamptz,
  asociado_en timestamptz NULL                 -- último cambio de receta_id (para las 24 h de la limpieza)
)
-- índices: (receta_id) WHERE receta_id IS NOT NULL; (coalesce(asociado_en, creado_en)) WHERE receta_id IS NULL;
--   (usuario_id) media_usuario (00011): liberar toda la media de una cuenta borrada
-- recetas también: (basada_en_usuario_id) WHERE basada_en_usuario_id IS NOT NULL (00011, R15 al borrar una cuenta)
```

`unir_palabras(text[])` = `array_to_string(a, ' ')` declarada `IMMUTABLE`:
`array_to_string` es `STABLE` y Postgres no la acepta en una columna generada.
Las columnas `*_busqueda` las calcula el repositorio con `normalizar()` en el
mismo `INSERT`/`UPDATE` (una sola implementación de unaccent, la que usa la búsqueda).

**Por qué JSONB para ingredientes/pasos/observaciones/fotos:** la receta siempre
se lee y se guarda entera (es un agregado con `version`), así que una sola fila
evita joins y escrituras de N filas por guardado. Lo que se necesita buscar
(nombres de ingredientes) se desnormaliza en columnas indexadas.

## 4. Autenticación

- **Registro**: `nick` + `contraseña`. El nick se ingresa con o sin `@`, se guarda
  sin `@` y en minúsculas, regex `^[a-z0-9_]{3,30}$`. Reservados: `anonimo`,
  `admin`, `soporte`, `api`, `yo`, `recetario` (lista en código, también en
  `shared/reglas/nick.ts`). Se muestra siempre como `@nick`.
- **Cuenta de sistema `@recetario`** (§13.38): `recetario` está reservado **solo para el
  registro**. La cuenta existe, ingresa y tiene perfil: el ingreso y el perfil normalizan con
  `NormalizarNickExistente`, que acepta `NickSistema` (y sigue rechazando `anonimo` y el resto).
  La crea `make cuenta-sistema` (`cmd/cuenta-sistema`, usa el servicio de usuarios):
  - si `@recetario` no existe, la crea con `es_sistema = true` y `tope_recetas = NULL`, genera
    una contraseña y la imprime **una sola vez** por stdout con el aviso de que no se vuelve a
    mostrar. Si ya existe (también si otra corrida la creó al mismo tiempo), no cambia nada y no
    imprime ninguna contraseña (solo una línea en stderr). Si el nick lo tiene una cuenta común
    o eliminada, falla;
  - `make cuenta-sistema rotar=1` (`--rotar`): contraseña nueva, impresa una vez, y en la misma
    transacción cierra todas las sesiones de la cuenta;
  - la contraseña (`usuarios.GenerarContrasena`): 12 caracteres con `crypto/rand`, al menos una
    mayúscula, una minúscula, un dígito y un signo (uno de cada clase y el resto del conjunto
    unido, cada elección con `rand.Int`, sin sesgo de módulo) mezclados con Fisher–Yates
    (`rand.Int` también). Sin `0 O o 1 l I L`, y signos solo de `%+,-.:=@_`: nada de comillas,
    espacio, `\` ni lo que el shell interpreta sin comillas (`! $ & # ~ ; | ^ * ( )`…). No se
    loguea ni se guarda: en la base queda solo el hash argon2id.
- **Contraseña**: mínimo 8, máximo 128 **caracteres** (code points, después de
  normalizar a NFC: la misma "ñ" llega precompuesta o descompuesta según el
  teclado), sin reglas de composición. Hash argon2id (m=64 MiB, t=3, p=2;
  formato PHC con los parámetros dentro del hash para poder subirlos). Como cada
  hash usa 64 MiB, hay un **tope de hashes simultáneos** (`runtime.NumCPU()`);
  los demás esperan respetando el timeout de la solicitud.
- **Sesión**: token aleatorio de 32 bytes (base64url) en cookie `sesion`
  (`HttpOnly`, `SameSite=Lax`, `Secure` fuera de dev, `Path=/api`). En DB solo
  su SHA-256. Vence a los 30 días sin uso, se renueva si se usa (`ultimo_uso_en`
  y `expira_en` se actualizan como mucho cada 10 minutos para no escribir en
  cada request; al renovar se reenvía la cookie) y tiene un **tope absoluto de
  365 días** desde `creada_en` aunque se siga usando (`CHECK` en la tabla; son
  días fijos y no "un año" para que Go y Postgres coincidan en bisiestos).
  `SesionVigente` exige `expira_en > now()`, el tope y `usuarios.eliminado_en IS NULL`
  (borrar la cuenta invalida las sesiones aunque no se borren las filas).
- **Barrido de sesiones vencidas** (Fase 9): tarea en el proceso al arrancar y cada hora (con la
  limpieza de media, `cmd/server/app.go`) que borra las de `expira_en <= now()` de todos los
  usuarios en lotes de 1000 (`DELETE … WHERE token_hash = ANY(ARRAY(SELECT … LIMIT 1000))`) hasta
  que un lote sale incompleto. Elige el lote por `sesiones_expira_en` (00013) y lo borra por la PK.
  No mira `creada_en`: el `CHECK` garantiza `expira_en <= creada_en + 365 días`, así que una sesión
  que llegó al tope ya tiene `expira_en` vencido (y un `OR` no usaría el índice).
  Elegimos sesiones opacas y no JWT porque hay que poder revocarlas (logout,
  borrado de cuenta) y una búsqueda por PK es barata.
- **Registro** deja la sesión iniciada. **Ingreso** con una cookie de sesión
  previa la cierra antes de crear la nueva, y borra las sesiones vencidas de
  ese usuario. **Salida** es idempotente (sin sesión también 204).
- **CSRF** (`plataforma/http.ProtegerEscrituras`): `SameSite=Lax` + en POST,
  PUT, PATCH y DELETE: si viene `Origin` y no está en `ORIGENES_PERMITIDOS`
  → `403 origen_no_permitido`. Sin `Origin` se deja pasar (los navegadores
  siempre lo mandan en estos métodos; clientes que no son navegador no).
  Si hay cuerpo, tiene que ser `application/json` (o multipart en `/media`)
  → si no, `415 tipo_contenido_no_soportado`. Sin cuerpo (salida, la mayoría de
  los DELETE) alcanza con Origin + SameSite; `DELETE /usuarios/yo` lleva cuerpo JSON
  (contraseña) y pasa por el mismo chequeo de tipo. `ORIGENES_PERMITIDOS` es obligatoria en prod;
  en dev vale `http://localhost:5173`.
- **Rate limit** (en memoria, ventana fija, interfaz `Limitador` para pasar a
  Redis si hay varias instancias). Se cuentan todos los intentos:
  - registro: 5/hora por IP (después de validar el formato: un error de tipeo no gasta intentos);
  - borrar la cuenta (`DELETE /usuarios/yo`, pide la contraseña): 5/hora por usuario y 30/hora
    por IP, antes del argon2. Con una cookie robada serviría para probar contraseñas;
  - ingreso: 30/min por IP, 10/min por (nick + IP) y 100/hora por nick solo.
    El de IP es más alto que el de nick + IP para que cada uno corte por su lado:
    varias personas detrás de la misma IP (NAT, oficina) pueden ingresar, y
    probar contraseñas contra un mismo nick desde una IP corta a los 10.
    El de nick solo es más alto a propósito: un atacante desde una IP no traba
    el ingreso de `@victima` desde la suya; para trabarlo necesita muchas IPs.
  - Respuesta `429 demasiados_intentos` con `Retry-After` en segundos.
  - `LIMITES_DESACTIVADOS=1` lo apaga; solo se acepta con `ENTORNO=dev` (e2e).
  - La IP es `RemoteAddr` (ver §14).
- Respuestas de login idénticas para "nick no existe", "nick con formato
  inválido", "cuenta eliminada" y "contraseña mal" (`401 credenciales_invalidas`);
  cuando no hay hash contra el cual comparar se verifica contra uno señuelo para
  que el tiempo de respuesta tampoco lo delate.
- Códigos: `nick_corto`, `nick_largo`, `nick_invalido`, `nick_reservado`,
  `contrasena_corta`, `contrasena_larga` (422, en `errores[]`), `nick_tomado`
  (409), `credenciales_invalidas` y `no_autenticado` (401), `demasiados_intentos` (429).
- **No hay recuperación de contraseña en el MVP** (decisión confirmada). El
  registro avisa: "Guardá bien tu contraseña: si la olvidás, no se puede
  recuperar la cuenta". Casos de nick en `testdata/compartido/nick.json`.


## 5. Recetas

**Pipeline de guardado** (crear y editar, todo en el servicio):

1. Autorización: crear → cualquier usuario con la cuenta vigente, hasta **5000 recetas
   vigentes** (privadas y públicas; `422 demasiadas_recetas` en `recetas`, §13.30). El tope es
   el de la cuenta (`usuarios.tope_recetas`, por defecto 5000), que devuelve el mismo
   `usuarios.BloquearVigente` que bloquea la fila; con `NULL` (solo la cuenta de sistema,
   §13.38) no se cuenta. Crear y copiar pasan por el mismo `bloquearAlta`. El alta
   bloquea la fila del usuario (`FOR NO KEY UPDATE`) para
   que dos altas a la vez no pasen el tope y para esperar a un borrado de cuenta en curso;
   editar → solo dueño (R12).
2. Normalizar: tags (§3 del spec), cantidades (`"½"`, `"1/2"`, `"1,5"` → número;
   lo hace el front, el back valida R2), recortar espacios, reasignar `orden` 0..n-1.
3. Validar R1, R2, R5, R9 (máx 10 fotos), R10 (máx 20 tags, 30 caracteres). Rango
   (`cantidadMax`, §5.1) y secciones (Fase 10): `seccion` se recorta (vacía → `null`), hasta
   100 caracteres (`muy_largo` en `ingredientes[i].seccion`), hasta 20 títulos distintos por
   lista (`demasiadas_secciones` en `ingredientes` / `pasos`, §13.39).
4. Parsear referencias `[[id|texto]]` en notas, pasos y observaciones (hasta 50
   recetas distintas → `demasiadas_referencias`). Cada id **nuevo** (que no estaba
   en el guardado anterior) debe ser una receta visible para el autor (propia o
   pública) — si no, `422 referencia_invalida` en el campo del texto con `ref` = el id.
   Los que ya estaban y dejaron de ser visibles se aceptan (§13.14).
   R5: no puede ser la propia receta (`referencia_propia`).
5. Detectar ciclos (R6) con CTE recursiva sobre `receta_referencias` (profundidad
   máx. 10 saltos, hasta 5000 caminos explorados en anchura; una borrada no continúa
   el camino). Si hay ciclo → se guarda igual y la respuesta trae
   `avisos: [{codigo: "ciclo_referencias", recetas: [{id, nombre}], ocultas}]`: el
   camino más corto, solo con las recetas que el autor puede ver (§13.15).
6. Calcular columnas de búsqueda.
7. `UPDATE … WHERE id=$1 AND version=$2` → si 0 filas: `409 conflicto_version`
   con la versión actual en el cuerpo (R13). Reescribir `receta_referencias`.
8. Asociar media nueva; desasociar fotos quitadas (limpieza diferida).

**Lectura**: `GET /recetas/{id}` devuelve la receta + `autor: {nick}` +
`referencias` (ids en orden de aparición) + `referenciasResueltas: {id: {disponible, nombre?}}`
para que el front pinte `[[id|texto]]` como enlace o como "receta no disponible" (R8) sin
pedir nada más. Si quien mira no la puede ver, solo `{disponible: false}`: sin nombre.
Si el que mira no puede ver la receta → `404` (no `403`, para no filtrar existencia).

**Tags** (§3 del spec, casos en `testdata/compartido/tags.json`): se quitan los
`#` del inicio; minúsculas; espacios y `_` → `-`; se eliminan los caracteres
que no sean letras (con tildes y ñ), dígitos o `-`; se colapsan los `-`
repetidos y se recortan en los extremos. Si queda vacío, se ignora. Se
deduplican por la forma **sin tildes** (`limón` y `limon` son el mismo tag) y
se queda el primero. El largo (máx 30) se cuenta en caracteres después de
normalizar. Se mantiene el orden de carga.

**Referencias** (§2 del spec, casos en `testdata/compartido/referencias.json`):
patrón `[[<uuid>|<texto>]]`. El texto es obligatorio, se recorta, va de 1 a 100
caracteres y no puede contener `|`, `[` ni `]`. El uuid se pasa a minúsculas.
Lo que no cumple el patrón queda como texto común, sin error (también el uuid nulo).
El recorte es el de `strings.TrimSpace` de Go (en TS con la misma clase de espacios:
U+FEFF no es espacio). El parser devuelve los segmentos (texto y referencia) para
que el front los pinte, y la lista de ids sin repetir en orden de aparición.
Implementaciones: `recetas/dominio_referencias.go` y `shared/reglas/referencias.ts`.

**"Usada en"**: `GET /recetas/{id}/usada-en?cursor=&limite=` → recetas que quien mira
puede ver que la usan, de la más nueva a la más vieja (keyset por `receta_id`, UUIDv7).
Si no puede ver la receta → 404.

**Autocompletado de `[[`** (provisorio hasta la Fase 5): `GET /recetas/referenciables?q=&excluir=`
→ hasta 10 por nombre (sin tildes, coincidencia parcial). `q` < 3 caracteres: solo las
propias (índice por usuario); desde 3: propias y públicas con el índice trigram, propias primero.

**Escalado** (§5 del spec): `GET /recetas/{id}?porciones=N` devuelve
`porcionesElegidas` y, por ingrediente, `cantidad` (la **guardada**, no cambia),
`cantidadEscalada` (número escalado sin redondear) y `cantidadMostrada` (texto
listo, ej. `"1 ½ tazas"`). Ver §13.11. El front usa la misma función
(`shared/reglas/escalado.ts`) para el selector −/+. Reglas exactas en §5.1.

### 5.1 Cantidades, unidades y cómo se muestran

**Carga de la cantidad** (`testdata/compartido/cantidad.json`):
- Acepta enteros, decimales con coma o punto, fracciones `1/2` y `½ ⅓ ⅔ ¼ ¾ ⅛`,
  y mixtos `1 1/2`, `1½`, `1 ½`.
- Punto de miles: un punto seguido de exactamente 3 dígitos, con parte entera
  distinta de 0, es separador de miles (`1.000` → 1000, `2.500,5` → 2500,5).
  En cualquier otro caso el punto es decimal (`1.5`, `0.250`).
- Vacío → sin cantidad (`null`). Mayor que 0 y como máximo 1.000.000. Cualquier
  otro texto → `cantidad_invalida` (R2). Se guarda como número con precisión completa.
- **Rango** (Fase 10): `60-70`, `60 – 70`, `60—70` (guion, guion corto o raya, con o sin
  espacios) o `60 a 70` (la `a` en minúscula y con espacios). Se parte en el primer separador
  y cada extremo es una cantidad como las de arriba (`1/2-1`, `½ a 1`, `1 ½-2`). Se guarda como
  `cantidad` (mínimo) y `cantidadMax`, con `0 < cantidad < cantidadMax ≤ 1.000.000`: un extremo
  inválido → `cantidad_invalida`; el máximo `≤` el mínimo (`70-60`, `60-60`) → `rango_invalido`.
  En la API, `cantidadMax` sin `cantidad` también es `rango_invalido` (campo
  `ingredientes[i].cantidadMax`). El editor lo muestra como `60-70` en el mismo campo.

**Unidades**: se elige de una lista cerrada o se escribe "otra" (texto libre).
`unidad` es un string. Si coincide con un código de la lista es una unidad
conocida; si no, es "otra" y se muestra tal cual.

| Tipo | Códigos | Cómo se muestra |
|---|---|---|
| Métrica | `g` `kg` `ml` `l` | Decimales con coma; nunca en plural |
| Cocina | `taza` `cucharada` `cucharadita` `pizca` | Fracciones; plural si el valor es > 1 |
| Conteo | `unidad` `diente` `hoja` `rama` `rodaja` `lata` `paquete` `sobre` `atado` `puñado` | Fracciones; plural si es > 1; `unidad` no se muestra (`"3"` y no `"3 unidades"`) |
| Otra | texto libre | Decimales; se muestra como se escribió, sin plural |

Plurales: tazas, cucharadas, cucharaditas, pizcas, dientes, hojas, ramas,
rodajas, latas, paquetes, sobres, atados, puñados.

**Algoritmo de `cantidadMostrada`** (`testdata/compartido/escalado.json`):

1. `null` → sin texto. `porcionesElegidas < 1` → `porciones_invalidas`.
2. `v = cantidad × porcionesElegidas / porcionesBase`.
3. **Si el factor es 1** (receta sin escalar), se muestra lo que cargó el
   usuario: las métricas y "otra" con hasta 2 decimales, sin convertir ni
   redondear a 5. Las de cocina y conteo se muestran como fracción (paso 5).
4. **Métricas (factor ≠ 1):**
   - Conversión: si `g ≥ 1000` → kg; si `kg < 1` → g; igual con ml ↔ l.
   - Redondeo en g/ml: `< 10` → 1 decimal; `10 a < 100` → entero;
     `≥ 100` → múltiplo de 5. Si al redondear llega a 1000, se convierte (998 g → `1 kg`).
   - Redondeo en kg/l: `< 10` → hasta 2 decimales; `≥ 10` → hasta 1 decimal.
   - Si el redondeo da 0 → se muestra el mínimo de esa precisión (`0,1 g`).
5. **Cocina y conteo (con o sin escalar):** parte entera + la fracción más
   cercana de `{0, ⅛, ¼, ⅓, ½, ⅔, ¾, 1}`. Si la más cercana es 1, suma uno a
   la parte entera. Mínimo `⅛`. Formato: `⅔`, `1 ½`, `10 ½`.
6. **Otra (factor ≠ 1):** `< 10` → 1 decimal; si no, entero.
7. Siempre: coma decimal, sin ceros sobrantes (`2,0` → `2`), sin separador
   de miles, redondeo "mitad hacia arriba".
8. **Rango** (`cantidadMax`, §13.40): se escalan los dos extremos con las mismas reglas y se
   muestran `min–max unidad` con guion corto y sin espacios (`60–70 ml`, `½–1 taza`).
   - Métricas: la unidad la decide el **máximo** (`450–550 g` ×2 → `0,9–1,1 kg`; `450–499 g` ×2
     → `0,9–1 kg` porque 998 → 1 kg) y el mínimo se redondea en esa unidad. Si en esa unidad el
     mínimo redondea a 0 o al mínimo de la precisión, cada extremo va en la suya
     (`2–2000 g` ×2 → `4 g–4 kg`). Sin escalar no se convierte (`3–1500 ml`).
   - Cocina y conteo: cada extremo a fracción; plural según el máximo redondeado (`½–1 taza`,
     `¾–1 ½ cucharadas`). "Otra": cada extremo con su regla, la unidad tal cual.
   - Si después de redondear los dos números son iguales, se muestra uno solo (`100–101 g` ×2 →
     `200 g`). Una cantidad sola es el caso `min = max`.
   - La respuesta trae `cantidadMax` (guardada) y `cantidadMaxEscalada` (sin redondear).

**Borrado** (R7): `DELETE /recetas/{id}`. Si otras recetas (no borradas) la usan y no
viene `?confirmar=true` → `409 receta_en_uso` con `detalle: {usadaEn, visibles, ocultas}`:
hasta 20 de las que el dueño puede ver, cuántas ve en total y cuántas no. Con
confirmación → soft delete; las referencias quedan como "no disponible".

**Visibilidad**: `PUT /recetas/{id}/visibilidad`. Pasar de pública a privada
hace que en colecciones y referencias de otros aparezca "no disponible". Si la usan
recetas **de otras personas** y no viene `?confirmar=true` → el mismo `409 receta_en_uso`
(§13.16). Orden: dueño → visibilidad válida → `version` (409 `conflicto_version`) → en uso.

**Copia** (`basadaEn`, Fase 8): `POST /recetas/{id}/copias` (sin cuerpo) crea una receta
privada del usuario actual con el contenido de la receta `id` y
`basadaEn = {recetaId: id, usuarioId: su autor}`. Reglas:
- Se puede copiar cualquier receta que quien copia ve: propia (también privada) o pública.
  Privada ajena, borrada o inexistente → `404`, como la lectura. Sin sesión → `401`. Cuenta
  con el tope → `422 demasiadas_recetas` en `recetas` (§13.30). El front ofrece el botón
  "Guardar una copia" solo en las públicas ajenas (§13.35).
- `basadaEn` apunta a la receta copiada (la inmediata): una copia de una copia apunta a la
  copia (§13.34).
- Se copian nombre (igual), porciones, ingredientes, pasos y observaciones (con sus ids de
  ítem), tags y fotos (orden y descripción). La copia es privada, `version` 1, fechas de ahora.
  No se copian la visibilidad, las colecciones ni "Usada en".
- Las referencias `[[id|texto]]` a recetas que quien copia no ve pasan a texto común
  (`QuitarReferencias`, §13.33); las visibles quedan y pasan por la validación de siempre.
- Las fotos: `media.Duplicar` crea una fila nueva de media por foto (de quien copia, sin
  receta, con las **mismas claves** de archivo) y el guardado las asocia a la copia como
  siempre. Cada fila se sirve con la visibilidad de su receta (R9).
- En una transacción, con el orden de bloqueos del borrado de cuenta (§9): la cuenta de
  quien copia (`BloquearVigente` + tope), después la original `FOR SHARE` (una edición, un
  cambio de visibilidad o un borrado esperan: sus fotos no cambian a mitad de la copia) y
  después la media. Al revés, copiar una propia mientras se borra la cuenta era un deadlock
  (test de concurrencia en `cmd/server/copias_test.go`).

**"Basada en"**: la lectura trae `basadaEnResuelta` (`null` si no es copia). Si quien mira ve
la original: `{disponible: true, nombre, autor: {nick}}` ("Basada en *Chipa* de @ana";
`@anonimo` sin enlace) y `basadaEn` con los ids. Si no la ve (privada ajena o borrada):
`basadaEn: null` y `basadaEnResuelta: {disponible: false}` — el cuerpo no lleva ni el id de la
original ni el de su autor (§13.4). La original se resuelve en la misma consulta que las
referencias (`VisiblesPara`).

## 6. Búsqueda

Módulo `busqueda` (lee las tablas de recetas y usuarios con su propio repositorio de
solo lectura). Las reglas puras (`busqueda/dominio.go`) arman la consulta; el SQL vive
en `busqueda/postgres/queries.sql`.

**Alcances:**
- `GET /mis/recetas?q=` o `?tag=` → mis recetas (privadas y públicas), misma lógica. Sin
  `q` ni `tag`, el listado por cursor de siempre; con búsqueda, el cursor lleva la página.
- `GET /buscar/recetas?q=&pagina=` (público) → todas las públicas (de cualquier usuario,
  incluidas las mías). 20 por página, hasta 10 páginas.
- `GET /buscar/usuarios?q=` (público) → por nick (prefijo primero, después parecidos con
  `word_similarity`, `usuarios_nick_trgm`), sin eliminados ni `anonimo`. Hasta 20.

**Consulta**: 2 a 100 caracteres, hasta 8 palabras (las demás se ignoran). Se separa en
palabras de letras y dígitos (el usuario no puede meter operadores de `tsquery` ni
comodines de `LIKE`); la última es prefijo (`toma` encuentra `tomate`). Las tildes se
quitan en SQL con `normalizar()`, la misma de las columnas `*_busqueda`. Si `q` empieza
con `#`, es **tag exacto**: `tags_busqueda @> ARRAY[normalizar(tag)]`, la más nueva primero. En
las públicas, en los mismos dos caminos que el texto (ventana de las 3000 más nuevas y, si no
alcanza, `recetas_tags_publica` con bitmap scan): con un solo query el planner recorría todo
`recetas_publica_actualizada` con un tag raro (1,5 s; Fase 9).

**Prioridad nombre > tags > ingredientes**, un nivel por consulta y en orden: el servicio
pide el nivel 3 y solo pasa al 2 y al 1 si le faltan resultados para la página.
- Nivel 3: todas las palabras en el nombre, o el texto dentro del nombre (`LIKE`).
- Nivel 2: todas las palabras en los tags (y no es del nivel 3).
- Nivel 1: todas las palabras en cualquier campo, incluidos ingredientes (y no es de 3 ni 2).
- **Dentro de cada nivel, la más nueva primero** (§13.20): no se rankea con `ts_rank`.

**Públicas, en dos caminos** (los elige el repositorio, sin depender de estimaciones):
1. **Ventana**: entre las 3000 públicas más nuevas (`recetas_publica_actualizada`, ya
   ordenado; con páginas altas, 20 × lo pedido). Si ahí junta lo que necesita, son
   exactamente las primeras: cualquier otra coincidencia es más vieja. Usa
   `doc_busqueda` guardado (peso A = nombre, B = tags): no recalcula nada. Palabras
   comunes ("pollo" está en 84k nombres públicos): < 1 ms.
2. **Índice**: si no alcanzó (palabra rara o mediana), por los GIN de cada campo con
   bitmap scan (el repositorio apaga el index scan ordenado para esa consulta):
   `recetas_nombre_ts_publica` + `recetas_nombre_trgm_publica` (nombre), `recetas_tags_ts_publica`
   (tags), `recetas_doc_publica` (todo). Son índices parciales de las públicas vigentes, y
   los de nombre y tags son de expresión (`to_tsvector('spanish', …)`): Postgres junta
   estadísticas de esas expresiones y estima bien cada campo (filtrar `doc_busqueda` por
   peso no las tiene).

**Errores de tipeo**: si la búsqueda exacta no trae nada (página 1, no `#tag`), cada palabra
de 4 letras o más se cambia por la más parecida del vocabulario (`busqueda_vocabulario`:
vista materializada con las palabras distintas de nombres, tags e ingredientes de las
públicas, índice trigram; se refresca al arrancar y cada hora con `REFRESH … CONCURRENTLY`)
y se busca de nuevo. La respuesta trae `correccion` y el front muestra "Mostrando
resultados para «tomate»". Solo en la búsqueda pública.

**Protecciones** (la búsqueda pública es lo más caro y no pide sesión): 60 búsquedas por
minuto por IP (recetas y usuarios juntas, `Limitador`) → `429`; cada búsqueda corre en una
transacción corta de solo lectura con `SET LOCAL statement_timeout = 2s` → `503
tiempo_agotado`; `jit = off` (en todo el pool: compilar costaba más que ejecutar).

**Propias**: `recetas_usuario_actualizada` (un usuario tiene de 20 a 600) y se filtran las
mismas condiciones por campo.

- Paginación `limit/offset` con tope de 10 páginas (200 resultados).
- **Criterio de rendimiento**: con `make carga` (100k usuarios / ~2M recetas) p95 < 150 ms en
  local con k6 (`make carga-k6`). Cumplido en la Fase 5 (ver PLAN). Si deja de cumplirse, la
  opción que queda es un motor dedicado (Meilisearch/Typesense) detrás de la misma interfaz.
- **Sugerencia de tags**: `GET /mis/tags?prefijo=sa` → tags que el usuario ya usó
  (`unnest(tags)` sobre sus recetas, agrupado, máx 10).

## 7. Colecciones

- Personales: cada colección es de un usuario, con `visibilidad` propia
  (nueva = privada). Ver = dueño o pública; si no, `404` igual que inexistente. Escribir
  en una pública ajena → `403 sin_permiso`; privada ajena → `404` (como §13.12).
- **Límites** (§13.26): hasta 100 colecciones por usuario (`demasiados_elementos` en
  `colecciones`) y 500 recetas por colección, contando las no disponibles
  (`demasiados_elementos` en `recetas`). Nombre 1–100 caracteres, descripción hasta 1000
  (vacía = `null`), recortados y en NFC.
- Se pueden agregar recetas propias o **públicas** de otros (visibles para el dueño en ese
  momento). Una privada ajena, borrada o inexistente → `422 receta_invalida` en `recetaId`.
  Agregar dos veces es idempotente (`200` sin cambios; `201` si se agregó).
- **"No disponible"** se calcula en cada lectura con `recetas.ResumenesVisibles(viewer, ids)`
  (una consulta por PK por página): una receta que quien mira no puede ver (privada ajena o
  borrada) es `{disponible: false}` sin nombre, autor, tags ni portada (R8). El dueño de la
  colección recibe además `recetaId` (para poder quitarla); otra persona no (no se le
  confirma que exista). Una receta privada propia en una colección pública: el dueño la ve,
  el resto "no disponible".
- **Orden** contiguo 0..n-1: agregar va al final, quitar compacta, `PUT
  /colecciones/{id}/orden {recetaId, posicion}` mueve una receta (posición acotada a la
  última; subir/bajar = ±1) con un solo `UPDATE` del rango. Agregar, quitar y mover bloquean
  la colección (`SELECT … FOR UPDATE`) porque tocan el orden y `cantidad_recetas`: con
  agregados simultáneos el orden no se repite y el tope se respeta (test de concurrencia).
  Crear bloquea la fila del usuario (`FOR NO KEY UPDATE`) para el tope de 100.
- **`version`** solo en `PUT /colecciones/{id}` (nombre, descripción, visibilidad; 409
  `conflicto_version`). Agregar, quitar y mover no la piden ni la suben (§13.27); sí
  actualizan `actualizada_en` (la colección sube en "mis colecciones").
- **Paginación**: "mis colecciones" y el perfil por cursor `(actualizada_en, id)`, `limite`
  1–100 (el diálogo pide 100 = el tope: todas en una página, con `contieneReceta` si viene
  `?receta=`). Los ítems de una colección por cursor sobre `orden`, `limite` 1–50.
- En el perfil público `/@nick` (`GET /usuarios/{nick}`: nick y cantidades) se ven sus
  recetas públicas y sus colecciones públicas, también cuando mira el dueño. Nick con o sin
  `@`, sin distinguir mayúsculas; inexistente, eliminado, `anonimo` o con formato inválido →
  `404`. Dentro de una colección pública, quien mira ve solo las recetas que puede ver; el
  resto, "no disponible".

## 8. Media (fotos)

- `POST /media` (multipart, campo `archivo`, máx 10 MB, **JPEG, PNG o WebP**; HEIC no,
  §13.17). Antes de leer el cuerpo se verifican la sesión (401) y el límite de 60
  subidas por hora por usuario (429): un rechazo no cuesta recibir 10 MB.
- **Validación por contenido** (`media/dominio.go`, puro): la firma de los primeros
  bytes decide el formato; la extensión y el Content-Type del cliente no se miran.
  `DecodeConfig` lee las dimensiones sin decodificar: más de 50 MP o un lado de más de
  12000 → `422 imagen_muy_grande`; si no decodifica → `422 imagen_invalida`.
- **Orientación y EXIF**: `imaging.Decode(…, AutoOrientation)` aplica el tag
  Orientation a los píxeles; después se recodifica con `image/jpeg`, que no escribe
  metadatos: EXIF y GPS desaparecen. La transparencia se aplana sobre blanco.
  Se generan **pantalla** (lado mayor 1280, desde el original) y **miniatura** (320,
  desde pantalla), sin agrandar, JPEG calidad 82. El original no se guarda (§13.17).
- **Memoria**: semáforo ponderado (`x/sync/semaphore`) con presupuesto
  `MEDIA_MEMORIA_MB` (512 por defecto). Cada foto reserva `ancho × alto ×
  BytesPorPixel` (10: conviven varias copias). El pico real de una foto de
  4000×3000 con Orientation=6 es ~90 MB < 114 MB reservados (test que lo mide). Una
  foto que no entra en el presupuesto entero → `422 imagen_muy_grande`; si no hay
  lugar, espera respetando el contexto.
- **Plazos**: `POST /media` queda fuera del timeout global de 10 s y del límite de 1 MB:
  2 min para recibir el cuerpo (`ResponseController.SetReadDeadline`), 30 s para
  procesar y guardar, y su propio `MaxBytesReader` de 10 MB + 64 KB.
- La receta referencia `mediaId` en `fotos[]` (R9, nunca rutas). Al guardar, en la
  misma transacción, cada `mediaId` tiene que ser del autor y estar libre o ya en
  esa receta (si no, `422 foto_invalida` en `fotos[i].mediaId`); las que se quitaron
  quedan sin receta (`asociado_en = now()`).
- `GET /media/{id}/{miniatura|pantalla}`: sin receta, solo la ve quien la subió;
  con receta, quien puede ver la receta (propia o pública, no borrada). Si no → 404,
  igual que si no existiera. `Cache-Control: private, no-cache` + `ETag` + `Vary: Cookie`:
  el navegador revalida siempre y la visibilidad se verifica **antes** del 304, así que
  pasar a privada corta el acceso enseguida. (Con S3 más adelante: URL firmada de corta duración.)
- Interfaz `Almacen` con implementación de disco sobre `os.Root` (`MEDIA_DIR`,
  `./data/media` en dev): ninguna clave sale del directorio; escritura atómica
  (temporal + rename). Claves `xx/<id>-<tamano>.jpg` (xx = últimos 2 caracteres del id).
- **Limpieza**: tarea en el mismo proceso al arrancar y cada hora. Borra hasta 500 por
  pasada con `receta_id IS NULL` y `coalesce(asociado_en, creado_en)` de más de 24 h.
  Primero la fila (solo si sigue sin receta, por si se asoció entre que se listó y
  ahora) y después los archivos; si falla un archivo queda en disco sin fila (no se
  puede servir).
- **Archivos compartidos** (copias, Fase 8): varias filas pueden tener las mismas claves. El
  `DELETE` de la limpieza devuelve en la misma sentencia si otra fila sigue usando
  `clave_pantalla` (índice `media_clave_pantalla`, 00012; las dos claves van siempre juntas);
  si la usa, borra la fila y deja los archivos: los borra la última. `Duplicar` solo copia filas
  asociadas a una receta bloqueada y la limpieza solo borra filas sin receta, así que mientras se
  copia la fila de origen existe. El peor caso es un archivo en disco sin fila (inofensivo);
  nunca se borra uno en uso. Casos: borrar la original o la copia (soft delete) no toca la media;
  el autor borra la cuenta con "No" → sus filas se liberan y se limpian, los archivos quedan para
  la copia; con "Sí" → su media pasa al anónimo; quien copió borra la cuenta → igual del otro
  lado; las dos → la última fila limpiada se lleva los archivos.
- **Respaldo** (`cmd/respaldo`, `make respaldo` / `make restaurar`; README): la base va en un
  `pg_dump -Fc` (sin filas de `sesiones`), las fotos en un tar con `manifiesto.json` (cantidades,
  sha256). Para no respaldar a mitad de una escritura, la API conecta con
  `application_name = recetario-api` (`db.NombreAPI`) y el comando frena si la ve en
  `pg_stat_activity`. Restaurar extrae las fotos antes de tocar la base y reemplaza `MEDIA_DIR`
  al final, con renombres. `make verificar-media` informa filas sin archivos y archivos sin fila
  (estos últimos son esperables, ver arriba).

## 9. Borrado de cuenta (soft delete)

Flujo en la UI: Cuenta → "Eliminar mi cuenta" → pregunta
**"¿Querés que tus recetas públicas sigan disponibles? Aparecerán como @anonimo"**
(Sí / No) → pide contraseña → confirmar → `/cuenta/eliminada` (pública).

`DELETE /usuarios/yo` con `{ contrasena, conservarPublicas }` (los dos obligatorios: si falta
`conservarPublicas` → `400`, no se toma como `false`).

**Antes de la transacción**: sesión (401), cuenta de sistema (`403 cuenta_sistema`, §13.38: no
gasta intentos, no verifica la contraseña y no toca nada), límite (§4, 429) y contraseña con
argon2 (`403 contrasena_incorrecta`: la sesión sigue valiendo). argon2 no corre con filas
bloqueadas. Dentro, el `FOR UPDATE` del paso 1 filtra también `NOT es_sistema` (defensa).

**En una transacción** (`lock_timeout` 3 s), con un orden de bloqueo fijo: usuario → recetas
(por id) → media → colecciones → usuario → sesiones.

1. `SELECT … FROM usuarios … FOR UPDATE` (y que el hash siga siendo el verificado). `FOR UPDATE`
   choca también con el `KEY SHARE` de las FK: un alta en curso de receta, colección, media o
   sesión termina antes o espera. Si la cuenta ya no está → 401.
2. Recetas: bloquear en orden de id sus vigentes y las copias de sus recetas (dos borrados con
   copias cruzadas no se trancan). Si `conservarPublicas`: públicas vigentes → `usuario_id =
   ANONIMO`, **sin** tocar `actualizada_en` ni `version` (no suben en la búsqueda); su media →
   `usuario_id = ANONIMO`. Siempre: `basada_en_usuario_id = usuario → ANONIMO` en todas las
   recetas (R15; también con "No", para que ninguna respuesta muestre el id eliminado).
3. Soft delete del resto de sus recetas (privadas, o todas si no conserva). `receta_referencias`
   no se toca: las borradas se filtran y se ven como "no disponible".
4. Media que le queda (de recetas borradas ahora o antes) → sin receta (`asociado_en = now()`):
   no se sirve más y la limpieza (§8) la borra a las 24 h.
5. Soft delete de todas sus colecciones.
6. Usuario: `eliminado_en = now()`, `password_hash = NULL`. Borrar todas sus sesiones.

Respuesta `204` + cookie borrada. **Si algo falla adentro** (un bloqueo que no se libera en 3 s,
error de la base) → rollback completo y `503 tiempo_agotado`: la cuenta queda intacta y se
puede reintentar.

Concurrencia: un guardado o cambio de visibilidad bloquea una sola receta y después su media;
no pide nada que el borrado tenga antes, así que no hay deadlock. Si gana el guardado, el borrado
ve lo guardado (una que se acaba de publicar se conserva con "Sí"); si gana el borrado, el
guardado no encuentra la receta (404) o ya no es suya (403): editar, cambiar la visibilidad y
borrar filtran `usuario_id` en el mismo `UPDATE`, porque anonimizar no sube `version` y la lectura
del dueño es anterior al bloqueo (revisión independiente, test
`TestConcurrencia_EscrituraDespuesDeAnonimizarNoLaToca`). Un alta de receta o colección espera
al borrado y responde 401. Una foto subida en ese instante queda huérfana (limpieza a las 24 h).

**Tiempo**: 5000 recetas (el tope) en ~130 ms en el test y ~330 ms sobre la base de carga de 2M
(anonimizar 2500 públicas es lo más caro: escribe los GIN). El usuario real con más recetas de la
carga (503): ~50 ms. La cuenta de sistema no tiene tope pero no se puede borrar, así que este
tiempo sigue acotado para toda cuenta que se puede borrar.

Reglas de visualización: cualquier autor eliminado se muestra como `@anonimo` (texto, sin enlace:
`/@anonimo` es 404). El nick de un usuario eliminado **nunca se libera** (evita suplantaciones).
Decisión confirmada.

## 10. API (resumen; el detalle vive en `api/openapi.yaml`)

Prefijo `/api/v1`. Autenticación por cookie salvo donde se indica "público".

| Método y ruta | Qué hace |
|---|---|
| `POST /auth/registro` · `POST /auth/ingreso` · `POST /auth/salida` · `GET /auth/yo` | Sesión |
| `GET /usuarios/{nick}` (público) | Perfil: nick, cantidad de recetas y colecciones públicas |
| `GET /usuarios/{nick}/recetas` · `/colecciones` (público) | Lo público de esa persona (cursor) |
| `DELETE /usuarios/yo` | Borrado de cuenta (§9; contraseña, 5/hora por usuario) |
| `GET /mis/recetas?q=&tag=&cursor=` | Mis recetas (con `q`/`tag`, búsqueda §6) |
| `GET /mis/tags?prefijo=` | Sugerencias de tags |
| `POST /recetas` · `GET/PUT/DELETE /recetas/{id}` | CRUD (`GET` acepta `?porciones=N`; `GET` público si la receta es pública) |
| `PUT /recetas/{id}/visibilidad` | Privada / pública |
| `GET /recetas/{id}/usada-en` | Recetas visibles que la referencian (cursor) |
| `GET /recetas/referenciables?q=&excluir=` | Autocompletado de `[[` (provisorio hasta la Fase 5) |
| `POST /recetas/{id}/copias` | Copia propia (basadaEn) |
| `GET /buscar/recetas?q=&pagina=` (público) · `GET /buscar/usuarios?q=` (público) | Búsqueda (§6; 60/min por IP) |
| `GET /mis/colecciones?receta=&cursor=` · `POST /colecciones` · `GET/PUT/DELETE /colecciones/{id}` | Colecciones (`GET` público si es pública) |
| `GET/POST /colecciones/{id}/recetas` · `DELETE /colecciones/{id}/recetas/{recetaId}` · `PUT /colecciones/{id}/orden` | Contenido (§7) |
| `POST /media` · `GET /media/{id}/{tamano}` | Fotos (§8). `ResumenReceta.portada` = `mediaId` de la primera |
| `GET /salud` | Healthcheck |

Las escrituras de recetas y la edición de una colección (`PUT /colecciones/{id}`) mandan
`version`; respuesta `409` si no coincide. Agregar, quitar y mover recetas de una colección no (§13.27).

**Código generado:** cada operación lleva el tag de su módulo. Hay una config de
oapi-codegen por tag en `backend/oapi-codegen/<tag>.yaml` (`include-tags`) que genera
el strict server en `internal/<módulo>/http/api.gen.go`; `cmd/server` monta todos en
`/api/v1`. Los schemas comunes (`Problema`) se repiten en cada paquete generado.
`salud` vive en `internal/plataforma/salud/` porque no es un módulo de dominio.
El código generado usa `github.com/oapi-codegen/runtime` (bind de JSON y
parámetros, tipo UUID): es la librería que acompaña al generador.
sqlc, goose y oapi-codegen se registran como `go tool` en un módulo aparte
(`backend/tools/go.mod`) para no mezclar sus dependencias con las del servidor.

## 11. Errores

`application/problem+json`:
```json
{ "type": "about:blank", "title": "La receta está en uso", "status": 409,
  "codigo": "receta_en_uso", "detalle": { "usadaEn": [{"id":"…","nombre":"…"}], "visibles": 1, "ocultas": 2 } }
```
Validación: `422` con `codigo: "validacion"` y `errores: [{campo: "ingredientes[2].cantidad", codigo: "cantidad_invalida"}]`.
Los errores de referencias suman `ref` (el id): `{campo: "pasos[1].texto", codigo: "referencia_invalida", ref: "…"}`.
Los headers extra de un error (ej. `Retry-After`) van en `Problema.Encabezados`, no en el cuerpo.

## 12. Frontend

Rutas:

| Ruta | Pantalla |
|---|---|
| `/ingresar`, `/registro` | Auth |
| `/` | Mis recetas + buscador propio (`?q=`) + filtro por tag (`?tag=`) |
| `/explorar` | Búsqueda pública (pestañas Recetas / Usuarios; `?q=&tab=&pagina=` en la URL; 250 ms de espera al escribir). Cada usuario enlaza a `/@nick` |
| `/recetas/nueva`, `/recetas/:id`, `/recetas/:id/editar` | Editor y detalle (selector −/+ de porciones, "Esta receta usa", "Usada en") |
| `/tags/:tag` | Recetas con ese tag: "Tuyas" (con sesión) y "Públicas" (de otras personas) |
| `/colecciones`, `/colecciones/:id` | Mis colecciones (con sesión) / detalle (público si la colección es pública) |
| `/@nick` | Perfil público (pestañas Recetas / Colecciones, `?tab=`). Se declara como `:arroba`: React Router no admite `@:nick` (el parámetro ocupa todo el segmento) y la página exige el `@` |
| `/cuenta` | Cerrar sesión, eliminar cuenta (pregunta Sí/No → contraseña → confirmación). El menú enlaza "Cuenta" |
| `/cuenta/eliminada` | Pública: a donde lleva eliminar la cuenta (primero navega y después descarta la sesión) |

Accesibilidad y celular (Fase 9; WCAG 2.2 AA verificado con axe en los e2e):
- Enlace "Saltar al contenido" (primer Tab) a `<main id="contenido" tabIndex={-1}>`.
- Foco visible en todo lo enfocable (`:focus-visible` con contorno naranja en `index.css`; los
  campos tienen además su anillo).
- Al cambiar de pantalla el foco pasa al contenido (`useFocoAlNavegar` en `app/Layout.tsx`), salvo
  que la pantalla nueva ya haya enfocado algo suyo.
- Texto secundario en `stone-600` (con `stone-500` no llegaba a 4,5:1 sobre el fondo de la opción
  activa de las listas).
- El menú se acomoda en dos líneas a 375 px (`flex-wrap`), sin menú desplegable: son 4–5 enlaces.
- e2e en dos proyectos: `chromium` (escritorio) y `movil` (375 × 812, táctil) para
  `a11y.spec.ts` y `punta-a-punta.spec.ts`: axe sin violaciones y sin scroll horizontal.

Colecciones:
- "Agregar a colección" en el detalle de una receta (propia o pública ajena; sin sesión, enlace
  para ingresar y volver): diálogo (`role="dialog"`, foco atrapado y devuelto al botón, Escape)
  con mis colecciones (`?receta=&limite=100`) como casillas tildadas si ya la contienen. Tildar
  agrega y destildar quita al instante (optimista; si falla vuelve atrás con el error en la
  fila). "Nueva colección" la crea y le agrega la receta en una sola mutación (sin refetch en
  el medio). Al cerrar se invalidan las listas de colecciones.
- Detalle: el dueño edita nombre y descripción (409 → "Recargar"), cambia la visibilidad, borra,
  sube/baja y quita recetas; "Receta no disponible" sin datos, con "Quitar" solo para el dueño.
- El autor de una receta o colección y el nick del menú enlazan a `/@nick`.

Editor:
- Ingredientes y pasos con agregar / quitar / subir / bajar (sin drag & drop en el MVP).
- Campo cantidad acepta `½`, `1/2`, `1 1/2`, `1,5`, `1.5` → número (`shared/reglas/cantidad.ts`).
- Al escribir `[[` en paso, nota u observación: buscador de recetas (mías + públicas)
  que inserta `[[id|nombre]]` (flechas, Enter/Tab, Escape; el campo conserva su rol de
  texto con `aria-activedescendant`). Debajo del campo: "Usa: …". En modo lectura se
  muestra solo el texto visible: enlace, o el texto + "(receta no disponible)".
- El aviso de ciclo (R6) llega en la respuesta del guardado y el detalle lo muestra una vez
  (viaja en el state de la navegación).
- 409 `receta_en_uso` al borrar o al pasar a privada: diálogo con la lista y "Borrar igual" /
  "Hacerla privada igual" (reenvía con `?confirmar=true`).
- Tags tipo "chips" con sugerencias de `/mis/tags`.
- **Listas flotantes** (sugerencias de tags y autocompletado de `[[`, `shared/hooks/useListaFlotante.ts`):
  `position: absolute` junto al campo, así abrirlas o cerrarlas no mueve la página. Se abren
  debajo; si ahí no entran y arriba hay más lugar, encima, con el alto limitado al espacio libre
  (máx. 240 px, después scroll). Se cierran con Escape y al salir del campo (clic afuera).
  Escala de z-index: listas flotantes `z-20`, diálogos modales `z-30`.
- Fotos: se suben al elegirlas (`POST /media`, una por archivo) y aparecen en miniatura con
  "Portada" en la primera; subir / bajar, quitar y descripción. "Guardar" espera a que
  terminen. Errores por archivo según `codigo`. Hasta 10. En el detalle, galería (pantalla
  + miniaturas); en "Mis recetas", la portada en miniatura con alto fijo (no salta).
- Si `PUT` devuelve `409 conflicto_version`: avisar y ofrecer **recargar** (se pierden
  los cambios locales) o **guardar igual** (reenvía con `detalle.versionActual` y pisa
  la otra versión por decisión explícita). Sin merge automático.
- Cambios sin guardar: aviso al navegar (`useBlocker`) y al cerrar la pestaña (`beforeunload`).
- El texto a medio escribir en tags se agrega como tag al salir del campo y al guardar;
  mientras se escribe se ve una vista previa del tag normalizado (mismo tamaño que el chip,
  para que al confirmarlo no se mueva la pantalla y no se pierda el clic en "Guardar").

## 13. Ajustes al spec (decididos para el MVP)

1. **Claves JSON sin tildes**: `version` y `descripcion` (no `versión`, `descripción`).
2. **camelCase en todo**: `usuarioId` (no `usuario_id`) en la API.
3. **`orden` empieza en 0** en todas las listas (el ejemplo mezclaba 0 y 1). El servidor lo reasigna.
4. **`basadaEn`** es objeto `{recetaId, usuarioId}` o `null`. En la respuesta es `null` también
   cuando quien mira no puede ver la original (privada ajena o borrada): solo viene
   `basadaEnResuelta: {disponible: false}`, sin ids (R8). En la base no cambia nada (R15 igual).
   Decisión confirmada en la Fase 8.
5. **`archivo` de foto** se llama `mediaId`.
6. **La respuesta agrega** `autor: {nick}`, `referenciasResueltas` y `avisos` (no se guardan).
7. **Recetas privadas al borrar cuenta** con `conservarPublicas=true`: se eliminan (R15 solo habla de públicas).
8. **Referencias inválidas al guardar** (id inexistente o no visible para el autor) → error, no "no disponible". "No disponible" es solo para lo que deja de ser visible después.
9. **`unidad`** deja de ser texto libre sin reglas: lista cerrada + "otra" (§5.1).
10. **Tags** `limón` y `limon` cuentan como repetidos (el spec solo hablaba de mayúsculas).
11. **Escalado sin pisar cantidades**: en la respuesta `cantidad` es siempre la guardada;
    lo escalado va en `cantidadEscalada` / `cantidadMostrada`, con `porcionesElegidas` en
    la raíz (§5 decía que `cantidad` venía escalada: un cliente que guardara esa respuesta
    pisaría las cantidades sin que R13 lo frene).
12. **Escritura sobre receta pública ajena → `403 sin_permiso`** (su existencia ya es
    pública). Privada ajena, borrada o inexistente → `404` como en la lectura.
13. **Cantidad sin unidad** (`3` huevos, `unidad: null`) se muestra como conteo sin texto
    (`"1 ½"`), igual que `unidad`. Casos agregados a `testdata/compartido/escalado.json`.
14. **Referencias viejas que dejaron de ser visibles se aceptan al volver a guardar**: §13.8
    se aplica solo a los ids **nuevos** (los que no estaban en `receta_referencias`). Si no,
    el autor de la salsa crema no podría guardar ningún cambio cuando la bechamel ajena
    pasa a privada o se borra. Decisión confirmada.
15. **"Receta no disponible" conserva el texto del autor**: se ve `bechamel (receta no
    disponible)`, sin enlace. "bechamel" lo escribió el autor de la receta que referencia;
    de la receta oculta no se muestra nada. En el aviso de ciclo, las recetas del camino
    que el autor no puede ver no se nombran: se cuentan en `ocultas`. Decisión confirmada.
16. **Pasar a privada también pide confirmación** si la usan recetas de otras personas:
    `PUT /recetas/{id}/visibilidad` sin `?confirmar=true` → `409 receta_en_uso` con el mismo
    detalle que R7. Las recetas propias no cuentan (el dueño la sigue viendo). Agregado
    acordado en la Fase 3.
17. **Fotos: sin HEIC y sin original.** El servidor acepta JPEG, PNG y WebP; HEIC →
    `415 formato_no_soportado` (no hay decodificador en Go puro sin cgo salvo uno en
    wasm con libde265, LGPL). El `<input>` declara `accept="image/jpeg,image/png,image/webp"`
    y Safari en iOS convierte a JPEG. No se guarda el original (trae EXIF/GPS y nunca se
    sirve): solo miniatura y pantalla; sale `clave_original`. Decisiones confirmadas.
18. **Memoria por píxeles**: presupuesto `MEDIA_MEMORIA_MB` con peso `ancho × alto × 10`
    en lugar de un límite por cantidad de procesos (acordado en la Fase 4).
19. **Sesión y límite antes del cuerpo** en `POST /media` (acordado en la Fase 4).
20. **Dentro de cada nivel de búsqueda, la más nueva primero** (no `ts_rank`): con palabras
    comunes había que rankear todas las coincidencias (240–480 ms con 84k); por fecha se
    recorre un índice ordenado y se corta en la página (< 1 ms). El orden nombre > tags >
    ingredientes no cambia. Decisión confirmada en la Fase 5.
21. **Errores de tipeo con corrector** en lugar de `%`/`<%` sobre los nombres (250–310 ms
    con 670k públicas): vocabulario + nueva búsqueda + `correccion` en la respuesta, solo
    si la exacta no trae nada. Decisión confirmada en la Fase 5.
22. **La consulta se arma en Go** (`to_tsquery` con las palabras) y no con
    `websearch_to_tsquery`: este no deja usar prefijo ni pesos, y así el usuario no puede
    meter operadores.
23. **Protecciones de la búsqueda pública**: 60/min por IP, `statement_timeout` de 2 s y
    hasta 8 palabras (acordado en la Fase 5).
24. **`409 receta_en_uso` cuenta hasta 1000** en visibles y ocultas; más allá, `masDe: true`
    ("más de 1000"). Con 90k referencias, contar todo tardaba 120 ms. Decisión confirmada.
25. **Autocompletado de `[[`** (sigue aparte de la búsqueda: es por nombre y con las propias
    primero): propias por índice de usuario y después públicas de otros, en ventana o por
    índice como la búsqueda, la más nueva primero (antes: por similitud, 108–141 ms con "sal").
    Decisión confirmada.

26. **Límites de colecciones** (el spec no los fija): 100 colecciones por usuario, 500 recetas
    por colección (cuentan las no disponibles), nombre 1–100, descripción hasta 1000.
    Decisión confirmada en la Fase 6.
27. **`version` solo para los datos de la colección** (nombre, descripción, visibilidad).
    Agregar, quitar y mover son operaciones puntuales e idempotentes: si llevaran `version`,
    tildar en el diálogo daría 409 por cualquier cambio hecho en otra pestaña. Se serializan
    bloqueando la colección. Decisión confirmada en la Fase 6.
28. **Reordenar mueve una receta a una posición** (`{recetaId, posicion}`) en lugar de mandar
    la lista entera: funciona con la colección paginada. Decisión confirmada en la Fase 6.
29. **El id de una receta no disponible solo lo recibe el dueño de la colección** (para quitarla).
    Otra persona recibe `{disponible: false}` sin nada más.
30. **Tope de 5000 recetas vigentes por usuario** (privadas y públicas; las borradas no cuentan):
    `422 demasiadas_recetas` en el campo `recetas`. El spec no fija uno; acota lo que bloquea y
    escribe el borrado de cuenta (< 4 s como criterio). `make seed` genera hasta 600. Decisión
    confirmada en la Fase 7. Desde la cuenta de sistema (§13.38) es por cuenta:
    `usuarios.tope_recetas`, por defecto 5000.
31. **Borrar la cuenta falla entero o no falla**: cualquier error dentro de la transacción
    (incluido `lock_timeout`) → rollback y `503 tiempo_agotado`. Decisión confirmada en la Fase 7.
32. **R15 siempre**: `basada_en_usuario_id` pasa a `@anonimo` con "Sí" y con "No" (§9 decía solo
    con "Sí"). Decisión confirmada en la Fase 7.
33. **Copiar convierte en texto las referencias que quien copia no ve**: `[[id|bechamel]]` →
    `bechamel`. Con §13.8 la copia daría `referencia_invalida` y sería imposible. Quien copia ya
    veía "bechamel (receta no disponible)" (§13.15), y la copia no guarda filas de
    `receta_referencias` hacia recetas que no ve (el autor las vería en "ocultas" de R7 y §13.16).
    Si la referenciada vuelve a ser pública, la copia no recupera el enlace. §13.8 sigue valiendo
    para crear y editar. Decisión confirmada en la Fase 8.
34. **`basadaEn` es la receta copiada (la inmediata)**, no la primera de la cadena (el spec decía
    "la receta original", ambiguo): la que quien copia vio, sin seguir cadenas que pasan por
    recetas privadas o borradas. Decisión confirmada en la Fase 8.
35. **Se puede copiar cualquier receta visible** (también una propia, privada o pública); el botón
    del front aparece solo en las públicas ajenas (PLAN Fase 8). Decisión confirmada en la Fase 8.
36. **La respuesta agrega `basadaEnResuelta`** (`{disponible, nombre?, autor?}` o `null`), como
    `referenciasResueltas` (amplía §13.6). Decisión confirmada en la Fase 8.

37. **Las referencias que quien mira no ve llegan con un id de reemplazo**: para quien no es el
    autor, cada `[[id|texto]]` a una receta oculta (privada ajena o borrada) pasa a
    `[[00000000-0000-0000-0000-00000000000n|texto]]` (n = 1, 2… en orden de aparición) en el texto,
    en `referencias` y como clave de `referenciasResueltas` (`{disponible: false}`). El texto del
    autor queda (§13.15). El autor recibe los ids reales (los necesita para editar, §13.14). Así la
    respuesta no lleva el id de una receta que no se ve, como `basadaEn` (§13.4) y las colecciones
    (§13.29). El id de reemplazo es versión 0: nunca es una receta. Decisión confirmada en la Fase 9.

38. **Cuenta de sistema `@recetario`** (catálogo de plantillas; el spec no la prevé):
    `usuarios.es_sistema` y `usuarios.tope_recetas` (migración 00015). Sin tope de recetas
    (`tope_recetas = NULL`, que un `CHECK` solo permite con `es_sistema`); `DELETE /usuarios/yo`
    → `403 cuenta_sistema` sin tocar nada; el perfil público agrega `esSistema` y el front muestra
    "Cuenta oficial" junto al nick; `recetario` está reservado para el registro web pero puede
    ingresar. Se crea y se rota su contraseña con `make cuenta-sistema` (§4). Sus recetas se
    cargan con los endpoints de siempre y cumplen todas las demás reglas (R1–R15).

39. **Secciones dentro de la receta** (Fase 10; el spec no las tenía): título opcional `seccion` por
    ítem en ingredientes y en pasos (independientes), en lugar de listas anidadas: el agregado y el
    JSONB no cambian de forma, las recetas viejas se leen igual (sin migración: las claves nuevas
    son `omitempty`) y el orden sigue siendo uno solo (R3). Los ítems **seguidos** con la misma
    `seccion` (texto exacto después de recortar y NFC; mayúsculas cuentan) forman un grupo; el mismo
    título en dos tramos son dos grupos. Hasta 20 títulos distintos por lista y 100 caracteres por
    título; códigos nuevos `demasiadas_secciones` y `rango_invalido`. Los pasos se numeran de corrido
    (1..N) con los títulos intercalados. La búsqueda no indexa los títulos; las copias los copian tal
    cual. En el editor las secciones son filas de título intercaladas (cada ítem es del título de
    arriba); un título vacío deja sus ítems sin sección. Decisión confirmada en la Fase 10. El spec
    (§1, R2, §5) ya lo incluye.
40. **Cantidades con rango** (Fase 10): `cantidadMax` opcional, `cantidad` es el mínimo (§5.1). Al
    mostrar, en métricas la unidad la decide el máximo, **salvo** que el mínimo en esa unidad redondee
    a 0 o al mínimo de la precisión: entonces cada extremo va en su propia unidad con su regla
    (`4 g–4 kg` y no `0,01–4 kg`). Extremos iguales al redondear → un solo valor; plural según el
    máximo; guion corto (`–`). Casos en `cantidad.json` y `escalado.json`. Decisión confirmada en la Fase 10.

## 14. Pendientes / a decidir más adelante

Repaso al cerrar el MVP (Fase 9). Las decisiones de cada fase siguen en §14.4.

### 14.1 Resueltos

- **Barrido global de sesiones vencidas** (duda de la Fase 1): tarea cada hora en el proceso, en
  lotes de 1000, por el índice `sesiones_expira_en` (00013, §4). Fase 9.
- **Ids de recetas ocultas en las referencias** (encontrado en la revisión de visibilidad de la
  Fase 9): quien no es el autor recibe ids de reemplazo (§13.37).
- **Perfil de `@anonimo`** (Fase 6): `404`, decidido en la Fase 7.
- **Limpieza de media con archivos compartidos** (Fase 7): el `DELETE` dice si la clave sigue en
  uso y la última fila borra los archivos (§8, Fase 8).
- **R7 y "Usada en" con volumen** (Fase 3, "revisar con `make seed`"): medido sobre la base de
  carga en la Fase 5; el conteo del 409 tiene tope de 1000 (§13.24, 120 → 15 ms).
- **Autocompletado provisorio de `[[`** (Fase 3): reescrito en la Fase 5 con ventana o índice como
  la búsqueda (§13.25); sigue en `/recetas/referenciables` porque prioriza las propias.
- **Base de carga al día**: se recreó en la Fase 9 con todas las migraciones y colecciones; las
  migraciones nuevas se aplican con `make carga-migrar`.
- **Vulnerabilidades**: `make auditar` (govulncheck + `npm audit --omit=dev`). En la Fase 9 se subió
  Go a 1.27.4 por GO-2026-6859 (`net/http`, `MaxBytesReader`) y GO-2026-6809 (`crypto/x509`).

### 14.2 Abiertos en el MVP (riesgo aceptado; ninguno bloquea el lanzamiento)

- **Trabar el ingreso de un nick** con muchas IPs (100/hora por nick, §4). Si pasa: captcha o
  demora progresiva.
- **Rate limit en memoria**: con más de una instancia cada una cuenta por su lado (§4 `Limitador`;
  pasa a Redis con la segunda instancia).
- **Ciclos de referencias**: dos guardados simultáneos (A→B y B→A) pueden no ver el ciclo, y si
  se agotan los 5000 caminos no hay aviso. Es un aviso, no bloquea.
- **Tags con letras como `ø` o `æ`**: la forma sin tildes de Go/TS y la de `unaccent` podrían no
  coincidir (los casos de `formaBusqueda` coinciden).
- **Paginación por cursor**: editar una receta mientras se pagina puede moverla de página.
- **Fotos**: imaging solo lee la orientación EXIF de JPEG; la media de una receta borrada suelta
  (no la cuenta) queda en disco mientras exista la receta borrada.
- **Corrector de tipeo**: una palabra nueva tarda hasta una hora en entrar al vocabulario.
- **Riesgos aceptados en la revisión independiente** (después de la Fase 9):
  - **R7 y §13.16 sin bloqueo contra guardados ajenos**: si otra persona guarda una referencia nueva
    mientras el dueño borra la receta (o la hace privada) sin `confirmar`, el chequeo de "en uso" no
    la ve y no se pide confirmación; la referencia queda "no disponible". Arreglarlo leyendo las
    referencias nuevas `FOR SHARE` en `validarReferencias` abre un deadlock entre dos guardados que
    se referencian mutuamente (X→Y y Y→X a la vez). Igual que los ciclos de arriba: es un aviso.
  - **`ocultas` del aviso de ciclo** (R6) deja inferir que una privada ajena del camino usa la
    receta del autor: es consistente con las `ocultas` de R7 (§13.15), que ya cuentan las privadas
    ajenas que la usan.
  - **Una cuenta eliminada se puede detectar**: su perfil da `404` y registrar su nick da `409
    nick_tomado`. Es consecuencia de no liberar nicks (§9, evita suplantaciones).
  - **`usuarioId` es un UUIDv7**: cualquier receta pública trae el del autor (y `basadaEn.usuarioId`),
    y con él el milisegundo del registro. Se arregla después del MVP (§14.3).
- **Pendiente para el despliegue** (no hay deploy en el MVP): HSTS, `Secure` en la cookie,
  `X-Forwarded-For` desde el proxy y servir el SPA con sus headers. Ver §15.4.

### 14.3 Después del MVP

- Cambio de nick y de contraseña.
- Recuperación de contraseña (en el MVP no hay): códigos de recuperación o email opcional.
- Moderación / denuncias de recetas públicas.
- Redis (sesiones, rate limit) y S3 (con URL firmadas) cuando haya más de una instancia.
- App móvil: la API ya es independiente del front; el escalado está documentado para replicarlo.
- Fotos: redimensionar en el navegador antes de subir; HEIC si aparece un decodificador sin cgo.
- Búsqueda: motor dedicado (Meilisearch/Typesense) detrás de la misma interfaz si deja de
  cumplirse el p95 (§6); corrector también en "Mis recetas".
- Editor: arrastrar y soltar para reordenar; restaurar recetas borradas (el soft delete lo permite,
  no hay pantalla).
- Respuestas: reemplazar `usuarioId` (y `basadaEn.usuarioId`) por `esMia` para no exponer ids de
  usuario con fecha de registro (§14.2). Cambia el contrato: `openapi.yaml` primero.

### 14.4 Decisiones por fase

- **Fase 1 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - "Rate limit por IP y por nick" en el registro: el nick todavía no existe, así que el registro limita solo por IP.
  - Con los límites de §4 sigue siendo posible trabar el ingreso de un nick usando muchas IPs (100/hora). Se acepta en el MVP; si pasa, sumar captcha o demora progresiva.
  - IP del cliente = `RemoteAddr`. Cuando haya un proxy delante (deploy), confiar en `X-Forwarded-For` solo desde la IP del proxy.
  - Sesiones vencidas: se borran las del usuario cuando ingresa. ~~Falta un barrido periódico global~~ → resuelto en la Fase 9 (§4).
  - `yo` está en la lista de reservados aunque tiene 2 caracteres (< 3, nunca es válido): queda por si cambia el mínimo, porque `/usuarios/yo` es una ruta.
  - La condición del tope de 365 días en `SesionVigente` es redundante con el `CHECK` de la tabla + `expira_en > now()`; queda como defensa.
- **Fase 2 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - Plural en cocina y conteo según el valor **ya redondeado** (1,05 taza → `"1 taza"`).
  - Unidad conocida: se compara recortada y en minúsculas contra la lista (`"Taza"` = `taza`);
    "otra" se muestra tal cual se escribió.
  - En "otra", si el redondeo da 0 se muestra `0,1` (como en las métricas).
  - Límites que el spec no fija: nombre 1–200, `porcionesBase` y `?porciones` 1–1000,
    ingredientes ≤ 100 (nombre 1–200, unidad ≤ 30, nota ≤ 1000), pasos ≤ 100 (1–5000),
    observaciones ≤ 50 (1–2000). Las filas vacías el editor las descarta antes de enviar.
    Códigos: `nombre_vacio`, `texto_vacio`, `muy_largo`, `demasiados_elementos`,
    `porciones_invalidas`, `cantidad_invalida`, `id_repetido`, `foto_invalida`,
    `tag_muy_largo`, `demasiados_tags`, `visibilidad_invalida`, `limite_invalido`.
  - R2 en el back: la API recibe `cantidad` como número y valida `> 0`, `≤ 1.000.000` y
    finito; el parseo del texto vive en el front (Go tiene el mismo parser para los casos compartidos).
  - `fotos` llega vacío hasta la Fase 4: cualquier foto → `422 foto_invalida`.
  - Los ítems conservan el `id` que mandan (UUID, sin repetir → `id_repetido`); los nuevos
    reciben UUIDv7. `orden` lo reasigna el servidor por posición.
  - Cambiar la visibilidad usa `version` y la sube, igual que una edición.
  - `DELETE /recetas/{id}` no lleva `version` (no hay cuerpo). `409 receta_en_uso` y `?confirmar` llegaron en la Fase 3 (§5).
  - `GET /mis/recetas` solo pagina por cursor (`limite` 1–50, por defecto 20); `q` y `tag` son de la Fase 5.
    La primera página usa un cursor "infinito" (`9999-12-31`, `uuid` máximo) para que la
    query no tenga `OR` y el índice acote el rango. Editar una receta mientras se pagina puede
    moverla de página (aceptado).
  - Forma sin tildes: la deduplicación de tags usa NFD + quitar marcas en Go/TS y
    `tags_busqueda` usa `unaccent`. Coinciden en los casos de `formaBusqueda`; letras como
    `ø` o `æ` podrían diferir (aceptado en el MVP).
  - `autor.nick` sale de `usuarios.Servicio.NickDe` (puerto `recetas.Autores`); un autor eliminado se ve como `anonimo`.
  - El indicador de salud de la Fase 0 pasó al pie de la página; `/` es "Mis recetas".
  - e2e: `make test-e2e` recrea la base `recetario_e2e` y levanta una API (:8081) y un Vite (:5174)
    propios; nunca reutiliza una API abierta (la de dev apunta a la base de desarrollo).
- **Fase 3 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - Tope de **50 recetas distintas** referenciadas por receta (`demasiadas_referencias`, campo
    `referencias`): el spec no fija uno y acota el recorrido de ciclos.
  - R5 al crear no puede pasar (el id lo genera el servidor): una referencia a un id que todavía
    no existe es `referencia_invalida`. `referencia_propia` aplica al editar.
  - Ciclos: profundidad máx. 10 saltos y hasta 5000 caminos explorados. Si el tope se agota sin
    encontrar ciclo, no hay aviso (es un aviso, no bloquea). Dos guardados simultáneos (A→B y
    B→A en transacciones distintas) pueden no ver el ciclo: se acepta.
  - Una receta borrada no continúa un ciclo. Sus filas de `receta_referencias` quedan (se filtran
    con `eliminado_en`); las que apuntan a ella se muestran como "no disponible".
  - `409 receta_en_uso` lista hasta 20 (`usadaEn`) + `visibles` (total visible) + `ocultas`.
    "Usada en" se pagina por cursor (un caldo base público puede tener miles).
  - Sin backfill de `receta_referencias` para recetas de la Fase 2 (no hay datos reales): se
    recalcula en el próximo guardado.
  - El nick del autor en "Usada en" y en el autocompletado sale de `usuarios.NicksDe` (una
    consulta por página, sin N+1).
  - El autocompletado de `[[` usa `GET /recetas/referenciables` hasta la búsqueda de la Fase 5.
    Con `q` < 3 caracteres solo busca en las propias porque el índice trigram no sirve para
    menos de 3.
  - `EXPLAIN ANALYZE` del conteo de R7 con un caldo que usan 5000 de ~42k recetas: Seq Scan
    sobre `recetas` + Hash Join (5,8 ms), porque son el 12 % de la tabla. Con más volumen el
    planner pasa a nested loop por PK; revisar con `make seed` en la Fase 5.
- **Fase 4 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - `asociado_en` (no estaba en §3): sin él, una foto quitada de una receta vieja se borraría en
    la próxima pasada de la limpieza (su `creado_en` es viejo). Las 24 h cuentan desde que quedó sin receta.
  - La media de recetas borradas (soft delete) no se limpia: queda asociada y da 404 (la receta
    no se ve). Liberarla perdería la foto si un día se restaura. En la Fase 7: al borrar la
    **cuenta** sí se libera (no hay restauración); un borrado de receta suelto sigue igual.
  - imaging solo lee la orientación EXIF de JPEG: un PNG/WebP con orientación (raro) se muestra como viene.
  - No se redimensiona en el navegador antes de subir (ahorraría datos móviles): para después.
  - Un `tamano` desconocido en `GET /media/{id}/{tamano}` da 404 (el código generado no valida el enum).
  - El orden de la limpieza es fila → archivos (el plan decía archivos → fila): así una foto que
    se asocia mientras corre la limpieza no queda sin archivos.
  - `ResumenReceta.portada` sale de `fotos->0->>'mediaId'` en la misma query del listado (sin join).
- **Fase 5 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - Varias palabras repartidas entre campos ("salsa" en el nombre y "tomate" en los
    ingredientes) caen en el nivel 1: el nivel 3 exige todas en el nombre.
  - Una consulta de solo stopwords ("de la") no encuentra por texto completo; queda el `LIKE` del nombre.
  - `/mis/recetas?q=` no corrige errores de tipeo (el vocabulario es de las públicas).
  - `/tags/:tag`: en "Públicas" no se repiten las propias (ya están en "Tuyas").
  - El vocabulario del corrector se refresca cada hora: una palabra nueva tarda hasta una hora en corregirse.
  - Postgres de `docker-compose.yml` con `shared_buffers=1GB effective_cache_size=4GB work_mem=16MB
    maintenance_work_mem=512MB` (la VM de Docker necesita 6 GB o más). Medir con eso; en producción,
    un Postgres administrado con al menos esa memoria.
  - k6 corre por Docker (`grafana/k6:1.4.2`) contra una API en :8082 sin rate limit (sale de una sola IP).
  - Migraciones 00006–00009: la 00006 quedó con índices que después no alcanzaron; en lugar de
    editarla (ya estaba aplicada en la base de carga) se agregaron 00007–00009.
- **Fase 6 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - §2 decía que recetas exponía `Visibilidad` y `Resumenes`: no existían (solo `PuedeVerReceta`).
    Se implementó `ResumenesVisibles` (cubre ambas) y se corrigió §2.
  - §3 no fijaba CHECK, FK ni contador en `colecciones`: se agregaron (00010), con `cantidad_recetas`.
  - El índice `recetas_usuario_visibilidad` (Fase 2, "perfil público") no tenía `id` para el keyset:
    00010 crea `recetas_usuario_publica` (parcial) y lo borra (la 00003 no se edita).
  - El perfil se reparte entre módulos (§2) en lugar de vivir todo en usuarios.
  - Perfil de `@anonimo`: `404` por ahora (sus recetas llegan en la Fase 7; decidir ahí si se muestra).
    Decidido en la Fase 7: sigue `404`.
  - Una colección pública muestra a otras personas las no disponibles como "no disponible" (sin id),
    no las esconde (como dice §7). `cantidadRecetas` las cuenta (es lo que ocupa el tope).
  - Pasar una colección a privada no pide confirmación (nadie depende de ella como con R7).
  - El dueño de una colección pública ve un aviso fijo ("las recetas privadas que agregues solo
    las ves vos"), no una marca por receta: `ResultadoReceta` no trae la visibilidad.
  - Con conjuntos chicos por usuario (≤ 100 colecciones, cientos de públicas) Postgres elige
    bitmap + Sort de esas filas en algunas páginas: más barato que el recorrido ordenado (< 0,2 ms).
  - `make seed` genera colecciones con su propio generador aleatorio (derivado de la semilla): las
    recetas de `make carga` siguen siendo las mismas que en la Fase 5.
  - Las colecciones de un usuario eliminado se borran en la Fase 7 (§9 paso 5).
- **Fase 7 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - La contraseña se verifica **antes** de la transacción (§9 la ponía adentro): argon2 tarda y usa
    64 MiB; adentro se vuelve a verificar la cuenta con `FOR UPDATE`.
  - Contraseña incorrecta → `403 contrasena_incorrecta` y no 401: el front lee 401 como "tu sesión
    venció", y la sesión sigue valiendo.
  - La media la mueve o libera recetas por su puerto `Fotos` (§2 no la mencionaba).
  - Media de la cuenta borrada: se libera y la limpieza la borra a las 24 h (§14 Fase 4). **Para la
    Fase 8**: las copias comparten claves de archivo con la original; la limpieza tendrá que
    verificar que ninguna otra fila use la clave antes de borrar el archivo.
  - Perfil de `@anonimo`: `404`. Junta recetas de muchas cuentas sin relación entre sí; la búsqueda
    ya las encuentra. El front muestra `@anonimo` sin enlace (`shared/ui/EnlaceAutor.tsx`).
  - Altas en carrera con el borrado: recetas bloquea la cuenta al crear (`BloquearVigente`, que
    también serializa el tope de 5000) y colecciones filtra `eliminado_en` en su bloqueo; las dos
    responden 401 si la cuenta se eliminó mientras esperaban. Antes podían dejar filas huérfanas.
  - `conservarPublicas` es `*bool` en Go (`x-go-type`): el strict server no valida `required` y un
    `false` por omisión borraría las públicas.
  - Después de borrar, la app va a `/cuenta/eliminada` (pública) y no a `/ingresar`: navegar a una
    ruta de invitados con la sesión todavía cargada rebotaba, y descartar la sesión antes hacía que
    `/cuenta` (protegida) redirigiera primero.
  - La base de carga estaba en la migración 00009: se le aplicaron 00010 y 00011 para medir.
  - **e2e intermitente de tags** (`recetas.spec.ts` › "tags normalizados", 5/30 con 8 workers):
    no era el texto pendiente. Al enfocar Tags, la sugerencia pide `/mis/tags?prefijo=` (el
    prefijo con espera de 250 ms todavía está vacío) y el cuadro "Ya usaste:" aparecía **en el
    flujo**, empujando "Guardar". El `mousedown` del clic sacaba el foco, el cuadro se cerraba, el
    botón subía y el clic se perdía; bajo carga la respuesta llegaba justo en ese momento. Le pasaba
    también a una persona real. Arreglo: las sugerencias flotan (y la lista de `[[`, que ya era
    `absolute`, se da vuelta en el borde inferior), y los chips reales tienen borde transparente de
    1 px como la vista previa (había 2 px de diferencia). Regresión en `e2e/listas-flotantes.spec.ts`
    (un solo clic guarda y un solo POST; "Guardar" no se mueve al abrir ni al cerrar; cerca del borde
    se abre hacia arriba y entera en pantalla). El test de tags carga los 21 con Enter y espera los
    21 chips antes de guardar.
- **Fase 8 — decisiones tomadas sobre dudas del doc** (revisar si algo cambia):
  - La duda de la Fase 7 sobre la limpieza (archivos compartidos) se resolvió en §8 "Archivos
    compartidos": el `DELETE` dice si la clave sigue en uso y la última fila borra los archivos.
  - La media de la copia nace sin receta (`asociado_en` nulo) y el guardado de la copia la asocia en
    la misma transacción: se reutiliza todo el pipeline de `Crear` (validación, `Asociar`, derivados).
  - `Duplicar` genera los ids (UUIDv7) en Go y los pasa en pares con `unnest … WITH ORDINALITY`
    (sqlc no acepta `unnest` de dos arreglos). Usa `media_receta` (3 filas por receta); `BorrarMedia`
    usa la PK y `media_clave_pantalla` (EXPLAIN en `media/postgres/repositorio_test.go`).
  - El nombre de la copia es el mismo (sin "Copia de"): "Basada en" ya dice de dónde viene.
  - Si la original deja de verse y después vuelve a ser pública, "Basada en" vuelve a mostrarla
    (se resuelve en cada lectura).
  - La salsa de `armarEscenario` (tests de la Fase 7) sigue marcándose "basada en" por SQL: su
    contenido no es una copia. Las copias reales están en `cmd/server/copias_test.go`.
- **Fase 9 — decisiones tomadas** (revisar si algo cambia):
  - Los e2e corren contra el build de producción (`vite build` + `vite preview`) con la CSP real, no
    contra `vite dev` (decisión confirmada). Tarda ~5 s más en arrancar.
  - Ingreso en la prueba de carga: umbral propio de p95 < 500 ms (argon2id m=64 MiB, t=3; §4). El
    resto de los endpoints mantiene p95 < 150 ms con el ingreso corriendo en paralelo. Decisión confirmada.
  - Las escrituras de k6 las hacen 20 cuentas `k6_*` nuevas por corrida y quedan en `recetario_carga`
    (decisión confirmada).
  - `pg_stat_statements` se precarga en el Postgres de `docker-compose.yml`; la extensión la crea
    `carga/correr.sh` en la base de carga (no es una migración: en producción depende del proveedor).
  - El barrido de sesiones usa `= ANY(ARRAY(…))`: con `IN (…)` el planner borraba con un semi join
    por hash y Seq Scan de toda la tabla (lo atrapó el test de `EXPLAIN`).
  - `make auditar` queda fuera de `make lint` porque necesita red.
  - Revisión de índices: solo se borra un índice si es redundante de verdad (otro cubre las mismas
    consultas), con migración nueva y `EXPLAIN` antes y después (decisión confirmada). Se borraron
    `recetas_nombre_trgm`, `recetas_doc` y `recetas_tags` (00014); los demás sin uso en k6 se quedan
    porque sirven a caminos que k6 no recorre (detalle en PLAN Fase 9).
  - e2e intermitente (1 de 5 con 8 workers): navegar justo después de "Cerrar sesión" o de un tilde
    optimista cortaba el pedido en vuelo. Los tests esperan el resultado (la salida o la respuesta
    del `POST`) antes de navegar; la app no cambia (muestra "Cerrando sesión…" mientras tanto). El
    test de teclado espera el formulario antes del primer Tab, y las marcas de los specs nuevos usan
    `nickUnico` (con `Date.now()` solo, dos repeticiones podían coincidir).
  - `#tag` en las públicas pasó a ventana + índice como la búsqueda (§6): lo encontró la revisión de
    índices, no k6 (k6 solo pedía tags comunes; ahora también raros).
  - El menú no se volvió desplegable en el celular: con `flex-wrap` entra en dos líneas y no hay
    nada que abrir o cerrar.
- **Fase 10 — decisiones tomadas** (revisar si algo cambia):
  - Códigos nuevos: `rango_invalido` (máximo sin cantidad o `≤` mínimo) y `demasiadas_secciones`.
    Un máximo fuera de R2 sigue siendo `cantidad_invalida`. `60-60` es `rango_invalido` (no se
    convierte en "60").
  - Separadores de rango: `-`, `–`, `—` y ` a ` (minúscula, con espacios): `60a70` y `60 A 70` no son
    rango. En el editor, un solo campo de texto (no dos campos min/max).
  - Secciones "distintas" = texto exacto después de recortar y NFC: `Masa` y `masa` son dos.
  - Ítems sin sección después de una sección (solo si llegan así por la API; el editor lo arma con un
    título vacío): en el detalle se ven como un grupo sin título.
  - El agrupamiento vive solo en el front (`shared/reglas/secciones.ts`); el back guarda `seccion`
    por ítem y valida largo y cantidad. Por eso no hay casos compartidos de secciones.
  - Las etiquetas accesibles de los títulos llevan la lista ("Título de la sección 2 de
    ingredientes") para no repetirse entre ingredientes y pasos.
  - `make seed` y la base de carga no generan secciones ni rangos (no cambian las consultas).

## 15. Seguridad (Fase 9)

### 15.1 Headers

| Header | API (`plataforma/http.EncabezadosSeguridad`, todas las respuestas) | SPA (`frontend/seguridad.ts`, `vite preview`) |
|---|---|---|
| `Content-Security-Policy` | `default-src 'none'; frame-ancestors 'none'` (es JSON o una imagen: no carga nada) | `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'` |
| `X-Frame-Options` | `DENY` | `DENY` |
| `Referrer-Policy` | `no-referrer` | `no-referrer` |
| `X-Content-Type-Options` | `nosniff` | `nosniff` |
| `Cache-Control` + `Vary` | `private, no-store` + `Vary: Cookie` (`plataforma/http.SinCache`), salvo `GET /media/{id}/{tamano}` (`private, no-cache` + `ETag`, §8) | — |

- `SinCache`: casi todo lo que responde la API depende de quién mira (recetas privadas, `/mis/*`,
  `/auth/yo`); un CDN o proxy que cachee por URL (la cookie no es parte de la clave) se lo serviría
  a otra persona (R8), y el navegador no lo guarda para "atrás" después de cerrar sesión. Los
  errores ya llevaban `no-store` (`Escribir`).

- La CSP del SPA no tiene `'unsafe-inline'`: el build de Vite no deja scripts ni estilos en línea,
  y los `style` de React (listas flotantes) se aplican por CSSOM, que la CSP no frena. `blob:` es
  para la vista previa de las fotos al subirlas.
- En `vite dev` la CSP permite `'unsafe-inline'` (el preámbulo de React Refresh y el CSS
  inyectado) y `ws:` (HMR). Solo en desarrollo.
- Los e2e corren contra `vite build` + `vite preview` con la CSP real y fallan si el navegador
  informa una violación de CSP o un error de JavaScript (`e2e/fixtures/comun.ts`).
- `Referrer-Policy: no-referrer`: los enlaces a recetas no le dicen a otro sitio qué receta se
  estaba mirando (los ids son de la URL).

### 15.2 Visibilidad: qué ve cada uno

Probado endpoint por endpoint en `cmd/server/visibilidad_test.go` (todos los módulos reales): como
otra persona y sin sesión, sobre una receta privada (con foto, tags, ingredientes, pasos y
observaciones con marcas únicas), una borrada que era pública, una pública que referencia a las
dos, una copia pública de la privada, una colección privada y una pública con la privada y la
borrada adentro. Ningún cuerpo contiene las marcas ni los ids ocultos.

| Pedido de otra persona (o sin sesión) | Receta privada ajena / borrada | Colección privada ajena |
|---|---|---|
| Leer (`GET /recetas/{id}`, `?porciones`, `/usada-en`) | `404` | `404` (`/colecciones/{id}` y `/recetas`) |
| Foto (`GET /media/{id}/{tamano}`) | `404` | — |
| Copiar, editar, cambiar visibilidad, borrar | `404` (sin sesión `401`) | editar, agregar, borrar: `404` (sin sesión `401`) |
| Agregarla a una colección propia | `422 receta_invalida` sin nombre | — |
| Búsqueda pública, `/mis/recetas`, `/mis/tags`, `/recetas/referenciables`, perfil | no aparece | no aparece |
| Referenciada desde una pública | `{disponible: false}` con id de reemplazo (§13.37) | — |
| `basadaEn` de una copia pública | `null` + `{disponible: false}` (§13.4) | — |
| Dentro de una colección pública | `{disponible: false}` sin id (§13.29) | — |
| Como dueño de una receta que la privada usa: "Usada en" / `409 receta_en_uso` | no aparece / solo se cuenta en `ocultas` | — |
| Colección pública ajena: quitar o mover | `403 sin_permiso` | — |

### 15.3 Dependencias

`make auditar`: `govulncheck ./...` (versión fijada en `backend/tools/go.mod`) y
`npm audit --omit=dev` (solo lo que llega al navegador; las de desarrollo no se publican). Necesita
red, por eso no está en `make lint`. Estado al cerrar la Fase 9: sin vulnerabilidades alcanzables.
govulncheck informa una en `golang.org/x/crypto/openpgp` (GO-2026-5932) que el código no usa.

### 15.4 Pendiente para el despliegue

No hay deploy en el MVP. Cuando lo haya:

- **HSTS** (`Strict-Transport-Security: max-age=31536000; includeSubDomains`) en la API y el SPA,
  solo detrás de HTTPS (en dev rompería `http://localhost`).
- **`Secure` en la cookie de sesión**: ya se pone con `ENTORNO` distinto de `dev` (§4); verificar
  que producción corra con `ENTORNO=prod`.
- **IP del cliente**: hoy es `RemoteAddr` (§4). Detrás de un proxy, tomar `X-Forwarded-For` solo si
  la conexión viene de la IP del proxy (si no, cualquiera elige su IP y esquiva el rate limit).
- **Servir el SPA con los mismos headers que `vite preview`**: los de `frontend/seguridad.ts`
  (`encabezadosProduccion`), más HSTS, y el fallback a `index.html` para las rutas del SPA.

