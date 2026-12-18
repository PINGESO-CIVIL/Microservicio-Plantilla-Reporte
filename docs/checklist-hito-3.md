# Checklist del Hito 3 · Integración (entrega 08/01/2027)

Estado al 17/12/2026, revisado sobre la rama `hito-3/integracion`.
Leyenda: ✅ hecho y verificado en local · ⏳ hecho en el repositorio, falta push, permisos o el run del tag · ❌ pendiente · 🔒 bloqueado por otro grupo.

## 0. Paso previo obligatorio

- ⏳ Imagen propia (`plantillas-api`, `plantillas-migrate`) publicada y **pública** en `ghcr.io/pingeso-civil/`. El job `imagen` la publica al hacer push a `main`. Después un admin cambia la visibilidad a *Public* en *Package settings*.
- 🔒 Proveedores con release `hito-2` e imagen accesible:
  - Usuarios y Roles: release `hito-2` publicada. Sus imágenes no tienen el tag `hito-2`, así que se fija `7ff3f26` (borrador B).
  - Auditoría: release `hito-2` publicada. **No se encontró una imagen pública en GHCR**, así que hay que abrir un issue en `PINGESO-CIVIL/Auditoria`.
  - Reportes (consumidor): `reportes-migrate` no es accesible (borrador A).
- ✅ `contracts/externos/usuarios-roles.yaml` es igual al publicado, con la versión en el encabezado y en `contracts/externos/VERSIONES.md`.
- ❌ Etiqueta `integracion` e issues cruzados abiertos. Los borradores A y B están en `docs/integracion-hito-3.md`.

## 1. Consumo de proveedores reales · DAS §2

- ✅ Ningún cliente apunta a Prism ni a MSW fuera de las pruebas unitarias.
- ✅ `AUTH_JWKS_URL` (y `AUDITORIA_URL`, si se integra la rama de auditoría) apuntan al servicio real y se validan al arrancar (`internal/config/runtime.go`).
- ✅ Contrato del proveedor en `contracts/externos/` tomado de su release, con la versión en el encabezado.
- ✅ Tipos y clientes generados desde el contrato (`scripts/codegen.mjs`), sin cambios a mano.
- ✅ Prueba de contrato del consumidor: el E2E valida el JWKS, el login y los roles reales contra el OpenAPI de Usuarios.

## 2. Publicación para los consumidores · DAS §2 y §7

- ⏳ El job `imagen` publica con los tags `hito-3`, el SHA y `latest`. La visibilidad pública la cambia un admin.
- ✅ Contrato sin cambios incompatibles contra `hito-2` (oasdiff en `calidad`).
- ✅ README con la URL de la imagen, las variables de entorno y las dependencias.

## 3. Entorno integrado · DAS §4 y §8

- ✅ `compose.integracion.yaml` levanta Plantillas, su PostgreSQL, Usuarios y Reportes desde imágenes publicadas.
- ✅ Cada servicio tiene sus propias migraciones y su propia base.
- ✅ Datos sembrados por la API de cada dueño (roles por la API de Usuarios).
- ✅ El frontend funciona en el entorno integrado (`plantillas-web`).
- ❌ Auditoría todavía no está en `compose.integracion.yaml` (ver § Ramas).

## 4. Autenticación entre servicios · DAS §5

- ✅ El JWT lo emite Usuarios por login real y se valida contra `AUTH_JWKS_URL`.
- ✅ Reportes reenvía el JWT del usuario. No hay credenciales de servicio.
- 🔒 Usuario sin permiso: Plantillas responde 403 RFC 9457, pero Reportes lo traduce a 502 (borrador A).

## 5. Consistencia y resiliencia · DAS §2 y §3

- ✅ Las escrituras aceptan `Idempotency-Key` y un reintento no duplica el efecto.
- ✅ Los reintentos se hacen solo sobre operaciones idempotentes, con tope y espera creciente.
- ✅ No hay operaciones a medias: Plantillas no escribe en otros servicios, y Auditoría es asíncrona y no revierte nada.
- ✅ `/readyz` depende solo de PostgreSQL.
- ✅ `docs/modos-de-falla.md` incluye proveedor caído, lento, que rechaza o que responde fuera de contrato.

## 6. Pruebas de integración · DAS §9

- ✅ E2E de Usuarios → Reportes → Plantillas (`e2e/integracion.py`, `scripts/e2e-integracion.sh`).
- ✅ Escenario con Plantillas detenido o en pausa y Usuarios caído, con su estado final.
- ✅ Golden en `e2e/testdata/integracion/flujo.golden.json`.
- ✅ El E2E falla con `E2E_MUTACION=sin-idempotencia`.
- ⏳ El job `integracion` corre en `ci.yml`. Falta el run en verde sobre el commit entregado.

## 7. Observabilidad entre servicios · DAS §8

- ✅ `X-Request-Id` reenviado, y el mismo `request_id` aparece en los logs de Reportes, Plantillas y Usuarios.
- ✅ Los logs salientes registran `servicio_destino`, `ruta`, `estado` y `duracion_ms` (`internal/saliente`).
- ⏳ Evidencia en el artefacto del job `integracion`. Hay que adjuntarla al issue de entrega.

## 8. Umbrales · DAS §6 y §7

- ⏳ Quality Gate de SonarQube en verde: análisis en el tag `hito-*`, o `scripts/sonar-local.ps1` y su captura.
- ⏳ `calidad`, `seguridad`, `imagen` e `integracion` en verde. En local: gitleaks 0, Trivy 0, `go test` y `npm test` en verde.
- ✅ No hay `.trivyignore.yaml`, así que no hay excepciones vencidas.

## 9. Demostración

- ❌ Demostración en vivo desde el frontend, con el entorno levantado desde cero.
- ❌ Demostración con un proveedor caído.
- ✅ Guion en `docs/demo-hito-3.md`.

## 10. Formato de entrega

- ❌ PR `hito-3/integracion` → `main` fusionado, con el pipeline en verde.
- ❌ Tag `hito-3` sobre ese commit de `main`. Los tags son protegidos, así que se crea solo con todo en verde.
- ❌ Release con `openapi.yaml`, SBOM CycloneDX y `compose.integracion.yaml`, con las versiones de los proveedores en las notas (`docs/releases/hito-3.md`).
- ❌ Issue con la plantilla «Entrega Hito 3», enlazando la release y los issues de integración.

## Ramas

- `hito-3/integracion`: todo el trabajo del Hito 3. Va a `main` por PR.
- `origin/feat/hito3-auditoria` (Sofía): agrega el cliente hacia MS Auditoría. Su historia está reescrita (mismos árboles, otros SHA), así que se integra con *cherry-pick* de sus 6 commits, no con *merge*. Requiere agregar Auditoría a `compose.integracion.yaml`, y hoy no hay una imagen pública.
- `feature/hito2-7-jwks-verificacion`: ya está en `main` (`jwks_availability_test.go` idéntico).
- `feature/hito2-8-escritura-web` y `fix/hito2-9-migrador-e2e`: sustituidas por `test/hito2-validacion-conjunta` (PR #31).
- `main` y `entrega/hito-2` locales: historia anterior a la reescritura. No se deben subir.
