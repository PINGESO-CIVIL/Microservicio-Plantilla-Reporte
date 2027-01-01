// Package auditoria envía eventos al microservicio de Auditoría.
//
// Plantillas de Reporte es sólo productor (DAS §2): no guarda auditoría propia
// y un fallo de Auditoría nunca revierte ni bloquea una operación de negocio.
package auditoria

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auth"
	"github.com/example/microservicio-plantilla-reporte/internal/saliente"
)

const (
	// Service y Source identifican a este microservicio en Auditoría.
	Service = "plantilla-reporte"
	Source  = "plantillas-service"

	eventsPath = "/api/v1/events"
	// maxPending acota los envíos simultáneos: si Auditoría se cae, no se acumulan goroutines sin límite.
	maxPending = 128
)

// Event es el cuerpo de POST /api/v1/events. Metadata debe ser pequeña:
// sólo identificadores, nunca el contenido de la plantilla.
type Event struct {
	Timestamp string         `json:"timestamp"`
	Level     string         `json:"level"`
	Service   string         `json:"service"`
	EventType string         `json:"event_type"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id,omitempty"`
	Source    string         `json:"source"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type Client struct {
	endpoint string
	timeout  time.Duration
	http     *http.Client
	log      *slog.Logger
	slots    chan struct{}
	wg       sync.WaitGroup
	now      func() time.Time
}

// NewClient apunta a la URL base de Auditoría (AUDITORIA_URL) con un timeout explícito por envío.
func NewClient(baseURL string, timeout time.Duration, log *slog.Logger) *Client {
	return &Client{
		endpoint: strings.TrimRight(baseURL, "/") + eventsPath,
		timeout:  timeout,
		http: &http.Client{
			Timeout: timeout,
			// Cada envío queda registrado como llamada saliente (destino, ruta, estado, duración).
			Transport: &saliente.Transport{Destino: "auditoria", Log: log.With("servicio", "plantillas-reporte")},
			// Un redirect reenviaría el Bearer a otro destino.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		log:   log.With("componente", "auditoria"),
		slots: make(chan struct{}, maxPending),
		now:   time.Now,
	}
}

// Registrar encola el evento y retorna de inmediato. Reenvía el Bearer y el
// X-Request-Id de la petición que lo originó, tomados de ctx. Los fallos sólo se registran en logs.
func (c *Client) Registrar(ctx context.Context, e Event) {
	if e.Timestamp == "" {
		e.Timestamp = c.now().UTC().Format(time.RFC3339)
	}
	if e.Level == "" {
		e.Level = "info"
	}
	if e.Service == "" {
		e.Service = Service
	}
	if e.Source == "" {
		e.Source = Source
	}
	if e.RequestID == "" {
		e.RequestID = api.RequestID(ctx)
	}
	token := auth.Token(ctx)
	select {
	case c.slots <- struct{}{}:
	default:
		c.log.Warn("evento de auditoría descartado: demasiados envíos pendientes",
			"event_type", e.EventType, "request_id", e.RequestID)
		return
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer func() { <-c.slots }()
		c.send(e, token)
	}()
}

func (c *Client) send(e Event, token string) {
	body, err := json.Marshal(e)
	if err != nil {
		c.log.Error("evento de auditoría no serializable", "event_type", e.EventType, "request_id", e.RequestID)
		return
	}
	// El contexto de la petición original ya terminó: el envío tiene su propio plazo.
	ctx, cancel := context.WithTimeout(api.WithRequestID(context.Background(), e.RequestID), c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		c.log.Error("AUDITORIA_URL no permite crear la petición", "event_type", e.EventType)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	// Identifica el evento ante el receptor. No se reintenta: el contrato de Auditoría
	// todavía no declara que deduplique por esta clave.
	req.Header.Set("Idempotency-Key", api.NewUUID())
	// Con esa cabecera net/http repetiría el POST por su cuenta si se corta la conexión.
	// Sin GetBody no puede hacerlo.
	req.GetBody = nil
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if e.RequestID != "" {
		req.Header.Set(api.RequestIDHeader, e.RequestID)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.log.Warn("no se pudo enviar el evento a Auditoría", "event_type", e.EventType, "request_id", e.RequestID)
		return
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		c.log.Warn("Auditoría rechazó el evento", "event_type", e.EventType, "request_id", e.RequestID, "estado", res.StatusCode)
	}
}

// Close espera los envíos en curso (cada uno acotado por el timeout) o hasta que ctx expire.
func (c *Client) Close(ctx context.Context) error {
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
