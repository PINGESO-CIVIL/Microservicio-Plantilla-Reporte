#!/usr/bin/env bash
# Levanta compose.integracion.yaml desde cero, siembra por las APIs y corre e2e/integracion.py.
#
# Variables:
#   PLANTILLAS_VERSION      tag publicado de plantillas-{api,migrate}. Si es "local" (por defecto),
#                           se construyen las imágenes de este checkout con el nombre de GHCR.
#   USUARIOS_ROLES_VERSION  tag de usuarios-roles-{api,migrate} (por defecto el del compose).
#   REPORTES_VERSION        tag de reportes-{api,migrate} (por defecto el del compose).
#   GESTOR_VERSION          tag de gestor-de-info-{api,migrate} (por defecto hito-2).
#   AUDITORIA_VERSION       tag de auditoria-{api,migrate} (por defecto hito-2).
#   PROVEEDORES_FALLBACK=1  si una imagen de otro grupo no se puede descargar (reportes-migrate,
#                           gestor-de-info-*, auditoria-*), se construye desde la release de ese
#                           grupo y queda registrado en la evidencia. Con 0 el E2E falla.
#                           (REPORTES_MIGRATE_FALLBACK se acepta como alias.)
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
export GESTOR_VERSION=${GESTOR_VERSION:-hito-2}
export AUDITORIA_VERSION=${AUDITORIA_VERSION:-hito-2}
PROVEEDORES_FALLBACK=${PROVEEDORES_FALLBACK:-${REPORTES_MIGRATE_FALLBACK:-1}}
export PLANTILLAS_REVISION=${PLANTILLAS_REVISION:-$(git rev-parse HEAD)}
export REPORTES_MIGRATE_ORIGEN="ghcr"
LOGS=coverage/integracion
mkdir -p "$LOGS" .secretos

if [[ ! -s .secretos/jwt.pem ]]; then
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out .secretos/jwt.pem 2>/dev/null
fi
# Usuarios corre como usuario no root dentro del contenedor y lee la llave montada como secreto.
# Es una llave efímera de prueba (no se versiona); en Linux openssl la crea con 600.
chmod 644 .secretos/jwt.pem

# Certificado de prueba del frontend HTTPS (MSYS_NO_PATHCONV evita que Git Bash altere /CN=).
if [[ ! -s .secretos/web-key.pem ]]; then
  MSYS_NO_PATHCONV=1 openssl req -x509 -newkey rsa:2048 -sha256 -days 30 -nodes \
    -keyout .secretos/web-key.pem -out .secretos/web-cert.pem \
    -subj '/CN=localhost' -addext 'subjectAltName=DNS:localhost' 2>/dev/null
fi

if [[ "$PLANTILLAS_VERSION" == local ]]; then
  docker build -q -t ghcr.io/pingeso-civil/plantillas-api:local apps/api >/dev/null
  docker build -q -t ghcr.io/pingeso-civil/plantillas-migrate:local -f db/migrate.Dockerfile . >/dev/null
fi

# Imagen de otro grupo: siempre se intenta descargar, porque una copia local construida antes no
# prueba que la imagen sea pública. Si no se puede (bloqueo del proveedor), se construye desde su
# release y se registra el origen. Uso: proveedor <imagen> <repo> <ref> <dockerfile> <variable>
proveedor() {
  local image=$1 repo=$2 ref=$3 dockerfile=$4 var=$5 scratch
  if docker pull -q "$image" >/dev/null 2>&1; then
    export "$var=ghcr"
    return
  fi
  if [[ "$PROVEEDORES_FALLBACK" != 1 ]]; then
    echo "::error::$image no es accesible (bloqueo del proveedor, ver docs/integracion-hito-3.md)" >&2
    exit 1
  fi
  echo "::warning::$image no es accesible: se construye desde PINGESO-CIVIL/$repo@$ref" >&2
  scratch=$(mktemp -d)
  git -C "$scratch" init -q
  git -C "$scratch" fetch -q --depth=1 "https://github.com/PINGESO-CIVIL/$repo.git" "$ref"
  git -C "$scratch" checkout -q FETCH_HEAD
  docker build -q -t "$image" -f "$scratch/$dockerfile" "$scratch" >/dev/null
  rm -rf "$scratch"
  export "$var=build-local-por-bloqueo:$repo@$ref"
}

proveedor "ghcr.io/pingeso-civil/reportes-migrate:$REPORTES_VERSION" reportes "$REPORTES_VERSION" apps/api/Dockerfile.migrate REPORTES_MIGRATE_ORIGEN
proveedor "ghcr.io/pingeso-civil/gestor-de-info-migrate:$GESTOR_VERSION" gestor-de-info "$GESTOR_VERSION" apps/api/Dockerfile.migrate GESTOR_MIGRATE_ORIGEN
proveedor "ghcr.io/pingeso-civil/gestor-de-info-api:$GESTOR_VERSION" gestor-de-info "$GESTOR_VERSION" apps/api/Dockerfile GESTOR_API_ORIGEN
proveedor "ghcr.io/pingeso-civil/auditoria-migrate:$AUDITORIA_VERSION" Auditoria "$AUDITORIA_VERSION" apps/api/Dockerfile.migrate AUDITORIA_MIGRATE_ORIGEN
proveedor "ghcr.io/pingeso-civil/auditoria-api:$AUDITORIA_VERSION" Auditoria "$AUDITORIA_VERSION" apps/api/Dockerfile AUDITORIA_API_ORIGEN

cleanup() {
  status=$?
  for service in usuarios-roles-api plantillas-api reportes-api gestor-de-info-api auditoria-api; do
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
