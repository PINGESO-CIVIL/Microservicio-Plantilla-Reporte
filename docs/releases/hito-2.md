# Hito 2 · Refinamiento y calidad

La API persiste plantillas y auditoría en PostgreSQL, admite reintentos idempotentes de creaciones y actualizaciones, valida el JWT de Usuarios y Roles contra JWKS y autoriza por permisos y protege las ediciones concurrentes.

- SHA de main asociado a `hito-2`.
- Run verde y Quality Gate del mismo SHA.
- El borrador creado por CI adjunta `openapi.yaml`, `sbom.cdx.json` y `oasdiff-hito-1.txt` e informe saneado del E2E con Usuarios `e2e-identidad.json`.
- Enlazar `docs/modos-de-falla.md`, `e2e/testdata/concurrencia.golden.json` y el run rojo de la mutación.
