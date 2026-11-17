#!/usr/bin/env bash
# Prueba de carga de toda la app (Fase 9): levanta la API contra la base de carga en :8082
# (sin rate limit: k6 sale de una sola IP), arma carga/ids.json con ids reales, calienta,
# resetea pg_stat_statements y corre k6 por Docker. Al final deja el informe de
# pg_stat_statements en carga/informe.txt.
# Uso: make carga (una vez), make carga-migrar si hay migraciones nuevas, y make carga-k6.
set -euo pipefail
cd "$(dirname "$0")/.."

: "${CARGA_DATABASE_URL:?falta CARGA_DATABASE_URL (usá make carga-k6)}"
PUERTO=8082
K6_IMAGEN="grafana/k6:1.4.2"
CARGA_DB="${CARGA_DB:-recetario_carga}"
psql_carga() { docker compose exec -T db psql -U recetario -d "$CARGA_DB" -v ON_ERROR_STOP=1 "$@"; }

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

echo "Armando carga/ids.json…"
psql_carga -Atq -f - < carga/ids.sql > carga/ids.json

k6() {
  docker run --rm -i --add-host=host.docker.internal:host-gateway \
    -v "$PWD/carga:/carga" -e BASE="http://host.docker.internal:$PUERTO/api/v1" "$@"
}

# Calentamiento: la base recién creada no está en caché (la Fase 5 midió con caché caliente).
if [[ "${CALENTAR:-30s}" != "0" ]]; then
  echo "Calentando ${CALENTAR:-30s}…"
  k6 -e DURACION="${CALENTAR:-30s}" "$K6_IMAGEN" run --quiet --no-thresholds --no-summary /carga/app.js >/dev/null
fi

psql_carga -q -c "CREATE EXTENSION IF NOT EXISTS pg_stat_statements" \
  -c "SELECT pg_stat_statements_reset()" -c "SELECT pg_stat_reset()" >/dev/null

estado=0
k6 -e DURACION="${DURACION:-3m}" "$K6_IMAGEN" run --summary-export=/carga/resultado.json /carga/app.js || estado=$?

psql_carga -f - < carga/informe.sql > carga/informe.txt
echo "Informe de pg_stat_statements en carga/informe.txt"
exit $estado
