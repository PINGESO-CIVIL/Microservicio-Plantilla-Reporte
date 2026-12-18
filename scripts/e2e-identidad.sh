#!/usr/bin/env bash
set -euo pipefail
umask 077

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
readonly revision=cc3715d4c3d4ddc38ae3b56e46293edcdd858606
project="plantillas-identidad-e2e-$(openssl rand -hex 6)"
scratch=$(mktemp -d)
compose=(docker compose --project-name "$project" --project-directory "$root"
  -f "$root/e2e/identidad.compose.yaml" -f "$root/compose.sesion-web.yaml")
started=false
cleanup() {
  local result=$?
  trap - EXIT
  if "$started"; then
    "${compose[@]}" down --volumes --remove-orphans >/dev/null 2>&1 || {
      echo "No se pudo limpiar el entorno Compose de prueba." >&2
      if [[ $result -eq 0 ]]; then result=1; fi
    }
  fi
  rm -rf -- "$scratch"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
cd "$root"

if [[ -z ${IDENTITY_E2E_SOURCE:-} ]]; then
  git init -q "$scratch/usuarios-roles"
  git -C "$scratch/usuarios-roles" fetch -q --depth=1 \
    https://github.com/PINGESO-CIVIL/usuarios-roles.git "$revision"
  git -C "$scratch/usuarios-roles" checkout -q --detach FETCH_HEAD
  IDENTITY_E2E_SOURCE="$scratch/usuarios-roles"
fi
IDENTITY_E2E_SOURCE=$(cd "$IDENTITY_E2E_SOURCE" && pwd)
if [[ $(git -C "$IDENTITY_E2E_SOURCE" rev-parse HEAD) != "$revision" ||
      -n $(git -C "$IDENTITY_E2E_SOURCE" status --porcelain --untracked-files=normal) ]]; then
  echo "El proveedor debe ser un checkout limpio del SHA $revision." >&2
  exit 1
fi

# Docker recibe solo archivos versionados, nunca .env ni otros archivos locales.
mkdir "$scratch/proveedor"
git -C "$IDENTITY_E2E_SOURCE" archive "$revision" | tar -x -C "$scratch/proveedor"
export IDENTITY_E2E_SOURCE="$scratch/proveedor"
export IDENTITY_E2E_REVISION="$revision"
export IDENTITY_E2E_TEMPLATES_REVISION="$(git rev-parse HEAD)"
export COMPOSE_DISABLE_ENV_FILE=true
export IDENTITY_E2E_KEY="$scratch/identidad.pem"
export IDENTITY_E2E_DB_PASSWORD="$(openssl rand -hex 24)"
export IDENTITY_E2E_TEMPLATES_PASSWORD="$(openssl rand -hex 24)"
export IDENTITY_E2E_PROVIDER_PORT="${IDENTITY_E2E_PROVIDER_PORT:-25161}"
export IDENTITY_E2E_TEMPLATES_PORT="${IDENTITY_E2E_TEMPLATES_PORT:-25162}"
export IDENTITY_E2E_AUDITORIA_PORT="${IDENTITY_E2E_AUDITORIA_PORT:-25180}"
export WEB_HTTPS_PORT="${WEB_HTTPS_PORT:-25160}"
export USUARIOS_UPSTREAM=http://usuarios:8080
export WEB_TLS_CERT="$scratch/web.crt"
export WEB_TLS_KEY="$scratch/web.key"
openssl req -new -newkey rsa:2048 -x509 -nodes -days 1 -subj '/CN=localhost' \
  -addext 'subjectAltName=DNS:localhost' -keyout "$WEB_TLS_KEY" -out "$WEB_TLS_CERT" 2>/dev/null
export IDENTITY_E2E_COMPOSE_PROJECT="$project"
# El contenedor usa UID no root. La carpeta temporal es 0700 y el volumen solo lectura.
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$IDENTITY_E2E_KEY" 2>/dev/null
chmod 644 "$IDENTITY_E2E_KEY"

"${compose[@]}" config --quiet
mkdir -p coverage
rm -f coverage/e2e-identidad.json
started=true
"${compose[@]}" up -d --build
PYTHONDONTWRITEBYTECODE=1 python3 e2e/identidad.py
