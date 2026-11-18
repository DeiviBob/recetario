# Recetario — comandos de desarrollo. Ver CLAUDE.md.
# Se pueden sobrescribir con variables de entorno o un archivo .env (ver .env.example).

-include .env
export

DATABASE_URL ?= postgres://recetario:recetario@localhost:5432/recetario?sslmode=disable
HTTP_ADDR    ?= :8080
ENTORNO      ?= dev
LOG_NIVEL    ?= info
# Base aparte para los e2e: se borra y se recrea en cada `make test-e2e`.
E2E_DB           ?= recetario_e2e
E2E_DATABASE_URL ?= postgres://recetario:recetario@localhost:5432/$(E2E_DB)?sslmode=disable
# Base de la prueba de carga (Fase 5): ~2M de recetas, varios GB. `make carga` la recrea.
CARGA_DB           ?= recetario_carga
CARGA_DATABASE_URL ?= postgres://recetario:recetario@localhost:5432/$(CARGA_DB)?sslmode=disable
# No se exporta (el `export` de arriba exporta todo): solo la reciben los targets de carga,
# que la pasan a mano. Así `make test` no apunta los TestPlanes_Carga a una base que en un
# clon nuevo no existe (igual se saltean si falta o no responde, testdb.PoolDeCarga).
unexport CARGA_DATABASE_URL
CARGA_USUARIOS     ?= 100000
SEED_USUARIOS      ?= 500

