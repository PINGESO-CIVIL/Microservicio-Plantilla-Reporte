// Package auditoria entrega los eventos de Plantillas al microservicio de Auditoría.
//
// Plantillas de Reporte es sólo productor (DAS §2): no guarda auditoría propia
// y un fallo de Auditoría nunca revierte ni bloquea una operación de negocio.
// Cada evento se guarda en la transacción de la escritura que lo origina y se
// borra cuando Auditoría lo acepta; mientras tanto queda pendiente y se reenvía.
//
// Los tipos y las peticiones (contrato.gen.go) se generan desde el contrato de
// Auditoría con `pnpm codegen`.
package auditoria

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/saliente"
)

const (
	// Service y Source identifican a este microservicio en Auditoría.
	Service = "plantilla-reporte"
	Source  = "plantillas-service"

	maxRespuesta = 1 << 20
)

// Event es el cuerpo de POST /api/v1/events. Metadata debe ser pequeña:
// sólo identificadores, nunca el contenido de la plantilla.
type Event = LegacyEventRequest

// NewEvent arma un evento con la hora actual y el X-Request-Id de la petición que lo origina.
func NewEvent(ctx context.Context, level LogLevel, eventType, message string, metadata map[string]any) Event {
	return Event{
		Timestamp: time.Now().UTC().Format(time.RFC3339), Level: level, Service: Service, EventType: eventType,
		Message: message, RequestID: api.RequestID(ctx), Source: Source, Metadata: metadata,
	}
}

type Client struct {
	url     string
	timeout time.Duration
	http    *http.Client
	almacen Almacen
	log     *slog.Logger
	// esperas es la pausa previa a cada reintento. Al agotarse, el evento sigue guardado
	// y sale con la próxima petición del mismo usuario.
	esperas []time.Duration

	mu      sync.Mutex
	activos map[string]*entrega
	cerrado chan struct{}
	wg      sync.WaitGroup
}

// NewClient apunta a la URL base de Auditoría (AUDITORIA_URL) con un timeout explícito por llamada.
func NewClient(baseURL string, timeout time.Duration, almacen Almacen, log *slog.Logger) *Client {
	return &Client{
		url:     baseURL,
		timeout: timeout,
		http: &http.Client{
			Timeout: timeout,
			// Cada llamada queda registrada (destino, ruta, estado, duración).
			Transport: &saliente.Transport{Destino: "auditoria", Log: log.With("servicio", "plantillas-reporte")},
			// Un redirect reenviaría el Bearer a otro destino.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		almacen: almacen,
		log:     log.With("servicio", "plantillas-reporte", "componente", "auditoria"),
		esperas: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second},
		activos: make(map[string]*entrega),
		cerrado: make(chan struct{}),
	}
}

// enviar hace un intento. El segundo valor indica si conviene reintentar en unos segundos.
func (c *Client) enviar(p Pendiente, token string) (Resultado, bool) {
	log := c.log.With("event_type", p.Evento.EventType, "request_id", p.Evento.RequestID)
	if p.Incierto {
		// Auditoría no descarta duplicados: antes de reenviar se le pregunta si ya lo tiene.
		registrado, err := c.registrado(p.Evento, token)
		if err != nil {
			log.Warn("no se pudo confirmar si Auditoría ya tiene el evento", "motivo", err.Error())
			return SinRespuesta, !errors.Is(err, errConsultaRechazada)
		}
		if registrado {
			return Entregado, false
		}
	}
	ctx, cancel := context.WithTimeout(api.WithRequestID(context.Background(), p.Evento.RequestID), c.timeout)
	defer cancel()
	req, err := NewIngestEventLegacyRequest(ctx, c.url, p.Evento)
	if err != nil {
		log.Error("el evento o AUDITORIA_URL no permiten crear la petición")
		return Rechazado, false
	}
	req.Header.Set("Idempotency-Key", p.ID)
	// Con esa cabecera net/http repetiría el POST por su cuenta si se corta la conexión.
	// Sin GetBody no puede hacerlo, y el reenvío queda sólo en manos de este paquete.
	req.GetBody = nil
	res, err := c.hacer(req, token)
	if err != nil {
		var red *net.OpError
		if errors.As(err, &red) && red.Op == "dial" {
			log.Warn("no se pudo enviar el evento a Auditoría: no hay conexión")
			return NoEnviado, true
		}
		log.Warn("no se pudo enviar el evento a Auditoría: se cortó sin respuesta")
		return SinRespuesta, true
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxRespuesta))
	switch status := res.StatusCode; {
	case status >= 200 && status <= 299:
		return Entregado, false
	case status == http.StatusInternalServerError:
		// Auditoría responde 500 cuando no pudo guardarlo.
		log.Warn("Auditoría no pudo registrar el evento", "estado", status)
		return NoEnviado, true
	case status > 500:
		log.Warn("Auditoría no está disponible", "estado", status)
		return SinRespuesta, true
	case status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge || status == http.StatusUnprocessableEntity:
		log.Error("Auditoría rechazó el evento: no se reintenta", "estado", status)
		return Rechazado, false
	default:
		// 401 o 403: falta permiso o el JWT venció. El evento espera otra petición del usuario.
		log.Warn("Auditoría no aceptó el evento", "estado", status)
		return NoEnviado, status == http.StatusTooManyRequests
	}
}

var errConsultaRechazada = errors.New("Auditoría no permitió consultar sus eventos")

// registrado busca en Auditoría un evento igual: misma petición, tipo, hora, plantilla y versión.
func (c *Client) registrado(e Event, token string) (bool, error) {
	ctx, cancel := context.WithTimeout(api.WithRequestID(context.Background(), e.RequestID), c.timeout)
	defer cancel()
	params := ListEventsLegacyParams{Service: e.Service, EventType: e.EventType, RequestID: e.RequestID, Limit: 100}
	for {
		req, err := NewListEventsLegacyRequest(ctx, c.url, params)
		if err != nil {
			return false, err
		}
		page, err := c.consultar(req, token)
		if err != nil {
			return false, err
		}
		for _, item := range page.Data {
			if mismoInstante(item.Timestamp, e.Timestamp) && iguales(item.Metadata, e.Metadata) {
				return true, nil
			}
		}
		if page.Pagination.NextCursor == nil || *page.Pagination.NextCursor == "" {
			return false, nil
		}
		params.Cursor = *page.Pagination.NextCursor
	}
}

func (c *Client) consultar(req *http.Request, token string) (page LegacyEventListResponse, err error) {
	res, err := c.hacer(req, token)
	if err != nil {
		return page, errors.New("sin respuesta")
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 && res.StatusCode <= 499 {
		return page, errConsultaRechazada
	}
	if res.StatusCode != http.StatusOK {
		return page, errors.New("respuesta inesperada")
	}
	if json.NewDecoder(io.LimitReader(res.Body, maxRespuesta)).Decode(&page) != nil {
		return page, errors.New("respuesta ilegible")
	}
	return page, nil
}

func (c *Client) hacer(req *http.Request, token string) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+token)
	if id := api.RequestID(req.Context()); id != "" {
		req.Header.Set(api.RequestIDHeader, id)
	}
	return c.http.Do(req)
}

func mismoInstante(a, b string) bool {
	x, errX := time.Parse(time.RFC3339, a)
	y, errY := time.Parse(time.RFC3339, b)
	return errX == nil && errY == nil && x.Equal(y)
}

// iguales compara los metadatos por su forma JSON: un entero propio y el número recibido coinciden.
func iguales(a, b map[string]any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}
