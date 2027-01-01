# Integración con MS Auditoría

Plantillas de Reporte es **productor** de eventos: envía a Auditoría y no guarda auditoría propia
(la tabla `auditoria_plantillas` se elimina en la migración `00003`). Solo conserva en `eventos_pendientes`
los eventos que Auditoría todavía no confirma (migración `00004`). Siguiendo DAS §2 la
dependencia es en un solo sentido; Auditoría consulta `GET /healthz` de este servicio.

El contrato de lo que se envía está en [`contracts/openapi.yaml`](../contracts/openapi.yaml): `webhooks.eventoAuditoria`
(cuerpo, cabeceras y comportamiento ante fallos) y `x-eventos-auditoria` en cada operación que emite eventos.

## Configuración

| Variable | Valor local | Descripción |
| --- | --- | --- |
| `AUDITORIA_URL` | `http://host.docker.internal:5180` | URL base de MS Auditoría. Obligatoria. HTTPS fuera de `dev`. En una red Compose compartida, usar el alias y puerto internos. |
| `AUDITORIA_TIMEOUT` | `5s` | Plazo de cada llamada (máximo 30 s). |

## Cliente generado

Los tipos y las peticiones están en `internal/auditoria/contrato.gen.go`. Se generan desde
[`contracts/externos/auditoria.yaml`](../contracts/externos/auditoria.yaml) con `pnpm codegen` y no se editan a mano.
`cliente.go` y `entrega.go` agregan lo que no es parte del contrato: JWT, `X-Request-Id`, `Idempotency-Key`, plazos y reenvío.

## Qué se envía

`POST {AUDITORIA_URL}/api/v1/events` con `Authorization: Bearer <token del usuario>` (requiere el permiso
`auditoria:operar`), `X-Request-Id` de la petición original e `Idempotency-Key` con el identificador del evento. Cuerpo:

```json
{
  "timestamp": "2026-12-13T18:00:00Z",
  "level": "info",
  "service": "plantilla-reporte",
  "event_type": "plantilla.actualizada",
  "message": "Se creó una nueva versión inmutable de la plantilla",
  "request_id": "d04cba93-857b-4711-8525-24fc7c9dc4eb",
  "source": "plantillas-service",
  "metadata": {
    "plantilla_id": "550e8400-e29b-41d4-a716-446655440000",
    "version": 3,
    "actor_id": "11111111-1111-4111-8111-111111111111"
  }
}
```

`metadata` lleva sólo `plantilla_id`, `version` y `actor_id`; nunca el contenido de la plantilla.

| `event_type` | Cuándo | `level` | `version` |
| --- | --- | --- | --- |
| `plantilla.creada` | `POST /api/v1/plantillas` exitoso | `info` | 1 |
| `plantilla.actualizada` | `PUT` exitoso | `info` | nueva versión |
| `plantilla.eliminada` | `DELETE` exitoso (baja lógica) | `info` | versión vigente |
| `plantilla.conflicto_version` | `PUT` rechazado con 409 por `version_esperada` | `warn` | versión esperada por el cliente |

Las reproducciones idempotentes (mismo `Idempotency-Key`) no vuelven a emitir el evento.

## Comportamiento ante fallos

1. El evento se guarda en `eventos_pendientes` **en la misma transacción** que la escritura. Si la
   escritura se confirma, su evento existe.
2. Después de responder, Plantillas lo envía en segundo plano y lo borra cuando Auditoría contesta 2xx.
3. Si Auditoría falla, reintenta hasta 5 veces con espera creciente (1, 2, 4, 8 y 16 s).
4. Si sigue caída, o si la API se reinicia, el evento queda guardado y sale con la próxima escritura
   o listado del mismo usuario.

| Situación | Qué hace Plantillas |
| --- | --- |
| No hay conexión, o responde 401, 403, 429 o 500 | El evento no quedó registrado: se puede reenviar tal cual |
| Se corta sin respuesta, o responde 502, 503 o 504 | Pudo quedar registrado (`incierto`): antes de reenviar consulta `GET /api/v1/events` por `request_id`, tipo, hora y metadatos. Si ya está, lo da por entregado |
| La consulta anterior no está permitida (falta `auditoria:consultar`) | No reenvía a ciegas: el evento sigue pendiente e incierto |
| Responde 400, 413 o 422 | No cumple el contrato: queda `rechazado` para revisión y no se reintenta |

La consulta previa es necesaria porque Auditoría no descarta duplicados por `Idempotency-Key`. Queda una
ventana mínima: si al consultar Auditoría todavía está procesando el primer envío, el evento podría
repetirse. Solo se cierra cuando Auditoría descarte duplicados por esa clave, que ya viaja en todos los reenvíos.

Auditoría registra como autor al dueño del JWT. Por eso un evento solo se envía con un JWT de su propio
actor, tomado de la petición en curso. El JWT vive en memoria y nunca se guarda ni se escribe en el log.

Para ver qué está pendiente en el entorno integrado:

```sh
docker compose -f compose.integracion.yaml exec -T plantillas-db psql -U plantillas -c \
  "SELECT evento->>'event_type' AS evento, estado, incierto, intentos FROM eventos_pendientes"
```
