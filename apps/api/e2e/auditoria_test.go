package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
)

type auditEvent struct {
	Timestamp string         `json:"timestamp"`
	Level     string         `json:"level"`
	Service   string         `json:"service"`
	EventType string         `json:"event_type"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id"`
	Source    string         `json:"source"`
	Metadata  map[string]any `json:"metadata"`
}

// fakeAuditoria hace de MS Auditoría: recibe POST /api/v1/events, valida el
// contrato que Plantillas debe cumplir y guarda los eventos para los asserts.
type fakeAuditoria struct {
	url    string
	mu     sync.Mutex
	events []string
}

func newAuditoria(t *testing.T) *fakeAuditoria {
	t.Helper()
	f := &fakeAuditoria{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/events" {
			http.NotFound(w, r)
			return
		}
		var e auditEvent
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Errorf("evento no es JSON válido: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("el evento no reenvió Authorization: Bearer")
		}
		if !api.UUIDPattern.MatchString(r.Header.Get(api.RequestIDHeader)) || e.RequestID != r.Header.Get(api.RequestIDHeader) {
			t.Error("el evento no reenvió X-Request-Id o no coincide con request_id")
		}
		if _, err := time.Parse(time.RFC3339, e.Timestamp); err != nil {
			t.Errorf("timestamp inválido: %q", e.Timestamp)
		}
		actor, _ := e.Metadata["actor_id"].(string)
		plantilla, _ := e.Metadata["plantilla_id"].(string)
		version, _ := e.Metadata["version"].(float64)
		if e.Service != "plantilla-reporte" || e.Source != "plantillas-service" || e.Message == "" ||
			(e.Level != "info" && e.Level != "warn") || !api.UUIDPattern.MatchString(actor) ||
			!api.UUIDPattern.MatchString(plantilla) || len(e.Metadata) != 3 {
			t.Errorf("evento fuera del contrato acordado: %+v", e)
		}
		f.mu.Lock()
		f.events = append(f.events, fmt.Sprintf("%s:%s:%d", e.EventType, actor, int(version)))
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeAuditoria) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := slices.Clone(f.events)
	slices.Sort(out)
	return out
}

// wait espera los eventos asíncronos y los devuelve ordenados como "tipo:actor:versión".
func (f *fakeAuditoria) wait(t *testing.T, n int) []string {
	t.Helper()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(25 * time.Millisecond) {
		if len(f.snapshot()) >= n {
			break
		}
	}
	got := f.snapshot()
	if len(got) != n {
		t.Fatalf("eventos recibidos en Auditoría = %v, esperados %d", got, n)
	}
	return got
}
