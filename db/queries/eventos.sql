-- name: GuardarEvento :exec
INSERT INTO eventos_pendientes (id, actor_id, evento)
VALUES (sqlc.arg(id), sqlc.arg(actor_id), sqlc.arg(evento));

-- name: TomarEvento :one
-- Reserva el evento pendiente más antiguo del actor. Lo marca incierto antes de enviarlo: si el
-- proceso muere a medio envío, el siguiente intento sabe que debe consultar a Auditoría.
UPDATE eventos_pendientes e
SET incierto = true, intentos = e.intentos + 1,
    reservado_hasta = now() + make_interval(secs => sqlc.arg(reserva_segundos)::float8)
FROM (
    SELECT p.id, p.incierto FROM eventos_pendientes p
    WHERE p.actor_id = sqlc.arg(actor_id) AND p.estado = 'pendiente'
      AND (p.reservado_hasta IS NULL OR p.reservado_hasta < now())
    ORDER BY p.created_at, p.id LIMIT 1 FOR UPDATE SKIP LOCKED
) previo
WHERE e.id = previo.id
RETURNING e.id, e.evento, previo.incierto;

-- name: BorrarEvento :exec
DELETE FROM eventos_pendientes WHERE id = sqlc.arg(id);

-- name: LiberarEvento :exec
UPDATE eventos_pendientes SET estado = sqlc.arg(estado), incierto = sqlc.arg(incierto), reservado_hasta = NULL
WHERE id = sqlc.arg(id);
