# Recetario

App web para crear, organizar y compartir recetas: ingredientes que se escalan a otras
porciones, pasos que usan otras recetas (`[[bechamel]]`), fotos, búsqueda sin tildes,
colecciones y perfiles públicos.

Monorepo con **backend en Go** (monolito modular + PostgreSQL 17) y **frontend en React**
(SPA con Vite). Pensado para 100.000 usuarios con una sola instancia; probado con
~2 millones de recetas (ver [`docs/PLAN.md`](docs/PLAN.md)).

| Documento | Qué tiene |
|---|---|
| [`CLAUDE.md`](CLAUDE.md) | Reglas de trabajo, convenciones y estructura |
| [`docs/spec-receta.md`](docs/spec-receta.md) | Qué es una receta (reglas R1–R15) |
| [`docs/ARQUITECTURA.md`](docs/ARQUITECTURA.md) | Módulos, datos, búsqueda, seguridad, decisiones y pendientes |
| [`docs/PLAN.md`](docs/PLAN.md) | Fases del MVP con lo que se verificó en cada una |
| [`api/openapi.yaml`](api/openapi.yaml) | Contrato HTTP (de acá salen el servidor y los tipos del front) |

## Requisitos

- **Go 1.27.4** o más nuevo (`go.mod` lo pide; con un Go más viejo, `go` baja solo el toolchain).
- **Node 24** o más nuevo (con npm).
- **Docker** con Docker Compose. Para la prueba de carga, la VM de Docker necesita **6 GB** o más
  de memoria (Postgres usa 1 GB de `shared_buffers`) y unos 5 GB de disco.
- **golangci-lint v2** para `make lint` (`brew install golangci-lint`).
- `make`, `curl`.

sqlc, goose, oapi-codegen y govulncheck no se instalan aparte: están fijados como `go tool`
en `backend/tools/go.mod`. k6 corre por Docker (`grafana/k6:1.4.2`).

## Primer arranque

```sh
make setup      # dependencias de Go y npm, y el Chromium de Playwright
make db-up      # Postgres 17 en :5432 (docker compose)
make migrate    # migraciones
make gen        # código generado (sqlc, oapi-codegen, tipos de TS)
make seed       # 500 usuarios con recetas y colecciones de ejemplo (opcional)
make cuenta-sistema  # crea la cuenta oficial @recetario (opcional, ver abajo)
```

**Cuenta de sistema `@recetario`** (catálogo de plantillas, sin tope de recetas y que no se puede
borrar; ARQUITECTURA §4 y §13.38). `make cuenta-sistema` la crea si no existe e imprime su
contraseña **una sola vez**: copiala en ese momento, porque no se guarda en ningún lado (en la base
queda solo el hash). Si ya existe, no hace nada ni imprime ninguna contraseña. Si la perdiste,
`make cuenta-sistema rotar=1` genera otra, la imprime una vez y cierra todas las sesiones de la
cuenta. Las recetas se cargan ingresando como `@recetario` y usando la app o la API.

Después, en dos terminales:

```sh
make back       # API en http://localhost:8080
make front      # app en http://localhost:5173 (reenvía /api a :8080)
```

Abrí http://localhost:5173 y creá una cuenta. Las cuentas de `make seed` usan todas la
contraseña `receta-de-prueba-2026`; para ver un nick, buscá en Explorar → Usuarios.

La configuración tiene valores por defecto para desarrollo. Para cambiar algo, copiá
[`.env.example`](.env.example) a `.env` (el Makefile lo lee).

## Comandos

| Comando | Qué hace |
|---|---|
| `make help` | Lista todos los comandos |
| `make db-up` / `make db-down` | Levanta / apaga Postgres (los datos quedan en el volumen) |
| `make migrate` | Aplica las migraciones pendientes |
| `make migration name=...` | Crea una migración nueva (nunca se edita una ya aplicada) |
| `make gen` | Regenera código después de tocar `api/openapi.yaml` o un `queries.sql` |
| `make back` / `make front` | API (:8080) y front (:5173) |
| `make lint` | golangci-lint + eslint + `tsc --noEmit` |
| `make test` | Todos los tests (ver abajo) |
| `make auditar` | Vulnerabilidades conocidas: govulncheck y `npm audit` de las dependencias de producción (necesita red) |
| `make seed` | Datos de prueba en la base de desarrollo (`SEED_USUARIOS=500`) |
| `make cuenta-sistema` / `rotar=1` | Crea `@recetario` e imprime su contraseña una vez / contraseña nueva y cierra sus sesiones |
| `make carga` / `make carga-migrar` / `make carga-k6` | Prueba de carga (ver abajo) |
| `make respaldo nombre=...` / `make restaurar desde=...` / `make verificar-media` | Respaldo de la base y las fotos (ver abajo) |

Antes de dar algo por terminado: `make lint test`.

## Tests

```sh
make test         # = test-back + test-front + test-e2e
make test-back    # go test ./... (necesita Docker: cada paquete levanta su Postgres con testcontainers)
make test-front   # Vitest
make test-e2e     # Playwright contra la API real
```

- Los tests de Go usan **Postgres real** (testcontainers), nunca mocks de la base.
- Los tests de carga se saltean si no corriste `make carga`. Para correrlos:
  `CARGA_DATABASE_URL=postgres://recetario:recetario@localhost:5432/recetario_carga?sslmode=disable go test ./internal/... -run Planes_Carga -v`
  (desde `backend/`; `make test` no les pasa la variable).
