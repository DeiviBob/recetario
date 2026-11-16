#!/usr/bin/env bash
# Prueba de carga de la búsqueda (Fase 5): levanta la API contra la base de carga
# en :8082 (sin rate limit: k6 sale de una sola IP) y corre k6 por Docker.
# Uso: make carga (una vez) y después make carga-k6.
set -euo pipefail
cd "$(dirname "$0")/.."

: "${CARGA_DATABASE_URL:?falta CARGA_DATABASE_URL (usá make carga-k6)}"
PUERTO=8082
K6_IMAGEN="grafana/k6:1.4.2"

if [[ ! -f carga/datos.json ]]; then
  echo "Falta carga/datos.json: corré antes make carga." >&2
  exit 1
fi

(cd backend && go build -o ../carga/.api ./cmd/server)
DATABASE_URL="$CARGA_DATABASE_URL" HTTP_ADDR=":$PUERTO" ENTORNO=dev LIMITES_DESACTIVADOS=1 \
  LOG_NIVEL=warn MEDIA_DIR="$(mktemp -d)" ORIGENES_PERMITIDOS="http://localhost:$PUERTO" \
  ./carga/.api &
API=$!
trap 'kill $API 2>/dev/null || true; rm -f carga/.api' EXIT

for _ in $(seq 1 60); do
  curl -fsS "http://localhost:$PUERTO/api/v1/salud" >/dev/null 2>&1 && break
  sleep 0.5
done

docker run --rm -i --add-host=host.docker.internal:host-gateway \
  -v "$PWD/carga:/carga" -e BASE="http://host.docker.internal:$PUERTO/api/v1" -e DURACION="${DURACION:-2m}" \
  "$K6_IMAGEN" run --summary-export=/carga/resultado.json /carga/buscar.js
