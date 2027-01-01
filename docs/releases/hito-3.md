# Hito 3 · Integración

Plantillas se integra con los 5 servicios del laboratorio: Usuarios y Roles emite el JWT, Reportes (G1)
consume nuestras plantillas y los lotes de Gestor de Información (G2) para generar el PDF, y Plantillas
envía sus eventos a Auditoría. Lo verifica un E2E que recorre los cinco servicios.

## Cambios

- Imágenes públicas `ghcr.io/pingeso-civil/plantillas-api` y `plantillas-migrate` (tags `hito-3`, SHA y `latest`).
- Microcomponentes publicados como `@pingeso-civil/plantillas-ui` 0.3.0 en GitHub Packages.
- `compose.integracion.yaml`: Usuarios, Plantillas, Reportes, Gestor de Información y Auditoría, cada uno con su base y sus migraciones.
- Auditoría externa: Plantillas deja de guardar auditoría propia y envía eventos a MS Auditoría (`AUDITORIA_URL`) sin bloquear la operación.
- Los eventos que Auditoría no confirma quedan en `eventos_pendientes`, guardados en la misma transacción que la escritura, y se reenvían con espera creciente sin duplicarse.
- Cliente Go de Auditoría generado desde su contrato (`pnpm codegen`).
- El JWKS de Usuarios se reintenta ante fallas transitorias y el frontend del entorno integrado permite iniciar sesión (HTTPS).
- E2E integrado (`scripts/e2e-integracion.sh`) con golden en `e2e/testdata/integracion/`: login real, escritura idempotente, reporte PDF por Reportes, trazabilidad por `X-Request-Id` en los tres servicios, usuario sin permiso, Plantillas caído y lento, Usuarios caído con y sin JWKS en caché, y validación de respuestas contra los contratos.
- Logs de llamadas salientes con `servicio_destino`, `ruta`, `estado` y `duracion_ms`. Se acepta el `X-Request-Id` del llamador.
- Corrección: una petición cancelada por un consumidor ya no deja la caché de JWKS marcada como caída.
- Modos de falla entre servicios en `docs/modos-de-falla.md` y guion en `docs/demo-hito-3.md`.
- Contrato sin cambios incompatibles respecto de `hito-2` (`oasdiff-hito-2.txt`).

## Versiones de los proveedores y consumidores usados

| Servicio | Contrato | Imagen |
| --- | --- | --- |
| Usuarios y Roles | release `hito-2` (0.2.0, `cc3715d`) | `usuarios-roles-api:7ff3f26`, `usuarios-roles-migrate:7ff3f26` |
| Gestor de Información (G2) | release `hito-2` (`7732884`) | `gestor-de-info-{api,migrate}:hito-2`, construidas desde la release mientras no sean públicas |
| Auditoría | release `hito-2` (1.0.0, `2ac9bea`) | `auditoria-{api,migrate}:hito-2`, construidas desde la release mientras no sean públicas |
| Reportes (G1) | su `main` `ad635e8` | `reportes-api` con el tag del SHA completo de `ad635e8` (igual a `latest`); `reportes-migrate` construida desde ese SHA mientras no sea pública |

## Evidencias de entrega

Reportes de Trivy en los artefactos `trivy-repositorio` y `trivy-imagenes` del CI.

- SHA de `main` del tag `hito-3`:
- Digests de `plantillas-api` y `plantillas-migrate` (`imagenes.txt`):
- Run verde, Quality Gate y E2E integrado:
- Run rojo de la mutación sin `Idempotency-Key` (workflow manual independiente):
- Issues de integración: [reportes#12](https://github.com/PINGESO-CIVIL/reportes/issues/12), [usuarios-roles#99](https://github.com/PINGESO-CIVIL/usuarios-roles/issues/99), [gestor-de-info#88](https://github.com/PINGESO-CIVIL/gestor-de-info/issues/88), [Auditoria#3](https://github.com/PINGESO-CIVIL/Auditoria/issues/3)

## Adjuntos

`openapi.yaml`, `compose.integracion.yaml`, `sbom-api.cdx.json`, `sbom-migrate.cdx.json`,
`oasdiff-hito-2.txt`, `imagenes.txt`, `e2e-integracion.json`, `e2e-integracion-sin-proteccion.log`
y `e2e-identidad.json`.
