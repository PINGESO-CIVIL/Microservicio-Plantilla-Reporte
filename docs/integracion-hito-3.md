# Integración del Hito 3

## Servicios del flujo

El entorno integrado levanta los 5 servicios del laboratorio. Además del flujo de abajo, Reportes lee lotes de **Gestor de Información** (`origen.lote_id`) y Plantillas envía sus eventos a **Auditoría** (`POST /api/v1/events`, con el JWT del usuario y el `X-Request-Id`).

```text
Navegador / E2E ──login──▶ Usuarios y Roles (emite JWT, publica JWKS)
        │
        └──POST /api/reportes (Bearer + X-Request-Id)──▶ Reportes (G1)
                                                           │ GET /api/v1/plantillas/{id}
                                                           │ (reenvía el mismo JWT y X-Request-Id)
                                                           ▼
                                                    Plantillas (G3, este repo)
                                                           │ GET /.well-known/jwks.json (cuando falta la llave)
                                                           ▼
                                                    Usuarios y Roles
```

| Rol | Servicio | Qué se usa | Imagen y versión fijada en `compose.integracion.yaml` |
| --- | --- | --- | --- |
| Proveedor de Plantillas | Usuarios y Roles | JWKS, login y sesión (`contracts/externos/usuarios-roles.yaml`, release `hito-2`) | `ghcr.io/pingeso-civil/usuarios-roles-api:7ff3f26` (= `latest`, `sha256:579c937f…c694`) y `usuarios-roles-migrate:7ff3f26` (`sha256:fb1239d9…de61`) |
| Consumidor de Plantillas | Reportes (G1) | `GET /api/v1/plantillas/{id}`; espera `contenido.titulo` y `contenido.columnas[{campo, encabezado}]` | `ghcr.io/pingeso-civil/reportes-api:ad635e8e…` (= `latest`, `sha256:0dc4be31…78d7`) y `reportes-migrate` (**no publicado**) |
| Proveedor de Reportes | Gestor de Información (G2) | `POST /api/v1/lotes` (seed por su API) y `GET /api/v1/registros?lote_id=` desde Reportes | `gestor-de-info-{api,migrate}:hito-2` (construidas desde la release `hito-2`, bloqueo 6) |
| Proveedor de Plantillas | Auditoría | `POST /api/v1/events` (`contracts/externos/auditoria.yaml`, release `hito-2`) | `auditoria-{api,migrate}:hito-2` (construidas desde la release `hito-2`, bloqueo 7) |

Plantillas publica `ghcr.io/pingeso-civil/plantillas-api` y `plantillas-migrate` desde el job
`imagen` (tags: SHA completo, SHA corto, `latest` en `main` y el nombre del tag `hito-*`).

## Autenticación entre servicios

- El JWT lo emite Usuarios por login real (`API_ENV=test`, sin `/api/dev/tokens`). Plantillas y Reportes lo validan contra `AUTH_JWKS_URL=http://usuarios-roles-api:8080/.well-known/jwks.json`.
- Reportes reenvía el JWT del usuario a Plantillas en `Authorization: Bearer`. No hay credenciales de servicio.
- Permisos que necesita el usuario del flujo: `reportes:generar` (Reportes) y `plantillas:leer` (Plantillas). Para crear plantillas, `plantillas:operar`. El seed crea el rol `plantillas_reportes_demo` con los tres por la API de roles de Usuarios.

## Bloqueos y dependencias abiertas

