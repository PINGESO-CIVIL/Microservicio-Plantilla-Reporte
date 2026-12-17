---
name: Entrega Hito 3
about: Evidencia de integración entre servicios
title: Entrega Hito 3
---

Release:
SHA de `main` y run del tag:
Imágenes (digests de `plantillas-api` y `plantillas-migrate`):
Paquete UI (`@pingeso-civil/plantillas-ui`):
SonarQube (captura del Quality Gate de ese SHA):
Trivy (reportes de repositorio e imágenes):
Comparación oasdiff `hito-2` → `hito-3`:
E2E integrado (run y `e2e-integracion.json`):
E2E en rojo sin la protección:
Trazabilidad (logs con el mismo `request_id` en tres servicios):
Issues de integración:
Dependencias bloqueadas (con enlace al issue del proveedor):

### Antes de integrar
- [ ] Imágenes propias publicadas y públicas en GHCR.
- [ ] Release `hito-2` e imagen accesible de cada proveedor, o issue abierto en su repositorio.
- [ ] Contratos de `contracts/externos/` iguales a los publicados, con versión en `VERSIONES.md`.
- [ ] Issues cruzados con la etiqueta `integracion`.

### Consumo y publicación
- [ ] Sin Prism ni MSW fuera de pruebas aisladas; URLs reales validadas al arrancar.
- [ ] Clientes regenerados desde los contratos; prueba de contrato en el E2E.
- [ ] Contrato sin cambios incompatibles contra `hito-2`.
- [ ] README con imágenes, variables y dependencias.

### Entorno, auth y resiliencia
- [ ] `compose.integracion.yaml` solo con imágenes publicadas, una base por servicio y seed por API.
- [ ] JWT del servicio de autenticación real, reenviado entre servicios; rechazos en RFC 9457.
- [ ] `Idempotency-Key` en escrituras, timeouts y reintentos acotados, sin datos a medias.
- [ ] `/readyz` solo con la base propia y modos de falla entre servicios documentados.

### Pruebas y observabilidad
- [ ] E2E de 3 servicios con golden en `e2e/testdata/integracion/`.
- [ ] Escenario con proveedor detenido o lento y evidencia del E2E en rojo sin la protección.
- [ ] `X-Request-Id` en los logs de tres servicios y logs salientes con `servicio_destino`, `ruta`, `estado` y `duracion_ms`.

### Calidad y entrega
- [ ] Quality Gate, `calidad`, `seguridad`, `imagen` e `integracion` en verde sobre el SHA del tag.
- [ ] `.trivyignore.yaml` sin excepciones vencidas al 08/01/2027.
- [ ] Release con `openapi.yaml`, SBOM CycloneDX, `compose.integracion.yaml` y versiones de proveedores.
- [ ] `docs/demo-hito-3.md` con arranque desde cero, usuarios de prueba y proveedor detenido.