- `make test-e2e` borra y recrea la base `recetario_e2e` (la de desarrollo no se toca), levanta
  una API en :8081 y el **build de producción** del front con `vite preview` en :5174, con los
  mismos headers de seguridad que en producción. Corre en escritorio y a 375 px (proyecto
  `movil`), con [axe](https://github.com/dequelabs/axe-core-npm) en las pantallas principales.
- `make test-e2e E2E_ARGS="--workers=8"` pasa argumentos a Playwright.
- `make test-e2e-estres` corre la suite 5 veces seguidas con 8 workers (`E2E_REPETIR`,
  `E2E_WORKERS`): tiene que pasar sin fallos.

## Prueba de carga

```sh
make carga          # recrea recetario_carga: 100k usuarios, ~2M recetas, ~50k colecciones (~2 min, 4,3 GB)
make carga-migrar   # si después hay migraciones nuevas: las aplica sin recrear la base
make carga-k6       # k6 contra una API apuntando a recetario_carga
```

`make carga-k6` levanta la API en :8082 sin rate limit, toma ids reales de la base, calienta
30 s (`CALENTAR=0` lo saltea), resetea `pg_stat_statements` y corre 3 min (`DURACION=1m` para
una corrida corta) con una mezcla de lecturas y escrituras de toda la app a ~150 req/s.
Criterio: **p95 < 150 ms en cada endpoint** (el ingreso, por argon2id, < 500 ms).

Deja `carga/resultado.json` (resumen de k6) y `carga/informe.txt` (las queries más caras,
índices sin uso y lecturas secuenciales, de `pg_stat_statements`). Las escrituras de k6 las
hacen cuentas `k6_*` nuevas en cada corrida y quedan en la base de carga.

## Respaldar y restaurar

```sh
make respaldo nombre=plantillas                       # → respaldos/2026-11-18-1530-plantillas/
make restaurar desde=respaldos/2026-11-18-1530-plantillas
make verificar-media                                   # filas de media sin archivos / archivos sin fila
```

Respaldan la base de `DATABASE_URL` y las fotos de `MEDIA_DIR` (por defecto
`backend/data/media`). Antes, **apagá la API** (`make back`): si está conectada a esa base, los
dos comandos frenan (la buscan en `pg_stat_activity` por su `application_name`, `recetario-api`;
una API compilada antes de este cambio no se detecta).

**`make respaldo`** crea `respaldos/<AAAA-MM-DD-HHMM>-<nombre>/` (hora UTC; `destino=` cambia
el directorio) con:

- `recetario.dump`: `pg_dump -Fc` corrido dentro del contenedor (`docker compose exec`, misma
  versión de Postgres), **sin las filas de `sesiones`** (después de restaurar, todos vuelven a
  ingresar);
- `media.tar`: las fotos, sin comprimir (los JPEG ya están comprimidos), bajo `media/`;
- `manifiesto.json`: versión de goose y de Postgres, cantidad de usuarios, recetas y filas de
  media, y tamaño y sha256 de cada archivo.

Antes de empezar, controla que haya lugar en el disco para el tamaño de la base más el de las
fotos, con un 10 % de margen. Mientras trabaja, la carpeta se llama `….incompleto`: si se corta,
no queda nada con nombre de respaldo terminado.

**`make restaurar` borra todo lo actual**: la base de `DATABASE_URL` y `MEDIA_DIR`. En orden:

1. Se niega a correr contra `recetario_carga` y `recetario_e2e`.
2. Controla que haya lugar para extraer `media.tar` al lado de `MEDIA_DIR` (+10 %).
3. Verifica tamaño y sha256 de los dos archivos contra el manifiesto. Si uno no coincide, frena.
4. Pide que escribas el nombre de la base para confirmar.
5. Extrae las fotos en `MEDIA_DIR.restaurando`. Si falla, no tocó nada.
6. Borra y crea la base, la carga con `pg_restore --no-owner` y aplica las migraciones
   pendientes (como `make migrate`).
7. Pone las fotos nuevas en lugar de `MEDIA_DIR` y compara las cantidades con el manifiesto.
   También verifica que toda fila de media tenga sus dos archivos (igual que
   `make verificar-media`). Termina con error si algo no coincide.

> **Guardá una copia fuera de esta máquina.** `respaldos/` está en `.gitignore` y en el mismo
> disco que la base: si se rompe el disco o se borra el volumen de Docker, se pierden los dos.
> Copiá la carpeta entera (los tres archivos) a un disco externo o a la nube. Para comprobar una
> copia, `shasum -a 256 media.tar recetario.dump` tiene que dar lo mismo que el manifiesto.

El respaldo manual `respaldos/plantillas-2026-11-18/` es anterior a estos comandos. No tiene
manifiesto, así que `make restaurar` no lo acepta.

## Estructura

```
api/openapi.yaml               contrato HTTP
backend/
  cmd/server/                  arma todo (config, base, módulos, router) y los tests de punta a punta
  cmd/seed/                    datos de prueba y de carga
  internal/plataforma/         config, base, http (middlewares, errores), sesión, ids, log
  internal/{usuarios,recetas,colecciones,busqueda,media}/
    dominio.go servicio.go puertos.go postgres/ http/
  migrations/                  goose, SQL plano
frontend/
  src/features/                pantallas por funcionalidad
  src/shared/                  ui, hooks y reglas compartidas con Go (tags, cantidades, escalado, referencias)
  e2e/                         Playwright
  seguridad.ts                 headers de seguridad del SPA
testdata/compartido/           casos que pasan Go y TypeScript
carga/                         k6 y el informe de pg_stat_statements
```
