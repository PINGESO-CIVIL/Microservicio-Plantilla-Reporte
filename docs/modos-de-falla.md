# Modos de falla

| Falla | Protección | Verificación |
| --- | --- | --- |
| Cliente desalineado | Cliente y rutas generados del mismo contrato | `pnpm codegen` y `git diff --exit-code` |
| Contrato incompatible | oasdiff contra el contrato de `main` desde que exista esa base | Revisar el paso de contrato del job `calidad` |
| Entrada inválida | DTO, UUID, paginación y tipo de contenido | Enviar entrada inválida y constatar 400 o 415 |
| Cuerpo supera 1 MiB | Límite de tamaño en Go y Nginx, con respuesta 413 en `application/problem+json` | Ejecutar `go test ./internal/httpapi -run TestLimiteCuerpo` desde `apps/api` y comprobar la respuesta 413 también por el puerto del frontend |
| Rol o propietario incorrecto | Roles del contrato y filtro de propietario | Enviar una escritura de lector o una consulta de otro usuario |
| Dos ediciones tienen la misma versión esperada | PostgreSQL comprueba la versión al actualizar la fila en la misma transacción | E2E concurrente con resultado 200 y 409. La mutación aislada debe dar 200 y 200 y fallar |
| Una escritura no llega a Auditoría | El evento se guarda en la misma transacción que la escritura y se envía en segundo plano a `POST /api/v1/events`, con timeout de 5 s, Bearer, `X-Request-Id` e `Idempotency-Key`. Se borra cuando Auditoría lo acepta | E2E con Auditoría simulada confirma los cuatro eventos con actor, plantilla y versión; `misma transaccion` en `TestReenvioDeEventosAAuditoria` |
| MS Auditoría caído o lento | La API sigue respondiendo; el evento queda en `eventos_pendientes` y se reintenta con espera creciente. Hay una entrega por usuario y hasta 128 a la vez | `TestAuditoriaCaidaNoBloqueaYReintentaSinPasarse` comprueba que no bloquea, que respeta las esperas y que el log no contiene el JWT |
| Un reintento idempotente duplica el evento | Reproducir una respuesta guardada no escribe nada, así que tampoco guarda otro evento | El E2E de idempotencia cuenta los eventos tras repetir y reiniciar |
| `net/http` repite por su cuenta un `POST` que lleva `Idempotency-Key` | La petición se arma sin `GetBody`, así que Go no puede repetirla | `TestNetHTTPNoRepiteElPost` |
| El cliente reintenta una escritura después de perder la respuesta | La clave y la respuesta viajan en la misma transacción que la escritura | E2E prueba creaciones concurrentes, conflicto por reutilización con otro cuerpo, reversión de la reserva fallida y reproducción tras reinicio |
| Reinicio de la API | Las versiones y los eventos pendientes residen en PostgreSQL | E2E reinicia el binario, consulta historial y versión actual, y entrega los eventos que quedaron (`caida y reinicio`) |
| PostgreSQL no disponible | Compose espera al healthcheck al arrancar y /readyz hace ping con timeout | Con PostgreSQL caído, /readyz responde 503 y /healthz sigue en 200 |
| Fallo de migración | Goose se ejecuta como contenedor previo y Compose exige código 0 | Inspeccionar el estado y los logs de migrate |
| JWT expirado o emitido para otra audiencia | Firma RS256 y claims validados | E2E verifica 401 en ambos casos |
| JWKS inaccesible sin clave válida en caché | Timeout de 5 s y respuesta 503 sin detalles internos | Arrancar sin proveedor y enviar JWT con kid válido |
| Escritura de navegador desde origen ajeno | Cookie SameSite=Lax y comprobación de origen para métodos de escritura | Prueba de middleware con cookie y origen cruzado |
| Intercambio de sesión desde otro origen o sin Bearer explícito | La ruta de sesión verifica el JWT, comprueba origen y emite cookie de host con HttpOnly, Secure y SameSite=Lax | Matriz de acceso, prueba de intercambio y E2E con JWT firmado |
| Fecha interpretada en zona incorrecta | PostgreSQL usa timestamptz y las respuestas se normalizan a UTC | Ejecutar el E2E con TZ=UTC y TZ=Pacific/Auckland |
| Exposición de credenciales en logs | Registro de campos fijos y patrones de ruta sin cuerpo, query ni credenciales | Prueba de middleware e inspección de stdout JSON |
| Swagger expuesto fuera de dev | Registro de ruta condicionado por API_ENV | Probar /api/docs con API_ENV=prod |

## Fallas entre servicios (Hito 3)

Flujo integrado con los 5 servicios: el usuario inicia sesión en **Usuarios y Roles**, **Reportes** lee el lote en **Gestor de Información** y pide la plantilla a **Plantillas** con el JWT del usuario y genera el PDF. Plantillas envía sus eventos a **Auditoría** en un solo sentido; sus proveedores en ejecución son el JWKS de Usuarios y Auditoría. Cada fila se verifica con `bash scripts/e2e-integracion.sh` contra [`e2e/testdata/integracion/flujo.golden.json`](../e2e/testdata/integracion/flujo.golden.json) (la clave del golden va entre paréntesis).

