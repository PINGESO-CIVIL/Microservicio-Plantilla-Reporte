# Guion de la demostración · Hito 3

Duración estimada: 10 minutos. Todo corre en local con Docker. Las cuentas son de prueba y solo
existen en la base efímera del entorno integrado.

## 0. Requisitos

- Docker Compose v2, Git Bash (o Linux/macOS), OpenSSL y Python 3.12 o superior.
- `python3 -m pip install -r e2e/requirements-integracion.txt`
- Puertos libres en loopback: 5100 (API Plantillas), 5101 (frontend), 5111 (Reportes), 5121 (Gestor de Información), 5161 (Usuarios) y 5180 (Auditoría).

## 1. Levantar el entorno desde cero

```bash
docker compose -f compose.integracion.yaml down -v          # parte limpia
mkdir -p .secretos
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out .secretos/jwt.pem
PLANTILLAS_VERSION=hito-3 docker compose -f compose.integracion.yaml up -d
docker compose -f compose.integracion.yaml ps
```

**Resultado esperado:** los cinco `*-migrate` terminan con `Exited (0)` y `usuarios-roles-api`, `plantillas-api`, `reportes-api`, `gestor-de-info-api`, `auditoria-api` y `plantillas-web` quedan `running` (Auditoría puede reiniciarse una vez mientras Usuarios arranca). `curl -s localhost:5100/readyz` responde `{"status":"ready"}`.

> Mientras `reportes-migrate`, `gestor-de-info-*` y `auditoria-*` no sean públicas, ejecuta antes `KEEP=1 bash scripts/e2e-integracion.sh` una vez: construye esas imágenes desde la versión fijada de cada grupo y deja el entorno arriba.

## 2. Sembrar datos por las APIs de cada dueño

```bash
python3 e2e/integracion.py seed
```

**Resultado esperado:** «Seed listo». Por la API de roles de Usuarios se crean el rol `plantillas_reportes_demo` (`plantillas:leer`, `plantillas:operar`, `reportes:generar`, `auditoria:operar`, `auditoria:consultar`, `lotes:leer`, `lotes:operar`, `registros:leer`) y el rol `reportes_sin_plantillas` (solo `reportes:generar`), y sus usuarios. No se escribe en ninguna base.

| Usuario | Contraseña de prueba | Para qué |
| --- | --- | --- |
| `demo-plantillas@integracion.invalid` | `demo-plantillas-local` | Flujo completo |
| `sin-plantillas@integracion.invalid` | `sin-plantillas-local` | Rechazo de Plantillas a través de Reportes |
| `admin@dev.local` | `admin-dev-local` | Administrador del modo test de Usuarios (no tiene permisos de Plantillas) |

## 3. Flujo de negocio por los tres servicios

```bash
TOKEN=$(curl -si localhost:5161/api/sesiones -H 'Content-Type: application/json' \
  -d '{"correo":"demo-plantillas@integracion.invalid","contrasena":"demo-plantillas-local"}' \
  | sed -n 's/^[Ss]et-[Cc]ookie: sesion=\([^;]*\).*/\1/p')
ID=$(curl -s localhost:5100/api/v1/plantillas -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: demo-0001' \
  -d '{"nombre":"Resumen","contenido":{"titulo":"Resumen","columnas":[{"campo":"codigo","encabezado":"Código"}]}}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
curl -s -o reporte.pdf -w '%{http_code} %{content_type}\n' localhost:5111/api/reportes \
  -H "Authorization: Bearer $TOKEN" -H 'X-Request-Id: demo-traza-0001' -H 'Content-Type: application/json' \
  -d "{\"formato\":\"pdf\",\"origen\":{\"plantilla_id\":\"$ID\"},\"datos\":[{\"codigo\":\"DOC-001\"}]}"
```

**Resultado esperado:** `200 application/pdf` y `reporte.pdf` con el título «Resumen». Repetir el `POST` de plantillas con la misma `Idempotency-Key` devuelve el mismo `id`, sin duplicados.

También desde el frontend: http://localhost:5101 usa los microcomponentes contra la API real. La sesión de navegador usa el proxy HTTPS descrito en `apps/web/README.md`.

## 4. Trazabilidad por `X-Request-Id`

```bash
for s in reportes-api plantillas-api usuarios-roles-api; do
  docker compose -f compose.integracion.yaml logs --no-log-prefix $s | grep demo-traza-0001
done
```

**Resultado esperado:** una línea en Reportes (`POST /api/reportes`) y una en Plantillas (`GET /api/v1/plantillas/{id}`), ambas con el mismo `request_id`. Si Plantillas tuvo que descargar el JWKS, también aparecen su `llamada saliente` (`servicio_destino=usuarios-roles`, `ruta`, `estado`, `duracion_ms`) y la línea de Usuarios. Para forzar esa descarga, ejecuta `docker compose -f compose.integracion.yaml restart plantillas-api` antes del paso 3.

## 5. Detener un proveedor durante la operación

```bash
docker compose -f compose.integracion.yaml stop plantillas-api
# repetir el curl de /api/reportes del paso 3
docker compose -f compose.integracion.yaml start plantillas-api
```

**Resultado esperado:** con Plantillas detenido, Reportes responde `502 application/problem+json` en menos de 9 s, sin colgarse ni generar un PDF a medias. Al levantarlo, el mismo `curl` vuelve a `200` y Plantillas sigue con una sola plantilla en versión 1.

Variante del proveedor de Plantillas: `docker compose -f compose.integracion.yaml stop usuarios-roles-api`. Plantillas sigue leyendo con el JWKS en caché (200) y `/readyz` sigue en 200. Si además se reinicia Plantillas, la lectura responde `503 application/problem+json` hasta que Usuarios vuelve.

## 6. Usuario sin permiso

Repite el paso 3 con `sin-plantillas@integracion.invalid`. **Resultado esperado:** Plantillas rechaza la lectura (403) y Reportes responde problem+json. Hoy Reportes lo informa como `502`; está reportado a G1 (ver [integración del Hito 3](integracion-hito-3.md)).

## 7. Todo junto y automatizado

```bash
bash scripts/e2e-integracion.sh                                 # verde, igual al golden
E2E_MUTACION=sin-idempotencia bash scripts/e2e-integracion.sh   # rojo: «el reintento creó un duplicado»
docker compose -f compose.integracion.yaml down -v
```
