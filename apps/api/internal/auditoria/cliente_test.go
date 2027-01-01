package auditoria

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auth"
)

type received struct {
	method, path, authorization, requestID, contentType, idempotencyKey string
	event                                                               Event
}

func TestRegistrarEnviaEventoConBearerYRequestID(t *testing.T) {
	got := make(chan received, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e Event
		_ = json.NewDecoder(r.Body).Decode(&e)
		got <- received{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get(api.RequestIDHeader),
			r.Header.Get("Content-Type"), r.Header.Get("Idempotency-Key"), e}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	var logs bytes.Buffer
	c := NewClient(srv.URL+"/", 2*time.Second, slog.New(slog.NewJSONHandler(&logs, nil)))
	c.now = func() time.Time { return time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC) }
	requestID := api.NewUUID()
	ctx := auth.WithToken(api.WithRequestID(context.Background(), requestID), "jwt-de-prueba")
	c.Registrar(ctx, Event{EventType: "plantilla.actualizada", Message: "m", Metadata: map[string]any{"plantilla_id": "p", "version": 3}})
	if err := c.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := <-got
	if r.method != "POST" || r.path != "/api/v1/events" || r.contentType != "application/json" {
		t.Fatalf("petición incorrecta: %+v", r)
	}
	if r.authorization != "Bearer jwt-de-prueba" || r.requestID != requestID {
		t.Fatalf("no se reenviaron credenciales o request id: %+v", r)
	}
	if !api.UUIDPattern.MatchString(r.idempotencyKey) {
		t.Fatalf("falta Idempotency-Key: %q", r.idempotencyKey)
	}
	var line map[string]any
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("log saliente ilegible: %v (%s)", err, logs.String())
	}
	if line["request_id"] != requestID || line["servicio_destino"] != "auditoria" ||
		line["ruta"] != "/api/v1/events" || line["estado"] != float64(201) || line["duracion_ms"] == nil {
		t.Fatalf("log saliente incompleto: %v", line)
	}
	e := r.event
	if e.Timestamp != "2026-12-13T18:00:00Z" || e.Level != "info" || e.Service != "plantilla-reporte" ||
		e.Source != "plantillas-service" || e.RequestID != requestID || e.EventType != "plantilla.actualizada" {
		t.Fatalf("evento incorrecto: %+v", e)
	}
}

func TestRegistrarNoBloqueaNiFallaSiAuditoriaNoResponde(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	var logs bytes.Buffer
	c := NewClient(srv.URL, 100*time.Millisecond, slog.New(slog.NewJSONHandler(&logs, nil)))
	start := time.Now()
	c.Registrar(auth.WithToken(context.Background(), "secreto-jwt"), Event{EventType: "plantilla.creada"})
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("Registrar bloqueó al llamador")
	}
	if err := c.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("no se pudo enviar el evento")) {
		t.Fatalf("falta el log del fallo: %s", logs.String())
	}
	if bytes.Contains(logs.Bytes(), []byte("secreto-jwt")) {
		t.Fatal("el log filtró el token")
	}
}

// net/http repite un POST con Idempotency-Key si se corta una conexión reutilizada. Auditoría
// no descarta duplicados, así que ese reintento oculto crearía un segundo evento.
func TestNetHTTPNoRepiteElPost(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if posts.Add(1) == 1 {
			w.WriteHeader(http.StatusAccepted) // deja abierta la conexión que usará el segundo evento
			return
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		if tcp, ok := conn.(interface{ SetLinger(int) error }); ok {
			_ = tcp.SetLinger(0) // corta con RST, como un proceso que muere
		}
		_ = conn.Close()
	}))
	defer srv.Close()
	c := NewClient(srv.URL, 2*time.Second, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	for range 2 {
		c.Registrar(context.Background(), Event{EventType: "plantilla.creada"})
		c.wg.Wait()
	}
	if n := posts.Load(); n != 2 {
		t.Fatalf("envíos = %d, esperado uno por evento", n)
	}
}
