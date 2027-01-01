-- +goose Up
-- Eventos que MS Auditoría todavía no confirma. Se guardan en la misma transacción que la
-- escritura que los origina y se borran cuando Auditoría los acepta: aquí no queda historial.
-- El JWT del usuario nunca se guarda.
CREATE TABLE eventos_pendientes (
    id uuid PRIMARY KEY, -- también es la Idempotency-Key de todos sus envíos
    actor_id uuid NOT NULL,
    evento jsonb NOT NULL CHECK (jsonb_typeof(evento) = 'object'),
    estado text NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'rechazado')),
    incierto boolean NOT NULL DEFAULT false, -- un envío quedó sin respuesta: pudo haber llegado
    intentos integer NOT NULL DEFAULT 0,
    reservado_hasta timestamptz, -- evita que dos procesos envíen el mismo evento
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX eventos_pendientes_actor ON eventos_pendientes (actor_id, created_at, id) WHERE estado = 'pendiente';

-- +goose Down
DROP TABLE eventos_pendientes;
