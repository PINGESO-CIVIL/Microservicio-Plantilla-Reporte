# Modos de falla

| Falla | Protección | Verificación |
| --- | --- | --- |
| Cliente desalineado | Cliente y rutas generados del mismo contrato | `pnpm codegen` y `git diff --exit-code` |
| Contrato incompatible | oasdiff contra el contrato de `main` desde que exista esa base | Revisar el paso de contrato del job `calidad` |
| Entrada inválida | DTO, UUID, paginación y tipo de contenido | Enviar entrada inválida y constatar 400 o 415 |
| Cuerpo supera 1 MiB | Límite de tamaño en Go y Nginx, con respuesta 413 en `application/problem+json` | Ejecutar `go test ./internal/httpapi -run TestLimiteCuerpo` desde `apps/api` y comprobar la respuesta 413 también por el puerto del frontend |
| Rol o propietario incorrecto | Roles del contrato y filtro de propietario | Enviar una escritura de lector o una consulta de otro usuario |
| Edición con versión obsoleta | Comparación y actualización bajo el mismo bloqueo del mock | Enviar dos PUT con igual versión esperada |
| Reinicio del mock | Estado simulado recupera datos iniciales | Reiniciar después de una creación |
| PostgreSQL no disponible al arrancar | Compose espera el healthcheck antes de migrate | `docker compose ps -a` |
| Swagger expuesto fuera de dev | Registro de ruta condicionado por API_ENV | Probar /api/docs con API_ENV=prod |
