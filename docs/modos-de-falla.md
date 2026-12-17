# Modos de falla

| Falla | Protección | Verificación |
| --- | --- | --- |
| Cliente desalineado | Cliente y rutas generados del mismo contrato | `pnpm codegen` y `git diff --exit-code` |
| Contrato incompatible | oasdiff contra el contrato de `main` desde que exista esa base | Revisar el paso de contrato del job `calidad` |
| Entrada inválida | DTO, UUID, paginación y tipo de contenido | Enviar entrada inválida y constatar 400 o 415 |
| Cuerpo supera 1 MiB | Límite de tamaño en Go y Nginx, con respuesta 413 en `application/problem+json` | Ejecutar `go test ./internal/httpapi -run TestLimiteCuerpo` desde `apps/api` y comprobar la respuesta 413 también por el puerto del frontend |
| Rol o propietario incorrecto | Roles del contrato y filtro de propietario | Enviar una escritura de lector o una consulta de otro usuario |
| Dos ediciones tienen la misma versión esperada | PostgreSQL comprueba la versión al actualizar la fila en la misma transacción | E2E concurrente con resultado 200 y 409. La mutación aislada debe dar 200 y 200 y fallar |
| Una escritura no llega a Auditoría | Tras confirmar la escritura, el Service envía el evento a `POST /api/v1/events` en segundo plano, con timeout de 5 s, Bearer y `X-Request-Id`. Un fallo se registra en logs y no revierte la escritura | E2E con Auditoría simulada confirma los cuatro eventos con actor, plantilla y versión |
| MS Auditoría caído o lento | Envío asíncrono con timeout acotado y tope de 128 envíos pendientes; la API de plantillas sigue respondiendo | `cliente_test.go` comprueba que `Registrar` no bloquea y que el log no contiene el token |
| Un reintento idempotente duplica el evento | La reproducción de una respuesta guardada no emite evento | `TestReproduccionIdempotenteNoDuplicaEvento` y el E2E de idempotencia |
| El cliente reintenta una escritura después de perder la respuesta | La clave y la respuesta viajan en la misma transacción que la escritura | E2E prueba creaciones concurrentes, conflicto por reutilización con otro cuerpo, reversión de la reserva fallida y reproducción tras reinicio |
| Reinicio de la API | Las versiones residen en PostgreSQL; los eventos pendientes se envían al apagar (hasta el timeout) | E2E reinicia el binario y consulta historial y versión actual |
| PostgreSQL no disponible | Compose espera al healthcheck al arrancar y /readyz hace ping con timeout | Con PostgreSQL caído, /readyz responde 503 y /healthz sigue en 200 |
| Fallo de migración | Goose se ejecuta como contenedor previo y Compose exige código 0 | Inspeccionar el estado y los logs de migrate |
| JWT expirado o emitido para otra audiencia | Firma RS256 y claims validados | E2E verifica 401 en ambos casos |
| JWKS inaccesible sin clave válida en caché | Timeout de 5 s y respuesta 503 sin detalles internos | Arrancar sin proveedor y enviar JWT con kid válido |
| Escritura de navegador desde origen ajeno | Cookie SameSite=Lax y comprobación de origen para métodos de escritura | Prueba de middleware con cookie y origen cruzado |
| Intercambio de sesión desde otro origen o sin Bearer explícito | La ruta de sesión verifica el JWT, comprueba origen y emite cookie de host con HttpOnly, Secure y SameSite=Lax | Matriz de acceso, prueba de intercambio y E2E con JWT firmado |
| Fecha interpretada en zona incorrecta | PostgreSQL usa timestamptz y las respuestas se normalizan a UTC | Ejecutar el E2E con TZ=UTC y TZ=Pacific/Auckland |
| Exposición de credenciales en logs | Registro de campos fijos y patrones de ruta sin cuerpo, query ni credenciales | Prueba de middleware e inspección de stdout JSON |
| Swagger expuesto fuera de dev | Registro de ruta condicionado por API_ENV | Probar /api/docs con API_ENV=prod |
