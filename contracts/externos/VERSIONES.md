# Versiones de los contratos externos

Los archivos de esta carpeta se copian desde la release del proveedor sin cambiar su contenido.
Cada YAML lleva un encabezado con la release, la versión y el commit, y esta tabla los repite. Al actualizar una copia, cambia esta tabla,
regenera el cliente con `pnpm codegen` y confirma `git diff --exit-code` en el mismo PR.

| Archivo | Proveedor | Release | Versión `info.version` | Commit del tag | `git hash-object` del asset original |
| --- | --- | --- | --- | --- | --- |
| [`usuarios-roles.yaml`](usuarios-roles.yaml) | [PINGESO-CIVIL/usuarios-roles](https://github.com/PINGESO-CIVIL/usuarios-roles) | [`hito-2`](https://github.com/PINGESO-CIVIL/usuarios-roles/releases/tag/hito-2) | 0.2.0 | `cc3715d4c3d4ddc38ae3b56e46293edcdd858606` | `75107f6b6e56ab00504e8fbad5ee2b7c773306d6` |
| [`auditoria.yaml`](auditoria.yaml) | [PINGESO-CIVIL/Auditoria](https://github.com/PINGESO-CIVIL/Auditoria) | [`hito-2`](https://github.com/PINGESO-CIVIL/Auditoria/releases/tag/hito-2) | 1.0.0 | `2ac9bea39deff501184a254ee4d866d18b17ae0e` | `c1f4d4fea2f4f22aa97d28f421a64dcb1c8c0526` |

Verificación del 17/12/2026: el contenido es idéntico al asset `openapi.yaml` de esa release y al
`contracts/openapi.yaml` del `main` del proveedor (sin diferencias al normalizar fin de línea).

## Cliente generado

| Contrato | Cliente | Cómo se genera |
| --- | --- | --- |
| `usuarios-roles.yaml` | `apps/web/src/types/usuarios-roles.gen.ts` | `pnpm codegen` (`scripts/codegen.mjs`), marcado `DO NOT EDIT`; el job `calidad` falla si difiere |
| `auditoria.yaml` | `apps/api/internal/auditoria/contrato.gen.go` | `pnpm codegen` (`scripts/cliente-go.mjs`), marcado `DO NOT EDIT`; el job `calidad` falla si difiere |

El cliente de Auditoría solo incluye las operaciones que usa Plantillas: `POST` y `GET /api/v1/events`. El E2E integrado valida la respuesta real de `GET /api/v1/events` contra `auditoria.yaml`.

La API Go no tiene un cliente generado de Usuarios: solo descarga el JWKS (`internal/auth/jwks.go`),
cuyo formato se valida contra este contrato en el E2E integrado (`e2e/integracion.py`).

## Consumidores de nuestro contrato

| Consumidor | Copia | Estado |
| --- | --- | --- |
| Reportes (G1) | `PINGESO-CIVIL/reportes:contracts/externos/plantillas.yaml` | Es la versión de `hito-1`, fijada a un SHA de la historia anterior a la reescritura (`d4b7121`). Los cambios posteriores son compatibles (oasdiff sin cambios incompatibles). Ver [integración del Hito 3](../../docs/integracion-hito-3.md). |
