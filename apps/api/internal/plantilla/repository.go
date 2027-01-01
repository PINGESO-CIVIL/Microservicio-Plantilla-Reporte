package plantilla

import (
	"context"
	"errors"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
)

type CreateRequest = api.CreateRequest
type UpdateRequest = api.UpdateRequest
type Response = api.Response
type VersionResponse = api.VersionResponse

var ErrNotFound = errors.New("plantilla no encontrada")
var ErrConflict = errors.New("versión esperada no coincide")
var ErrValidation = errors.New("entrada inválida")
var ErrIdempotencyConflict = errors.New("clave de idempotencia asociada a otra petición")

// Evento arma el aviso para Auditoría cuando ya se conocen la plantilla y su versión.
type Evento func(plantillaID string, version int) auditoria.Event

// Repository guarda el Evento en la misma transacción que la escritura que lo origina.
// Reproducir una respuesta idempotente no escribe nada, así que tampoco guarda otro evento.
type Repository interface {
	Create(context.Context, string, CreateRequest, string, Evento) (Response, error)
	List(context.Context, string, bool, int, int) ([]Response, int64, error)
	Get(context.Context, string, bool, string) (Response, error)
	Update(context.Context, string, bool, string, UpdateRequest, string, Evento) (Response, error)
	// Delete informa en su Evento la versión vigente al momento de la baja lógica.
	Delete(context.Context, string, bool, string, Evento) error
	Versions(context.Context, string, bool, string, int, int) ([]VersionResponse, int64, error)
	Version(context.Context, string, bool, string, int) (VersionResponse, error)
	// GuardarEvento deja pendiente un evento que no acompaña a ninguna escritura.
	GuardarEvento(ctx context.Context, actor string, e auditoria.Event) error
}
