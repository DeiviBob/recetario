# CLAUDE.md — Recetario

App web para crear, organizar y compartir recetas. Monorepo con backend en Go y
frontend en React. Meta: 100.000 usuarios con **una sola instancia bien hecha**
(monolito modular + PostgreSQL), y poder escalar o separar módulos después
sin reescribir.

## Documentos (leelos antes de tocar un área)

| Archivo | Qué es |
|---|---|
| `docs/spec-receta.md` | Estructura y reglas R1–R15 de una receta. **Fuente de verdad del dominio.** |
| `docs/ARQUITECTURA.md` | Módulos, modelo de datos, búsqueda, auth, borrado de cuenta, API, ajustes al spec. |
| `docs/PLAN.md` | Fases del MVP con criterios de aceptación. Se trabaja **una fase por vez**. |
| `api/openapi.yaml` | Contrato HTTP. Se edita **primero**; el código de servidor y los tipos del front se generan de acá. |
| `testdata/compartido/*.json` | Casos de prueba de reglas que usan **tanto Go como TS** (tags, cantidades, escalado, referencias). |

Si el spec y `ARQUITECTURA.md` §13 ("Ajustes al spec") no coinciden, manda §13.

## Stack

- **Backend**: Go (última estable), `net/http` + `chi`, `oapi-codegen` (strict server),
  PostgreSQL 17 (`unaccent`, `pg_trgm`), `pgx/v5`, `sqlc`, `goose`, `log/slog`,
  `golang.org/x/crypto/argon2` (argon2id), `disintegration/imaging` para fotos.
- **Frontend**: Vite + React + TypeScript (strict), React Router, TanStack Query,
  `openapi-fetch` + `openapi-typescript`, Tailwind CSS. SPA, sin SSR.
- **Tests**: `go test` + `testcontainers-go` (Postgres real, nada de mocks de DB);
  Vitest + Testing Library; Playwright para flujos e2e.
- **Dev local**: `docker compose` solo para Postgres. No hay deploy todavía.

## Comandos

```
make db-up        # levanta Postgres (docker compose)
make migrate      # aplica migraciones (goose)
make gen          # sqlc + oapi-codegen + openapi-typescript
make back         # corre la API en :8080
make front        # corre Vite en :5173 (proxy /api → :8080)
make test         # tests de back y front
make lint         # golangci-lint + eslint + tsc --noEmit
make seed         # datos de prueba en la base de dev (SEED_USUARIOS, por defecto 500)
make cuenta-sistema # crea @recetario (sin tope, no se borra) e imprime su contraseña UNA vez; rotar=1 la cambia
make carga        # recrea recetario_carga con 100k usuarios (~2M recetas, ~2 min, 4,3 GB)
make carga-migrar # aplica migraciones nuevas a recetario_carga sin recrearla
make carga-k6     # k6 (Docker) contra recetario_carga: toda la app, p95 < 150 ms por endpoint
                  # (ingreso < 500 ms) + informe de pg_stat_statements en carga/informe.txt
make test-e2e-estres # e2e 5 veces seguidas con 8 workers
make auditar      # govulncheck + npm audit --omit=dev (necesita red)
```

Después de tocar `api/openapi.yaml` o cualquier `queries.sql`: `make gen`.
Antes de dar algo por terminado: `make lint test`.

## Estructura

```
api/openapi.yaml
backend/
  cmd/server/main.go           # cablea todo: config, db, módulos, router
  internal/
    plataforma/                # config, db, http (middlewares, errores), sesión, ids, log
    usuarios/  recetas/  colecciones/  busqueda/  media/
      dominio.go               # tipos y reglas puras (sin imports de infra)
      servicio.go              # casos de uso; depende de interfaces (puertos)
      puertos.go               # interfaces que el módulo necesita / expone
      postgres/                # repositorio: queries.sql + código sqlc
      http/                    # handlers generados por oapi-codegen → servicio
  migrations/                  # goose, SQL plano, numeradas
frontend/src/
  api/                         # cliente openapi-fetch + tipos generados
  features/<auth|recetas|colecciones|busqueda|perfil|cuenta>/
  shared/                      # ui, hooks, reglas (tags, cantidad, escalado, referencias)
testdata/compartido/
```

## Reglas de arquitectura (no negociables)

