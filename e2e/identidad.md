# E2E con Usuarios y Roles

La prueba ejecuta los binarios reales de **Usuarios y Roles** y **Plantillas**
por Docker Compose, además del mismo frontend HTTPS de la integración web.
Mantiene dos PostgreSQL efímeros aislados, aplica las migraciones de ambos
repositorios y no publica los puertos de las bases. El único proveedor usado
es `PINGESO-CIVIL/usuarios-roles@cc3715d4c3d4ddc38ae3b56e46293edcdd858606`
en modo `test`. No se pide un token a `/api/dev/tokens`: los usuarios fixture
obtienen sus JWT mediante el login real y los permisos se crean en la API de
roles. No ejecutar contra instancias del curso ni de producción.

## Ejecución

Requisitos: Docker Compose v2, Git, OpenSSL, Python 3.12 y Chromium de Playwright.

```bash
python3 -m pip install playwright==1.62.0
python3 -m playwright install chromium
bash scripts/e2e-identidad.sh
```

El script descarga una copia temporal del SHA fijado. Para usar un checkout
local limpio en esa misma revisión, pasa `IDENTITY_E2E_SOURCE=/ruta/usuarios-roles`.
Usa puertos loopback 25161 (Usuarios), 25162 (Plantillas), 25180 (Auditoría simulada) y 25160 (web HTTPS).
Si uno está ocupado, modifica respectivamente `IDENTITY_E2E_PROVIDER_PORT`,
`IDENTITY_E2E_TEMPLATES_PORT` y `WEB_HTTPS_PORT` antes de correr el script.
Las contraseñas de ambas bases y la llave RSA se crean por ejecución. El
certificado HTTPS autofirmado permite comprobar atributos de cookie en un
navegador real; se acepta solo en ese navegador de pruebas. Compose elimina
contenedores, redes y volúmenes del proyecto temporal al terminar.

## Evidencia

El workflow `E2E con Usuarios y Roles` publica `e2e-identidad` solo después de
pasar: un JSON con la revisión fijada y resultados de las verificaciones,
sin nombres de cuentas, UUID, contraseñas, tokens, llaves ni tráfico. Comprueba
login y permisos de producto, escritura/versionado y aislamiento por
propietario, envío a Auditoría de los eventos con el UUID del actor, renovación, logout y
vencimiento de JWT reales, más un smoke de navegador sobre HTTPS. La prueba
de vencimiento usa el TTL mínimo de 1 min y una espera acotada; el cierre
de sesión elimina la cookie, no revoca por sí solo un Bearer ya emitido.

Este job complementa, no reemplaza, los E2E de Plantillas en UTC y
Pacific/Auckland, la prueba de concurrencia y los tests deterministas del
validador/JWKS. El contrato propio y las rutas generadas se verifican en el
workflow de calidad existente.
