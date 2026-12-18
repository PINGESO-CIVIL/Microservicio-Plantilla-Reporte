// Package saliente registra las llamadas HTTP que Plantillas hace a otros servicios.
package saliente

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
)

// Transport envuelve un http.RoundTripper y deja una línea JSON por llamada saliente con
// request_id, servicio_destino, metodo, ruta, estado y duracion_ms. Nunca registra la query,
// las cabeceras ni los cuerpos. Una llamada sin respuesta queda con estado 0 y el tipo de falla.
type Transport struct {
	Base    http.RoundTripper
	Destino string
	Log     *slog.Logger
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	start := time.Now()
	res, err := base.RoundTrip(req)
	status := 0
	if res != nil {
		status = res.StatusCode
	}
	attrs := []any{
		"request_id", api.RequestID(req.Context()), "servicio_destino", t.Destino,
		"metodo", req.Method, "ruta", req.URL.Path, "estado", status,
		"duracion_ms", time.Since(start).Milliseconds(),
	}
	if t.Log != nil {
		if err != nil {
			t.Log.Warn("llamada saliente fallida", append(attrs, "falla", classifyRequest(req, err))...)
		} else {
			t.Log.Info("llamada saliente", attrs...)
		}
	}
	return res, err
}

// classifyRequest prioriza el plazo y el contexto de la petición sobre el error del transporte.
// Cuando vence el Timeout del http.Client, el transporte devuelve «request canceled» (un error
// genérico) y el contexto puede no estar cancelado todavía: el cliente cierra antes req.Cancel.
// Por eso un plazo ya vencido cuenta como timeout aunque el contexto aún no lo refleje.
func classifyRequest(req *http.Request, err error) string {
	if deadline, ok := req.Context().Deadline(); ok && !time.Now().Before(deadline) {
		return "timeout"
	}
	switch ctxErr := req.Context().Err(); {
	case errors.Is(ctxErr, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(ctxErr, context.Canceled):
		return "cancelada"
	}
	return Classify(err)
}

// Classify reduce el error de transporte a una categoría sin detalles internos.
func Classify(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelada"
	default:
		return "conexion"
	}
}
