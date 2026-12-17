#!/usr/bin/env bash
# Levanta compose.integracion.yaml desde cero, siembra por las APIs y corre e2e/integracion.py.
#
# Variables:
#   PLANTILLAS_VERSION      tag publicado de plantillas-{api,migrate}. Si es "local" (por defecto),
#                           se construyen las imágenes de este checkout con el nombre de GHCR.
#   USUARIOS_ROLES_VERSION  tag de usuarios-roles-{api,migrate} (por defecto el del compose).
#   REPORTES_VERSION        tag de reportes-{api,migrate} (por defecto el del compose).
#   REPORTES_MIGRATE_FALLBACK=1  si reportes-migrate no se puede descargar (bloqueo de G1),
#                           la construye desde PINGESO-CIVIL/reportes@REPORTES_VERSION. Queda
#                           registrado en la evidencia. Con 0 el E2E falla.
#   E2E_MUTACION=sin-idempotencia  quita la protección: el E2E tiene que fallar.
#   E2E_ACTUALIZAR_GOLDEN=1 reescribe e2e/testdata/integracion/flujo.golden.json.
#   KEEP=1                  no baja el entorno al terminar.
set -euo pipefail
cd "$(dirname "$0")/.."

PYTHON=${PYTHON:-python3}
COMPOSE=(docker compose -f compose.integracion.yaml)
export PLANTILLAS_VERSION=${PLANTILLAS_VERSION:-local}
export REPORTES_VERSION=${REPORTES_VERSION:-ad635e8e9878933fb077eb1119d9a4c5e2eba501}
export USUARIOS_ROLES_VERSION=${USUARIOS_ROLES_VERSION:-7ff3f26}
export PLANTILLAS_REVISION=${PLANTILLAS_REVISION:-$(git rev-parse HEAD)}
export REPORTES_MIGRATE_ORIGEN="ghcr"
LOGS=coverage/integracion
mkdir -p "$LOGS" .secretos

if [[ ! -s .secretos/jwt.pem ]]; then
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out .secretos/jwt.pem 2>/dev/null
fi

if [[ "$PLANTILLAS_VERSION" == local ]]; then
  docker build -q -t ghcr.io/pingeso-civil/plantillas-api:local apps/api >/dev/null
  docker build -q -t ghcr.io/pingeso-civil/plantillas-migrate:local -f db/migrate.Dockerfile . >/dev/null
fi

reportes_migrate="ghcr.io/pingeso-civil/reportes-migrate:$REPORTES_VERSION"
# Siempre se intenta descargar: una copia local construida antes no prueba que la imagen sea pública.
if ! docker pull -q "$reportes_migrate" >/dev/null 2>&1; then
  if [[ "${REPORTES_MIGRATE_FALLBACK:-1}" != 1 ]]; then
    echo "::error::$reportes_migrate no es accesible (bloqueo de G1, ver docs/integracion-hito-3.md)" >&2
    exit 1
  fi
  echo "::warning::$reportes_migrate no es accesible: se construye desde PINGESO-CIVIL/reportes@$REPORTES_VERSION (bloqueo de G1)" >&2
  scratch=$(mktemp -d)
  git -C "$scratch" init -q
  git -C "$scratch" fetch -q --depth=1 https://github.com/PINGESO-CIVIL/reportes.git "$REPORTES_VERSION"
  git -C "$scratch" checkout -q FETCH_HEAD
  docker build -q -t "$reportes_migrate" -f "$scratch/apps/api/Dockerfile.migrate" "$scratch" >/dev/null
  rm -rf "$scratch"
  export REPORTES_MIGRATE_ORIGEN="build-local-por-bloqueo-g1"
fi

cleanup() {
  status=$?
  for service in usuarios-roles-api plantillas-api reportes-api; do
    "${COMPOSE[@]}" logs --no-log-prefix "$service" > "$LOGS/$service.log" 2>&1 || true
  done
  "${COMPOSE[@]}" images --format json > "$LOGS/imagenes.json" 2>/dev/null || true
  if [[ "${KEEP:-0}" != 1 ]]; then
    "${COMPOSE[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  exit "$status"
}
trap cleanup EXIT

"${COMPOSE[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
"${COMPOSE[@]}" up -d --build --quiet-pull
"$PYTHON" e2e/integracion.py seed
"$PYTHON" e2e/integracion.py e2e
