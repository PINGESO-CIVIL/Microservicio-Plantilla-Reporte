-- +goose Up
-- La auditoría vive en el microservicio de Auditoría (POST /api/v1/events).
-- Plantillas ya no guarda eventos propios.
DROP TABLE auditoria_plantillas;

-- +goose Down
CREATE TABLE auditoria_plantillas (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    plantilla_id uuid NOT NULL REFERENCES plantillas (id),
    actor_id uuid NOT NULL,
    accion text NOT NULL CHECK (accion IN ('crear', 'actualizar', 'eliminar')),
    version integer NOT NULL,
    ocurrido_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auditoria_plantillas_objeto ON auditoria_plantillas (plantilla_id, id);
