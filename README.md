# Plantillas de reporte

Microservicio Go y frontend Vue para crear, consultar, versionar y dar de baja plantillas de reporte.

## Arranque local

```sh
docker compose up -d --build
```

Los puertos provisionales son API **5100** y frontend **5101**. Para asignar `51N0` y `51N1`, copia `.env.example` a `.env` y ajusta ambos puertos. PostgreSQL queda en la red interna de Compose. La configuración sirve para desarrollo local.

- Frontend en http://localhost:5101.
- API interactiva en http://localhost:5100/api/docs con `API_ENV=dev`.
- Comprobaciones en `GET /healthz` y `GET /readyz`.
- La auditoría no se guarda en este servicio: se envía a MS Auditoría (`AUDITORIA_URL`, local `http://localhost:5180`). Ver [integración con Auditoría](docs/integracion-auditoria.md).
- Hito 2 usa PostgreSQL. Compose aplica las migraciones en `migrate` antes de iniciar el backend.

Usuarios y Roles emite el JWT. Plantillas lo verifica con su JWKS y aplica los permisos firmados por operación. Configura `AUTH_JWKS_URL`, `AUTH_ISSUER` y `AUTH_AUDIENCE` según [la integración](docs/integracion-usuarios.md). Las integraciones y Swagger pueden usar Bearer. Para el navegador usa [el proxy HTTPS de origen único](apps/web/README.md), que conserva la cookie del proveedor sin entregar el JWT a JavaScript. En producción usa `API_ENV=prod`, HTTPS y credenciales de PostgreSQL inyectadas por el entorno.

Para reintentar una creación o edición, envía el mismo `Idempotency-Key` y el mismo cuerpo en ambas peticiones. PostgreSQL conserva la primera respuesta exitosa en la transacción de negocio. Una clave del mismo actor y operación con otra petición produce 409. La cabecera es opcional para mantener compatibilidad con el Hito 1.

La rama local `entrega/hito-1` conserva la versión simulada para la primera entrega.

## Para los servicios que nos consumen

Plantillas depende de su PostgreSQL, del JWKS de **Usuarios y Roles** y de **Auditoría** (solo envío de eventos, sin bloquear). Hoy lo consume **Reportes (G1)** con `GET /api/v1/plantillas/{id}`, reenviando el JWT del usuario y el `X-Request-Id`.

| Qué | Valor |
| --- | --- |
| Imagen de la API | `ghcr.io/pingeso-civil/plantillas-api` (tags: `hito-3`, SHA completo, SHA corto y `latest` en `main`). Escucha en el puerto `8000`. |
| Imagen de migraciones | `ghcr.io/pingeso-civil/plantillas-migrate` (mismos tags). Ejecuta Goose; necesita `GOOSE_DRIVER=postgres` y `GOOSE_DBSTRING`. |
| Contrato | [`contracts/openapi.yaml`](contracts/openapi.yaml), adjunto a cada release `hito-*` |
| Microcomponentes | `@pingeso-civil/plantillas-ui` en GitHub Packages (`TemplatesList`, `TemplateEditor`, `TemplateVersions`). Reciben `context: { baseUrl, onUnauthorized }`; la API se sirve en el mismo origen mediante un proxy. |
| Permisos | `plantillas:leer` para leer y `plantillas:operar` para escribir; `plantillas:administrar` amplía el alcance a recursos ajenos |
| Escrituras | `Idempotency-Key` opcional en `POST` y `PUT`; reintentar con la misma clave no duplica |

Variables de la API: `DATABASE_URL` (obligatoria), `AUTH_JWKS_URL` (HTTPS, o HTTP solo con `API_ENV=dev`), `AUTH_ISSUER`, `AUTH_AUDIENCE`, `API_ENV` (`dev` o `prod`), `HTTP_ADDR` (por defecto `:8000`), `DATABASE_TIMEOUT` (por defecto `5s`, máximo `30s`), `AUDITORIA_URL` (obligatoria, HTTPS o HTTP solo con `API_ENV=dev`), `AUDITORIA_TIMEOUT` (por defecto `5s`, máximo `30s`) y `APP_VERSION`. Si falta o es inválida alguna, el proceso termina al arrancar.

Para consumir desde npm, agrega `@pingeso-civil:registry=https://npm.pkg.github.com` a tu `.npmrc` y ejecuta `npm install @pingeso-civil/plantillas-ui vue`. Importa los estilos con `import "@pingeso-civil/plantillas-ui/style.css"`.

### Entorno integrado (Hito 3)

[`compose.integracion.yaml`](compose.integracion.yaml) levanta Usuarios y Roles, Plantillas, Reportes, Gestor de Información y Auditoría, cada uno con su base y sus migraciones. Usa imágenes publicadas en GHCR; las que otro grupo aún no publica se construyen desde su release con `scripts/e2e-integracion.sh`. El frontend queda en https://localhost:5101. Los datos de prueba se siembran por las APIs de cada dueño.

```sh
python3 -m pip install -r e2e/requirements-integracion.txt
bash scripts/e2e-integracion.sh        # levanta, siembra, recorre el flujo y compara con el golden
```

Detalles en [integración del Hito 3](docs/integracion-hito-3.md), [versiones de los contratos externos](contracts/externos/VERSIONES.md) y [guion de la demostración](docs/demo-hito-3.md).

## Desarrollo y evidencia

```sh
pnpm install --frozen-lockfile
pnpm codegen
git diff --exit-code
cd apps/api
go build ./...
go test ./...
```

El [contrato](contracts/openapi.yaml) declara permisos por operación. Las operaciones de creación y actualización aceptan cuerpos JSON de hasta 1 MiB. El cliente TypeScript y la tabla de rutas Go se generan desde ese archivo.

Regenera el repositorio SQL con `sqlc generate` (v1.29.0) desde la raíz. Usa el contenedor `migrate` para preparar una base exclusiva de pruebas. Con `TEST_DATABASE_URL` apuntando a esa base, ejecuta `bash scripts/e2e.sh` en Linux. Para una sola entrada de la matriz, usa `bash scripts/e2e.sh normal Pacific/Auckland` o `bash scripts/e2e.sh normal UTC`. El informe del binario se escribe en `coverage/e2e.cover`.

Consulta [arquitectura y propiedad de datos](docs/arquitectura.md), [modos de falla](docs/modos-de-falla.md) y [entrega de hitos](docs/entrega.md). El [pipeline](../../actions/workflows/ci.yml) usa un enlace relativo. SonarQube se ejecuta en una instancia local con `scripts/sonar-local.ps1` (Docker Desktop); la captura del Quality Gate del commit entregado va en el issue de entrega.
