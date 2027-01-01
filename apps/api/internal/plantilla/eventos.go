package plantilla

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
	q "github.com/example/microservicio-plantilla-reporte/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var _ auditoria.Almacen = (*PostgresRepository)(nil)

func guardarEvento(ctx context.Context, queries *q.Queries, actor pgtype.UUID, e auditoria.Event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return queries.GuardarEvento(ctx, q.GuardarEventoParams{ID: uuid(api.NewUUID()), ActorID: actor, Evento: data})
}

func (r *PostgresRepository) GuardarEvento(ctx context.Context, actor string, e auditoria.Event) error {
	return guardarEvento(ctx, r.query, uuid(actor), e)
}

func (r *PostgresRepository) TomarEvento(ctx context.Context, actor string, reserva time.Duration) (*auditoria.Pendiente, error) {
	row, err := r.query.TomarEvento(ctx, q.TomarEventoParams{ActorID: uuid(actor), ReservaSegundos: reserva.Seconds()})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &auditoria.Pendiente{ID: row.ID.String(), Incierto: row.Incierto}
	return p, json.Unmarshal(row.Evento, &p.Evento)
}

func (r *PostgresRepository) CerrarEvento(ctx context.Context, id string, resultado auditoria.Resultado) error {
	if resultado == auditoria.Entregado {
		return r.query.BorrarEvento(ctx, uuid(id))
	}
	estado := "pendiente"
	if resultado == auditoria.Rechazado {
		estado = "rechazado"
	}
	return r.query.LiberarEvento(ctx, q.LiberarEventoParams{
		ID: uuid(id), Estado: estado, Incierto: resultado == auditoria.SinRespuesta,
	})
}