# Herramientas Go registradas con `go tool` en backend/tools/go.mod (módulo aparte
# para no mezclar el grafo de dependencias de sqlc con el del servidor).
GO_TOOL      := cd backend && go tool -modfile=tools/go.mod
GOOSE        := $(GO_TOOL) goose -dir migrations postgres "$(DATABASE_URL)"
GOLANGCI     := golangci-lint
OAPI_CONFIGS := $(wildcard backend/oapi-codegen/*.yaml)

.PHONY: help setup db-up db-down migrate migrate-down migration gen back front \
        test test-back test-front test-e2e test-e2e-estres lint lint-back lint-front auditar seed \
        carga carga-migrar carga-k6 cuenta-sistema respaldo restaurar verificar-media

help: ## Lista los comandos
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

setup: ## Descarga dependencias (Go, npm) y el navegador de Playwright
	cd backend && go mod download && go mod download -modfile=tools/go.mod
	cd frontend && npm ci && npx playwright install chromium

db-up: ## Levanta Postgres 17 (docker compose) y espera a que esté sano
	docker compose up -d --wait db

db-down: ## Apaga Postgres (los datos quedan en el volumen)
	docker compose down

migrate: ## Aplica las migraciones pendientes (goose)
	$(GOOSE) up

migrate-down: ## Revierte la última migración
	$(GOOSE) down

migration: ## Crea una migración nueva: make migration name=crear_sesiones
	@test -n "$(name)" || (echo "Uso: make migration name=descripcion_corta" && exit 1)
	$(GO_TOOL) goose -dir migrations -s create $(name) sql

gen: ## Genera código: sqlc + oapi-codegen + tipos TS del contrato
	$(GO_TOOL) sqlc generate
	@for cfg in $(OAPI_CONFIGS); do \
		echo "oapi-codegen $$cfg"; \
		(cd backend && go tool -modfile=tools/go.mod oapi-codegen -config $${cfg#backend/} ../api/openapi.yaml) || exit 1; \
	done
	cd frontend && npm run --silent gen

back: ## Corre la API en :8080
	cd backend && go run ./cmd/server

front: ## Corre Vite en :5173 (proxy /api → :8080)
	cd frontend && npm run dev

cuenta-sistema: ## Crea la cuenta oficial @recetario e imprime su contraseña UNA vez (rotar=1: contraseña nueva y cierra sus sesiones)
	cd backend && go run ./cmd/cuenta-sistema $(if $(rotar),--rotar)

# Respaldo de la base de DATABASE_URL y de MEDIA_DIR (README, "Respaldar y restaurar"). El
# comando corre desde backend/, así MEDIA_DIR (por defecto ./data/media) significa lo mismo
# que para la API; las rutas de nombre/desde/destino se toman desde la raíz del repo.
respaldo: db-up ## Respalda base + fotos en respaldos/<fecha>-<nombre>/: make respaldo nombre=etiqueta [destino=dir]
	@test -n "$(nombre)" || (echo "Uso: make respaldo nombre=etiqueta [destino=respaldos]" && exit 1)
	cd backend && go run ./cmd/respaldo respaldar --nombre "$(nombre)" --destino "$(abspath $(or $(destino),respaldos))"

restaurar: db-up ## BORRA la base y MEDIA_DIR y los repone desde un respaldo: make restaurar desde=respaldos/<carpeta>
	@test -n "$(desde)" || (echo "Uso: make restaurar desde=respaldos/<carpeta>" && exit 1)
	cd backend && go run ./cmd/respaldo restaurar --desde "$(abspath $(desde))"

verificar-media: db-up ## Filas de media sin sus archivos y archivos sin fila en MEDIA_DIR
	cd backend && go run ./cmd/respaldo verificar-media

test: test-back test-front test-e2e ## Tests de back (necesita Docker) y front (Vitest + Playwright)

test-back:
	cd backend && go test ./...

test-front:
	cd frontend && npm test

test-e2e: db-up ## e2e con Playwright contra la API real, en la base $(E2E_DB) (no toca la de desarrollo)
	docker compose exec -T db psql -U recetario -d postgres -v ON_ERROR_STOP=1 -q \
		-c 'DROP DATABASE IF EXISTS "$(E2E_DB)" WITH (FORCE)' -c 'CREATE DATABASE "$(E2E_DB)"'
	$(GO_TOOL) goose -dir migrations postgres "$(E2E_DATABASE_URL)" up
	cd frontend && E2E_DATABASE_URL="$(E2E_DATABASE_URL)" npm run test:e2e -- $(E2E_ARGS)

# Las mismas corridas que test-e2e, repetidas (Fase 9: la suite tiene que pasar 5 veces
# seguidas con 8 workers). E2E_REPETIR y E2E_WORKERS se pueden cambiar.
E2E_REPETIR ?= 5
E2E_WORKERS ?= 8
test-e2e-estres: ## e2e $(E2E_REPETIR) veces seguidas con $(E2E_WORKERS) workers, recreando la base en cada una
	@for i in $$(seq 1 $(E2E_REPETIR)); do \
		echo "== corrida $$i de $(E2E_REPETIR)"; \
		$(MAKE) --no-print-directory test-e2e E2E_ARGS="--workers=$(E2E_WORKERS)" || exit 1; \
	done

lint: lint-back lint-front ## golangci-lint + eslint + tsc --noEmit

lint-back:
	@$(GOLANGCI) version 2>/dev/null | grep -q 'version 2\.' || \
		(echo "Se necesita golangci-lint v2 (brew install golangci-lint)" && exit 1)
	cd backend && $(GOLANGCI) run --config ../.golangci.yml ./...

lint-front:
	cd frontend && npm run --silent lint && npm run --silent typecheck

auditar: ## Vulnerabilidades conocidas: govulncheck (Go) y npm audit (solo dependencias de producción). Necesita red
	cd backend && go tool -modfile=tools/go.mod govulncheck ./...
	cd frontend && npm audit --omit=dev --audit-level=low

seed: ## Datos de prueba en DATABASE_URL (SEED_USUARIOS=500; contraseña: receta-de-prueba-2026)
	cd backend && DATABASE_URL="$(DATABASE_URL)" SEED_USUARIOS=$(SEED_USUARIOS) go run ./cmd/seed

carga: db-up ## Recrea $(CARGA_DB) con CARGA_USUARIOS=100000 (~2M recetas) para la prueba de carga
	docker compose exec -T db psql -U recetario -d postgres -v ON_ERROR_STOP=1 -q \
		-c 'DROP DATABASE IF EXISTS "$(CARGA_DB)" WITH (FORCE)' -c 'CREATE DATABASE "$(CARGA_DB)"'
	$(GO_TOOL) goose -dir migrations postgres "$(CARGA_DATABASE_URL)" up
	cd backend && DATABASE_URL="$(CARGA_DATABASE_URL)" SEED_USUARIOS=$(CARGA_USUARIOS) \
		SEED_DATOS=../carga/datos.json go run ./cmd/seed

carga-migrar: db-up ## Aplica las migraciones pendientes a $(CARGA_DB) sin recrearla
	$(GO_TOOL) goose -dir migrations postgres "$(CARGA_DATABASE_URL)" up

carga-k6: ## k6 (Docker) contra $(CARGA_DB): toda la app, p95 < 150 ms por endpoint + informe de pg_stat_statements
	CARGA_DATABASE_URL="$(CARGA_DATABASE_URL)" ./carga/correr.sh
