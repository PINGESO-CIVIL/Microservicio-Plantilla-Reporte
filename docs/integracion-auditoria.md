# Integración con MS Auditoría

Plantillas de Reporte es **productor** de eventos: envía a Auditoría y no guarda auditoría propia
(la tabla `auditoria_plantillas` se elimina en la migración `00003`). Siguiendo DAS §2 la
dependencia es en un solo sentido; Auditoría consulta `GET /healthz` de este servicio.

El contrato de lo que se envía está en [`contracts/openapi.yaml`](../contracts/openapi.yaml): `webhooks.eventoAuditoria`
(cuerpo, cabeceras y comportamiento ante fallos) y `x-eventos-auditoria` en cada operación que emite eventos.

## Configuración

| Variable | Valor local | Descripción |
| --- | --- | --- |
| `AUDITORIA_URL` | `http://host.docker.internal:5180` | URL base de MS Auditoría. Obligatoria. HTTPS fuera de `dev`. En una red Compose compartida, usar el alias y puerto internos. |
| `AUDITORIA_TIMEOUT` | `5s` | Plazo de cada envío (máximo 30 s). |

## Cliente generado

Los tipos y las peticiones están en `internal/auditoria/contrato.gen.go`. Se generan desde
[`contracts/externos/auditoria.yaml`](../contracts/externos/auditoria.yaml) con `pnpm codegen` y no se editan a mano.
`cliente.go` agrega lo que no es parte del contrato: JWT, `X-Request-Id`, `Idempotency-Key` y plazos.

## Qué se envía

`POST {AUDITORIA_URL}/api/v1/events` con `Authorization: Bearer <token del usuario>` (requiere el permiso
`auditoria:operar`) y `X-Request-Id` de la petición original. Cuerpo:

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

El envío es asíncrono, con timeout explícito y sin reintentos. Si Auditoría falla, responde con
error o no contesta, el evento se pierde, se escribe un `warn` en el log (sin el token) y la
operación sobre la plantilla no se ve afectada. Al apagar la API se espera a los envíos en curso.