| Falla | Protección | Verificación |
| --- | --- | --- |
| Usuarios caído con el JWKS en caché | Plantillas valida localmente con las llaves vigentes (caché de 5 min); `/readyz` solo hace ping a su PostgreSQL | Usuarios detenido: lectura 200 y `/readyz` 200 (`falla_usuarios_detenido`) |
| Usuarios caído sin JWKS en caché | Timeout de 5 s en el cliente JWKS, 503 `application/problem+json` sin detalles, hasta 3 intentos con espera creciente, nueva descarga como máximo cada 5 s | Plantillas reiniciado con Usuarios detenido: 503 problem+json y `/readyz` 200 (`falla_usuarios_detenido`) |
| Usuarios con una falla transitoria (conexión rechazada, 502, 503 o 504) | La descarga del JWKS (GET) se intenta hasta 3 veces, con espera de 200 ms y 400 ms, dentro de un plazo total de 5 s; otros estados no se reintentan | `TestJWKSReintentaSoloFallasTransitorias` |
| Usuarios lento | Mismo timeout de 5 s; la falla queda en el log `llamada saliente fallida` con `falla=timeout` | `TestJWKSRotationAndAvailability` comprueba el timeout de 5 s y `TestRegistraTimeoutSinDetalles` el registro de la falla |
| Usuarios responde fuera de contrato (JWKS sin llaves RSA válidas, `kid` duplicado, cuerpo > 128 KiB) | El JWKS se rechaza completo y la petición recibe 503; nunca se acepta una llave débil | `internal/auth/jwks_test.go` y validación del JWKS real contra `contracts/externos/usuarios-roles.yaml` (`contrato.usuarios_jwks`) |
| Una petición cancelada por el consumidor deja la caché marcada como caída | La descarga compartida del JWKS no depende de la cancelación de quien la inicia (`context.WithoutCancel`) | `TestJWKSPeticionCanceladaNoBloqueaAOtros`; el E2E con Plantillas en pausa lo detectó |
| Usuario sin `plantillas:leer` pide un reporte | Reportes reenvía el JWT del usuario (no usa credenciales de servicio) y Plantillas responde 403 problem+json | Reportes responde problem+json coherente (`permisos`). Hoy G1 lo traduce a 502 «proveedor externo no disponible»: ver [integración del Hito 3](integracion-hito-3.md) |
| Plantillas caído | Reportes corta con su timeout de 5 s y responde 502 problem+json; no registra auditoría ni deja reportes a medias | Plantillas detenido: 502 en menos de 9 s, y tras levantarlo el reporte vuelve a 200 (`falla_plantillas_detenido`, `estado_final`) |
| Plantillas lento | Timeout de 5 s del cliente de Reportes y límite de 10 s del handler | Contenedor en pausa: 502 problem+json acotado (`falla_plantillas_lento`) |
| Plantillas responde fuera de contrato | Contrato publicado y validado en el E2E; oasdiff contra `hito-2` impide cambios incompatibles | `contrato.plantillas_obtener` y paso de contrato del job `calidad` |
| Reintento de escritura duplicada desde un consumidor | `Idempotency-Key` persistida en la misma transacción que la escritura | El reintento devuelve el mismo id y queda una sola plantilla (`idempotencia`). Sin la clave el E2E falla: `E2E_MUTACION=sin-idempotencia` |
| Traza perdida entre servicios | Se acepta y reenvía el `X-Request-Id` del llamador (`[A-Za-z0-9._-]{1,128}`, igual que Usuarios) y cada llamada saliente se registra con `servicio_destino`, `ruta`, `estado` y `duracion_ms` | El mismo ID aparece en Reportes, Plantillas y Usuarios (`trazabilidad`) |
| Auditoría caída durante una escritura | La escritura no espera ni se revierte; su evento queda guardado y se reenvía solo (esperas de 1, 2, 4, 8 y 16 s) o con la próxima petición del usuario | Auditoría detenida: la actualización responde 200 en menos de 9 s y, al levantarla, el evento llega una sola vez (`falla_auditoria_detenida`, `estado_final`) |
| Auditoría registra el evento, pero se pierde la respuesta | El evento queda `incierto`: antes de reenviar se consulta a Auditoría y, si ya lo tiene, no se envía otra vez | `TestRespuestaPerdidaConsultaAntesDeReenviar` y `respuesta perdida` en el E2E |
| El proceso muere a medio envío o hay dos réplicas | Cada envío reserva su evento en PostgreSQL por un plazo; al vencer, otro proceso lo retoma como incierto | `TestReservaDeEventos` |
| Evento de auditoría duplicado por un reintento | La respuesta idempotente se reproduce sin volver a emitir el evento | Tras el reintento con la misma `Idempotency-Key`, Auditoría tiene un solo `plantilla.creada` (`auditoria`) |
| Imagen de un proveedor inaccesible | Versiones fijadas en `compose.integracion.yaml`; el script avisa el bloqueo y lo registra en la evidencia | `reportes-migrate`, `gestor-de-info-*` y `auditoria-*` hoy dan 403: `*_ORIGEN` en `coverage/e2e-integracion.json` |