1. **Monolito modular.** Un módulo nunca importa `postgres/` ni `http/` de otro.
   Se comunican solo por interfaces exportadas en `puertos.go`
   (ej.: `colecciones` usa `recetas.Visibilidad` para saber si puede mostrar una receta).
2. **Dominio puro.** `dominio.go` no importa pgx, http ni nada de infra. Las reglas
   R1–R15 viven ahí y se testean sin base de datos.
3. **Contrato primero.** Cambio de API = cambio en `openapi.yaml` → `make gen` →
   implementación. Nunca escribir tipos del front a mano si salen del contrato.
4. **SQL explícito con sqlc.** Nada de ORM. Toda query nueva que filtre o
   ordene listas necesita su índice y un `EXPLAIN ANALYZE` razonable con `make seed`.
5. **Autorización en el servicio**, no en el handler. El servicio recibe el
   `UsuarioID` de la sesión (R14: la app nunca lo envía).
6. **Una receta es un agregado.** Se lee y se guarda entera, en una transacción,
   con control de `version` (R13 → 409). Las derivaciones (`referencias`,
   columnas de búsqueda, tags normalizados) se recalculan en cada guardado.
7. **Paginación por cursor** (keyset) en listados. La búsqueda con ranking usa
   `limit/offset` con tope (ver ARQUITECTURA §6).
8. **Soft delete** (`eliminado_en`) en usuarios, recetas y colecciones. Toda
   query de lectura filtra `eliminado_en IS NULL`.

## Convenciones

- **Idioma**: dominio en español, igual que el spec (`Receta`, `PorcionesBase`,
  `Coleccion`). Infra en inglés idiomático de Go (`ctx`, `err`, `Handler`).
  Mensajes al usuario en español rioplatense neutro ("Ingresá tu contraseña").
- **JSON**: camelCase y **sin tildes en las claves** (`version`, `descripcion`,
  `usuarioId`). Ver ARQUITECTURA §13.
- **IDs**: UUIDv7 generados en el backend.
- **Errores HTTP**: `application/problem+json` (RFC 9457) con campo `codigo`
  estable (`receta_en_uso`, `conflicto_version`, `nick_tomado`…). El front
  decide el mensaje por `codigo`, nunca por texto.
- **Fechas**: UTC, RFC 3339.
- **Go**: errores envueltos con `%w`; errores de dominio como variables
  (`ErrNombreVacio`); `context.Context` primer parámetro; sin `panic` fuera de `main`.
- **TS**: sin `any`; estado de servidor solo en TanStack Query; formularios
  controlados simples (sin librería de forms salvo que haga falta).
- **Reglas duplicadas a propósito** (tags, parseo de cantidad, escalado, parseo de
  referencias) existen en Go y en `frontend/src/shared/reglas/`. Ambas
  implementaciones deben pasar los mismos casos de `testdata/compartido/`.

## Cómo trabajar en este repo

- Arrancá cada fase leyendo su sección en `docs/PLAN.md` y proponé un plan
  corto antes de escribir código.
- Tests primero para reglas de dominio (R1–R15, §3 tags, §5 escalado).
- Migraciones: **nunca editar una migración ya aplicada**; crear una nueva.
- No agregues dependencias sin decir por qué y qué alternativa descartaste.
- Si una regla del spec es ambigua, no la inventes: anotá la duda en
  `docs/ARQUITECTURA.md` §14 ("Pendientes") y preguntá.
- Al cerrar una fase: marcar criterios en `docs/PLAN.md`, actualizar
  `ARQUITECTURA.md` si cambió algo, `make lint test` en verde.

## Definición de terminado

- Criterios de aceptación de la fase cumplidos y con test.
- `openapi.yaml` refleja exactamente lo implementado.
- Sin queries sin índice en caminos calientes (listados, búsqueda, sesión).
- La UI maneja carga, vacío y error en cada pantalla nueva.

## Nunca

- Guardar contraseñas o tokens de sesión en claro (solo argon2id / SHA-256 del token).
- Aceptar `usuarioId` desde el cliente.
- Mostrar contenido de una receta privada ajena: se devuelve como "no disponible"
  (R8), sin nombre ni datos.
- Exponer rutas de archivos del disco en la API (R9: `archivo` es un id de media).
