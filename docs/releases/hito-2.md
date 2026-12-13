# Hito 2 · Refinamiento y calidad

La API persiste plantillas y auditoría en PostgreSQL, admite reintentos idempotentes de creaciones y actualizaciones, valida el JWT de Usuarios y Roles contra JWKS y autoriza por permisos y protege las ediciones concurrentes.

- SHA de main asociado a `hito-2`.
- Run verde y Quality Gate del mismo SHA.
- El borrador creado por CI adjunta `openapi.yaml`, `sbom.cdx.json` y `oasdiff-hito-1.txt` e informe saneado del E2E con Usuarios `e2e-identidad.json`.
- Enlazar `docs/modos-de-falla.md`, `e2e/testdata/concurrencia.golden.json` y el run rojo de la mutación.

Antes de fijar el tag protegido, ejecutar manualmente CI en `main` para ese SHA y verificar el Quality Gate y la integración real. Ejecutar también «E2E sin protección de versión» en el mismo SHA: solo ese escenario aislado debe terminar en rojo por el conflicto esperado. Guardar el enlace del run negativo y la evidencia visual que sube el E2E de identidad. No publicar si falla una verificación normal.
