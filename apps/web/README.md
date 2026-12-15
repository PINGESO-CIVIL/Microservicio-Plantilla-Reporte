# Frontend – Plantillas de reporte

Vue 3 (Composition API y `<script setup>`) y Vite.

## Desarrollo

```bash
cd apps/web
npm ci
npm run dev        # http://localhost:5173
```

Vite dirige `/api` a `http://localhost:5100` para desarrollo aislado. Para otra dirección, configura `BACKEND_URL` en el entorno de Vite. Ese servidor no ofrece el login de Usuarios; para el flujo completo, usa Nginx HTTPS.

## Con Docker

Desde la raíz:

```bash
docker compose up -d --build
```

El frontend aislado queda en `http://localhost:5101`. Nginx sirve los recursos estáticos y dirige `/api/v1/` al backend. Este modo HTTP no acepta cookies de sesión ni sirve login; para usar la aplicación con Usuarios, levanta el modo HTTPS descrito abajo.

## Uso

Ingresa desde la propia aplicación con la cuenta de Usuarios y Roles. El navegador envía la cookie canónica que emite Usuarios. Un usuario con permiso de lectura puede consultar sus recursos; la interfaz solo muestra edición para quien también tenga permiso de operación. La API sigue siendo la autoridad de permisos y ámbito.

## Estructura

```
src/
  shared/http-client.api.ts  Fetch, sesión y errores
  types/contract.gen.ts     Tipos y rutas generados desde OpenAPI
  components/              Listado, editor e historial
  dev-app/                  Aplicación de desarrollo
```

## Hito 2: sesión web real por HTTPS

La sesión del navegador se prueba contra **Usuarios y Roles** (contrato fijado a
`cc3715d4c3d4ddc38ae3b56e46293edcdd858606`). Levanta Usuarios por separado
siguiendo sus instrucciones **solo en un entorno local/efímero**. Configura
`FRONTEND_URL` de Usuarios con el origen HTTPS exacto de Plantillas, incluido su
puerto. Su backend debe ser alcanzable por `USUARIOS_UPSTREAM`. El backend de
Plantillas se configura por separado para validar la llave pública JWKS, el
emisor y la audiencia de Usuarios.

Para la instalación HTTPS local con certificados de prueba (desde la raíz):

```sh
dir="$(mktemp -d)"
openssl req -x509 -newkey rsa:2048 -sha256 -days 1 -nodes \
  -keyout "$dir/key.pem" -out "$dir/cert.pem" \
  -subj '/CN=localhost' -addext 'subjectAltName=DNS:localhost'
export WEB_TLS_CERT="$dir/cert.pem" WEB_TLS_KEY="$dir/key.pem"
export WEB_HTTPS_PORT=5143
export USUARIOS_UPSTREAM=http://host.docker.internal:5161
docker compose -f compose.yaml -f compose.sesion-web.yaml up --build frontend-https
```

Abre `https://localhost:5143` con el certificado local que acabas de generar o
uno confiable; no desactives TLS para un despliegue. El valor predeterminado de
`USUARIOS_UPSTREAM` supone un backend de Usuarios publicado en el puerto local
5161 y accesible desde la red Docker. En Linux, un puerto de Usuarios ligado a
127.0.0.1 puede no ser alcanzable mediante la puerta de enlace Docker. Para
pruebas repetibles, prefiere una red Compose privada compartida con alias del
proveedor (p. ej., `http://usuarios:8080`) en vez de abrir su puerto
públicamente. No se necesita acceso a cuentas de un ambiente compartido.
`http://localhost:5101` y el Vite predeterminado no ofrecen sesión de
navegador; se conservan para desarrollo aislado del frontend/backend.

| Operación web | Ruta al servicio de Usuarios |
| --- | --- |
| Iniciar | `POST /api/sesiones` |
| Consultar | `GET /api/sesiones/actual` |
| Renovar | `POST /api/sesiones/actual/renovacion` y luego `GET /api/sesiones/actual` |
| Cerrar | `DELETE /api/sesiones/actual` |

Usuarios emite y elimina **una única cookie** `sesion`, host-only (`Domain`
ausente), `Path=/`, `HttpOnly; Secure; SameSite=Lax`. El proxy no altera esa
cookie ni expone rutas de administración; requiere el `Origin` HTTPS exacto
en escrituras de sesión, y para escrituras con cookie hacia Plantillas. Nginx
bloquea el intercambio histórico de Plantillas `/api/v1/sesiones` en el origen
web; puede existir para clientes de API directos fuera de este origen cuando
estén autorizados. No mezcles sesiones emitidas anteriormente en
`Path=/api` con este origen: si ese intercambio se utilizó manualmente en el
mismo host, elimina esa cookie antigua desde el navegador antes de probar.
JavaScript no lee ni conserva JWT. Acceso al listado:
`plantillas:leer`; creación y cambios: también `plantillas:operar` y el
ámbito propietario que verifica la API. Los nombres de rol no conceden acceso.

Renovar actualiza los permisos y el estado en la UI; no revoca instantáneamente
JWT previos. Cerrar elimina la cookie de ese navegador si Usuarios responde
204. Según el contrato de Usuarios, los JWT previamente emitidos pueden
seguir válidos hasta `exp` (como máximo 15 minutos). No recopiles cookies,
credenciales ni cuerpos de autenticación en las evidencias.