| # | Dependencia | Evidencia (17/12/2026) | Mitigación mientras tanto | Issue |
| --- | --- | --- | --- | --- |
| 1 | `ghcr.io/pingeso-civil/reportes-migrate` no es accesible | Token anónimo de GHCR + `tags/list` → 403 | `scripts/e2e-integracion.sh` la construye desde `PINGESO-CIVIL/reportes@ad635e8…` solo si no se puede descargar, y lo registra como `REPORTES_MIGRATE_ORIGEN=build-local-por-bloqueo:reportes@…` | [reportes#12](https://github.com/PINGESO-CIVIL/reportes/issues/12) |
| 2 | Reportes traduce el 403 de Plantillas a 502 «proveedor externo no disponible» | `permisos.reporte_sin_plantillas_leer` en el golden | El golden registra el comportamiento actual; cuando G1 lo corrija hay que actualizar el golden | [reportes#12](https://github.com/PINGESO-CIVIL/reportes/issues/12) |
| 3 | La copia de nuestro contrato en Reportes es la de `hito-1`, fijada a `d4b7121` (SHA de la historia reescrita) | `diff` vacío contra `git show hito-1:contracts/openapi.yaml` | Los cambios posteriores son compatibles (oasdiff sin cambios incompatibles) | [reportes#12](https://github.com/PINGESO-CIVIL/reportes/issues/12) |
| 4 | Las imágenes de Usuarios no tienen tag `hito-2` | Tags publicados: `9e177ae`, `d5771f9`, `7ff3f26`, `latest` | Se fija `7ff3f26` (igual a `latest`, cuyo contrato coincide con la release `hito-2`) | [usuarios-roles#99](https://github.com/PINGESO-CIVIL/usuarios-roles/issues/99) |
| 6 | Gestor de Información no publica imágenes en GHCR | `gestor-de-info-api` y `gestor-de-info-migrate` → 403 anónimo | El script las construye desde la release `hito-2` y lo registra en `GESTOR_*_ORIGEN` | [gestor-de-info#88](https://github.com/PINGESO-CIVIL/gestor-de-info/issues/88) |
| 7 | Auditoría no publica imágenes en GHCR (su CI no tiene paso de publicación) | `auditoria-api` y `auditoria-migrate` → 403 anónimo | El script las construye desde la release `hito-2` y lo registra en `AUDITORIA_*_ORIGEN` | [Auditoria#3](https://github.com/PINGESO-CIVIL/Auditoria/issues/3) |
| 5 | Visibilidad pública de `plantillas-api` y `plantillas-migrate` | Hoy 403 anónimo (aún no se publican) | Después del primer push a `main`, un admin del paquete la cambia a pública en *Package settings* | Interno |

Todos los issues cruzados llevan la etiqueta `integracion` y se enlazan desde el issue #20 y desde
el issue de entrega del Hito 3.

### Borrador A · `PINGESO-CIVIL/reportes`

> **Título:** Integración Hito 3 con Plantillas: publicar `reportes-migrate`, contrato `hito-2` y 403 de Plantillas
>
> Probamos el flujo Usuarios → Reportes → Plantillas con `reportes-api:ad635e8e…` (funciona: PDF 200 y `X-Request-Id` propagado). Para cerrar la integración:
>
> 1. `ghcr.io/pingeso-civil/reportes-migrate` responde 403 sin sesión. ¿Pueden publicarla con el mismo tag que la API y dejarla pública?
> 2. `contracts/externos/plantillas.yaml` corresponde a nuestro `hito-1` y apunta a `d4b7121`, que ya no existe en nuestra historia. Por favor, tómenlo de nuestra release `hito-2` o `hito-3`. Los cambios son compatibles (header `Idempotency-Key` opcional y `POST /api/v1/sesiones`).
> 3. Cuando Plantillas responde 403 (usuario sin `plantillas:leer`), Reportes devuelve 502 «proveedor externo no disponible». ¿Podrían propagarlo como 403 problem+json con un detalle claro? Hoy un usuario sin permiso ve un mensaje de caída.
>
> Entorno para reproducir: `compose.integracion.yaml` y `scripts/e2e-integracion.sh` en nuestro repo.

### Borrador B · `PINGESO-CIVIL/usuarios-roles`

> **Título:** Etiquetar las imágenes de la release `hito-2` (y `hito-3`)
>
> Consumimos `usuarios-roles-api` y `usuarios-roles-migrate` en nuestro entorno integrado. Los tags publicados son SHA cortos y `latest`, pero ninguno corresponde al commit de la release `hito-2` (`cc3715d`). ¿Pueden publicar también el tag `hito-2` (y luego `hito-3`), o indicar qué digest corresponde a cada release? Por ahora fijamos `7ff3f26`.

### Borrador C · `PINGESO-CIVIL/gestor-de-info`

> **Título:** Integración Hito 3: publicar `gestor-de-info-api` y `gestor-de-info-migrate` en GHCR
>
> Reportes consume Gestor de Información en el entorno integrado de Plantillas (`compose.integracion.yaml`). Las imágenes `ghcr.io/pingeso-civil/gestor-de-info-api` y `-migrate` responden 403 sin sesión. ¿Pueden publicarlas con el tag `hito-2` (y luego `hito-3`) y dejarlas públicas? Mientras tanto las construimos desde su release `hito-2` (`7732884`). El flujo Usuarios → Reportes → Gestor + Plantillas funciona con el permiso `registros:leer`.

### Borrador D · `PINGESO-CIVIL/Auditoria`

> **Título:** Integración Hito 3: publicar las imágenes de Auditoría en GHCR
>
> Plantillas envía eventos a `POST /api/v1/events` con el JWT del usuario (permiso `auditoria:operar`). Su CI no publica imágenes y `ghcr.io/pingeso-civil/auditoria-api` y `-migrate` responden 403. ¿Pueden publicarlas con el tag `hito-2`/`hito-3` y visibilidad pública? Además, la API termina al arrancar si el JWKS de Usuarios aún no responde; en nuestro compose lo resolvemos con `restart: on-failure`, pero sería más robusto reintentar la descarga.
