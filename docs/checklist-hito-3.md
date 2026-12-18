# Checklist del Hito 3 · Integración (entrega 08/01/2027)

Estado al 17/12/2026, revisado sobre la rama `hito-3/integracion` con los 5 servicios del laboratorio (Usuarios y Roles, Plantillas, Reportes, Gestor de Información y Auditoría).
Leyenda: ✅ hecho y verificado en local · ⏳ hecho en el repositorio, falta push, permisos o el run del tag · ❌ pendiente · 🔒 bloqueado por otro grupo.

## 0. Paso previo obligatorio

- ⏳ Imagen propia (`plantillas-api`, `plantillas-migrate`) publicada y **pública** en `ghcr.io/pingeso-civil/`. El job `imagen` la publica al hacer push a `main`. Después un admin cambia la visibilidad a *Public* en *Package settings*.
- 🔒 Proveedores con release `hito-2` e imagen accesible:
  - Usuarios y Roles: release `hito-2` publicada. Sus imágenes no tienen el tag `hito-2`, así que se fija `7ff3f26` (borrador B).
  - Auditoría: release `hito-2` publicada, pero **no tiene imágenes en GHCR**. Se construyen desde la release (borrador D).
  - Gestor de Información (proveedor de Reportes): release `hito-2`, pero **no tiene imágenes públicas**. Se construyen desde la release (borrador C).
  - Reportes (consumidor): `reportes-migrate` no es accesible (borrador A).
- ✅ `contracts/externos/usuarios-roles.yaml` y `auditoria.yaml` son iguales a los publicados, con la versión en el encabezado y en `contracts/externos/VERSIONES.md`.
- ✅ Issues cruzados abiertos: [reportes#12](https://github.com/PINGESO-CIVIL/reportes/issues/12), [usuarios-roles#99](https://github.com/PINGESO-CIVIL/usuarios-roles/issues/99), [gestor-de-info#88](https://github.com/PINGESO-CIVIL/gestor-de-info/issues/88) y [Auditoria#3](https://github.com/PINGESO-CIVIL/Auditoria/issues/3). La etiqueta `integracion` existe en este repositorio. En los repositorios de los otros grupos no hay permiso para crearla.

## 1. Consumo de proveedores reales · DAS §2

- ✅ Ningún cliente apunta a Prism ni a MSW fuera de las pruebas unitarias.
- ✅ `AUTH_JWKS_URL` y `AUDITORIA_URL` apuntan al servicio real y se validan al arrancar (`internal/config/runtime.go`).
- ✅ Contrato del proveedor en `contracts/externos/` tomado de su release, con la versión en el encabezado.
- ✅ Tipos y clientes generados desde el contrato (`scripts/codegen.mjs`), sin cambios a mano.
- ✅ Prueba de contrato del consumidor: el E2E valida el JWKS, el login y los roles reales contra el OpenAPI de Usuarios, y el listado de eventos contra el de Auditoría.

## 2. Publicación para los consumidores · DAS §2 y §7

- ⏳ El job `imagen` publica con los tags `hito-3`, el SHA y `latest`. La visibilidad pública la cambia un admin.
- ✅ Contrato sin cambios incompatibles contra `hito-2` (oasdiff en `calidad`).
- ✅ README con la URL de la imagen, las variables de entorno y las dependencias.

## 3. Entorno integrado · DAS §4 y §8

- ⏳ `compose.integracion.yaml` levanta los 5 servicios con su PostgreSQL. Usuarios y la API de Reportes vienen de GHCR. Gestor, Auditoría y `reportes-migrate` se construyen desde la release de cada grupo mientras no las publiquen.
- ✅ Cada servicio tiene sus propias migraciones y su propia base.
- ✅ Datos sembrados por la API de cada dueño (roles por la API de Usuarios y lotes por la API de Gestor).
- ✅ El frontend funciona en el entorno integrado (`plantillas-web`).

## 4. Autenticación entre servicios · DAS §5

- ✅ El JWT lo emite Usuarios por login real y se valida contra `AUTH_JWKS_URL`.
- ✅ Reportes reenvía el JWT del usuario. No hay credenciales de servicio.
- 🔒 Usuario sin permiso: Plantillas responde 403 RFC 9457, pero Reportes lo traduce a 502 (borrador A).

## 5. Consistencia y resiliencia · DAS §2 y §3

- ✅ Las escrituras aceptan `Idempotency-Key` y un reintento no duplica el efecto.
- ✅ Los reintentos se hacen solo sobre operaciones idempotentes, con tope y espera creciente.
- ✅ No hay operaciones a medias: Auditoría es asíncrona y no revierte nada. Con Auditoría detenida, la escritura responde 200 (`falla_auditoria_detenida`).
- ✅ `/readyz` depende solo de PostgreSQL.
- ✅ `docs/modos-de-falla.md` incluye proveedor caído, lento, que rechaza o que responde fuera de contrato.

## 6. Pruebas de integración · DAS §9

- ✅ E2E de los 5 servicios: Usuarios → Reportes → Plantillas (+ Auditoría) y Reportes → Gestor + Plantillas (`flujo_lote`).
- ✅ Escenarios con Plantillas detenido o en pausa, Usuarios caído y Auditoría caída, con su estado final.
- ✅ Golden en `e2e/testdata/integracion/flujo.golden.json`.
- ✅ El E2E falla con `E2E_MUTACION=sin-idempotencia`.
- ⏳ El job `integracion` corre en `ci.yml`. Falta el run en verde sobre el commit entregado.

## 7. Observabilidad entre servicios · DAS §8

- ✅ `X-Request-Id` reenviado, y el mismo `request_id` aparece en los logs de Reportes, Plantillas, Usuarios y Gestor.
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
- `origin/feat/hito3-auditoria` (Sofía): cliente hacia MS Auditoría. Su historia estaba reescrita (mismos árboles, otros SHA), así que se integró en `hito-3/integracion` con *cherry-pick* de sus 6 commits, que conservan su autoría. Se resolvieron los conflictos en `server.go` y `docs/arquitectura.md`.
- `feature/hito2-7-jwks-verificacion`: ya está en `main` (`jwks_availability_test.go` idéntico).
- `feature/hito2-8-escritura-web` y `fix/hito2-9-migrador-e2e`: sustituidas por `test/hito2-validacion-conjunta` (PR #31).
- `main` y `entrega/hito-2` locales: historia anterior a la reescritura. No se suben.
