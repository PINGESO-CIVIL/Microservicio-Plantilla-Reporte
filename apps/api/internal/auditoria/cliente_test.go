package auditoria

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auth"
)

const actor = "11111111-1111-4111-8111-111111111111"

// memoria imita a PostgresRepository: reserva, marca incierto antes de enviar y borra al entregar.
type memoria struct {
	mu     sync.Mutex
	filas  []*fila
	tomado int
}

type fila struct {
	Pendiente
	actor                string
	reservada, rechazada bool
}

func (m *memoria) guardar(actor, id, tipo string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := NewEvent(api.WithRequestID(context.Background(), "traza-"+id), LogLevelInfo, tipo, "m",
		map[string]any{"plantilla_id": "p", "version": 3, "actor_id": actor})
	m.filas = append(m.filas, &fila{Pendiente: Pendiente{ID: id, Evento: e}, actor: actor})
}

func (m *memoria) TomarEvento(_ context.Context, actor string, _ time.Duration) (*Pendiente, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tomado++
	for _, f := range m.filas {
		if f.actor == actor && !f.reservada && !f.rechazada {
			p := f.Pendiente
			f.reservada, f.Incierto = true, true
			return &p, nil
		}
	}
	return nil, nil
}

func (m *memoria) CerrarEvento(_ context.Context, id string, r Resultado) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.filas, func(f *fila) bool { return f.ID == id })
	if r == Entregado {
		m.filas = slices.Delete(m.filas, i, i+1)
		return nil
	}
	f := m.filas[i]
	f.reservada, f.Incierto, f.rechazada = false, r == SinRespuesta, r == Rechazado
	return nil
}

func (m *memoria) estado() (pendientes, inciertos, rechazados int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.filas {
		switch {
		case f.rechazada:
			rechazados++
		case f.Incierto:
			inciertos++
			pendientes++
		default:
			pendientes++
		}
	}
	return
}

// servicio hace de MS Auditoría: no descarta duplicados, igual que el real.
type servicio struct {
	*httptest.Server
	mu       sync.Mutex
	claves   []string
	eventos  []Event
	posts    int
	gets     int
	responde func(w http.ResponseWriter, post int) bool // false: ya respondió (o cortó) la conexión
	consulta int                                        // estado de GET; 0 = 200 con lo registrado
}

func nuevoServicio(t *testing.T) *servicio {
	t.Helper()
	s := &servicio{responde: func(http.ResponseWriter, int) bool { return true }}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer jwt-de-prueba" || r.URL.Path != "/api/v1/events" {
			t.Errorf("petición inesperada: %s %s", r.Method, r.URL.Path)
		}
		if r.Method == http.MethodGet {
			s.gets++
			if s.consulta != 0 {
				w.WriteHeader(s.consulta)
				return
			}
			page := LegacyEventListResponse{Data: []LegacyEvent{}}
			for _, e := range s.eventos {
				if e.RequestID == r.URL.Query().Get("request_id") && e.EventType == r.URL.Query().Get("event_type") &&
					e.Service == r.URL.Query().Get("service") {
					page.Data = append(page.Data, LegacyEvent{Timestamp: e.Timestamp, EventType: e.EventType, Metadata: e.Metadata})
				}
			}
			_ = json.NewEncoder(w).Encode(page)
			return
		}
		var e Event
		if json.NewDecoder(r.Body).Decode(&e) != nil || r.Header.Get(api.RequestIDHeader) != e.RequestID ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("evento inválido: %+v", e)
		}
		s.posts++
		s.claves = append(s.claves, r.Header.Get("Idempotency-Key"))
		if s.responde(w, s.posts) {
			s.eventos = append(s.eventos, e)
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// recibido lee lo registrado cuando el servicio ya respondió todo.
func (s *servicio) recibido() (claves []string, eventos []Event, posts, gets int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.claves), slices.Clone(s.eventos), s.posts, s.gets
}

func cortar(t *testing.T, w http.ResponseWriter) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	_ = conn.Close()
}

func cliente(url string, m *memoria, logs *bytes.Buffer, esperas ...time.Duration) *Client {
	c := NewClient(url, time.Second, m, slog.New(slog.NewJSONHandler(logs, nil)))
	c.esperas = esperas
	return c
}

func conJWT() context.Context { return auth.WithToken(context.Background(), "jwt-de-prueba") }

// terminar espera a que la entrega acabe por sí sola, sin interrumpir sus esperas.
func terminar(t *testing.T, c *Client) {
	t.Helper()
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("la entrega no terminó")
	}
}

func TestEntregaConBearerTrazaYClave(t *testing.T) {
	s, m, logs := nuevoServicio(t), &memoria{}, &bytes.Buffer{}
	m.guardar(actor, "e1", "plantilla.creada")
	m.guardar(actor, "e2", "plantilla.actualizada")
	m.guardar("otro-actor", "ajeno", "plantilla.creada")
	c := cliente(s.URL+"/", m, logs)
	c.Entregar(conJWT(), actor)
	terminar(t, c)

	claves, eventos, _, _ := s.recibido()
	if !slices.Equal(claves, []string{"e1", "e2"}) {
		t.Fatalf("claves enviadas = %v", claves)
	}
	if p, _, _ := m.estado(); p != 1 {
		t.Fatalf("pendientes = %d, esperado sólo el evento del otro actor", p)
	}
	e := eventos[0]
	if e.Service != "plantilla-reporte" || e.Source != "plantillas-service" || e.Level != "info" || e.RequestID != "traza-e1" ||
		!mismoInstante(e.Timestamp, e.Timestamp) || !iguales(e.Metadata, map[string]any{"actor_id": actor, "plantilla_id": "p", "version": 3}) {
		t.Fatalf("evento incorrecto: %+v", e)
	}
	var line map[string]any
	first, _, _ := strings.Cut(logs.String(), "\n")
	if err := json.Unmarshal([]byte(first), &line); err != nil {
		t.Fatalf("log saliente ilegible: %v (%s)", err, first)
	}
	if line["request_id"] != "traza-e1" || line["servicio_destino"] != "auditoria" || line["ruta"] != "/api/v1/events" ||
		line["estado"] != float64(202) || line["duracion_ms"] == nil {
		t.Fatalf("log saliente incompleto: %v", line)
	}
}

func TestSinJWTNoSeTomaNingunEvento(t *testing.T) {
	m := &memoria{}
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente("http://127.0.0.1:1", m, &bytes.Buffer{})
	c.Entregar(context.Background(), actor)
	terminar(t, c)
	if m.tomado != 0 {
		t.Fatal("se tomó un evento sin un JWT con que enviarlo")
	}
}

func TestAuditoriaCaidaNoBloqueaYReintentaSinPasarse(t *testing.T) {
	m, logs := &memoria{}, &bytes.Buffer{}
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente("http://127.0.0.1:1", m, logs, 5*time.Millisecond, 10*time.Millisecond, 20*time.Millisecond)
	start := time.Now()
	c.Entregar(conJWT(), actor)
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("Entregar bloqueó al llamador")
	}
	terminar(t, c)
	if waited := time.Since(start); waited < 35*time.Millisecond {
		t.Fatalf("no respetó las esperas: %v", waited)
	}
	if m.tomado != 4 {
		t.Fatalf("intentos = %d, esperados 4", m.tomado)
	}
	// Sin conexión se sabe que no llegó: queda pendiente, pero no incierto.
	if p, i, r := m.estado(); p != 1 || i != 0 || r != 0 {
		t.Fatalf("pendientes=%d inciertos=%d rechazados=%d", p, i, r)
	}
	if strings.Contains(logs.String(), "jwt-de-prueba") {
		t.Fatal("el log filtró el JWT")
	}
}

func TestVuelveYEntregaLoPendienteUnaSolaVez(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	s.responde = func(w http.ResponseWriter, post int) bool {
		if post <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return false
		}
		return true
	}
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente(s.URL, m, &bytes.Buffer{}, time.Millisecond, time.Millisecond, time.Millisecond)
	c.Entregar(conJWT(), actor)
	terminar(t, c)
	if claves, eventos, _, _ := s.recibido(); len(eventos) != 1 || !slices.Equal(claves, []string{"e1", "e1", "e1"}) {
		t.Fatalf("eventos=%d claves=%v", len(eventos), claves)
	}
	if p, _, _ := m.estado(); p != 0 {
		t.Fatal("el evento entregado no se borró")
	}
}

func TestRespuestaPerdidaConsultaAntesDeReenviar(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	s.responde = func(w http.ResponseWriter, post int) bool {
		if post == 1 { // Auditoría lo registra, pero la respuesta se pierde.
			s.eventos = append(s.eventos, m.filas[0].Evento)
			cortar(t, w)
			return false
		}
		return true
	}
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente(s.URL, m, &bytes.Buffer{}, time.Millisecond)
	c.Entregar(conJWT(), actor)
	terminar(t, c)
	if _, eventos, posts, gets := s.recibido(); posts != 1 || gets != 1 || len(eventos) != 1 {
		t.Fatalf("posts=%d consultas=%d eventos=%d, esperado 1, 1 y 1", posts, gets, len(eventos))
	}
	if p, _, _ := m.estado(); p != 0 {
		t.Fatal("un evento que Auditoría ya tiene debe borrarse")
	}
}

func TestSinPermisoParaConsultarNoReenviaACiegas(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	s.consulta = http.StatusForbidden
	s.responde = func(w http.ResponseWriter, _ int) bool { cortar(t, w); return false }
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente(s.URL, m, &bytes.Buffer{}, time.Millisecond, time.Millisecond, time.Millisecond)
	c.Entregar(conJWT(), actor)
	terminar(t, c)
	if _, _, posts, gets := s.recibido(); posts != 1 || gets != 1 {
		t.Fatalf("posts=%d consultas=%d, esperado 1 y 1", posts, gets)
	}
	if p, i, _ := m.estado(); p != 1 || i != 1 {
		t.Fatalf("pendientes=%d inciertos=%d, esperado 1 y 1", p, i)
	}
}

// net/http repite un POST con Idempotency-Key si se corta una conexión reutilizada. Auditoría
// no descarta duplicados, así que ese reintento oculto crearía un segundo evento.
func TestNetHTTPNoRepiteElPost(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	s.responde = func(w http.ResponseWriter, post int) bool {
		if post == 1 {
			return true // deja abierta la conexión que usará el segundo evento
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return false
		}
		if tcp, ok := conn.(interface{ SetLinger(int) error }); ok {
			_ = tcp.SetLinger(0) // corta con RST, como un proceso que muere
		}
		_ = conn.Close()
		return false
	}
	m.guardar(actor, "e1", "plantilla.creada")
	m.guardar(actor, "e2", "plantilla.actualizada")
	c := cliente(s.URL, m, &bytes.Buffer{})
	c.Entregar(conJWT(), actor)
	terminar(t, c)
	if claves, _, _, _ := s.recibido(); !slices.Equal(claves, []string{"e1", "e2"}) {
		t.Fatalf("envíos = %v, esperado uno por evento", claves)
	}
}

func TestClasificaLaRespuesta(t *testing.T) {
	for status, want := range map[int]struct {
		resultado  Resultado
		reintentar bool
	}{
		202: {Entregado, false}, 400: {Rechazado, false}, 413: {Rechazado, false}, 422: {Rechazado, false},
		401: {NoEnviado, false}, 403: {NoEnviado, false}, 404: {NoEnviado, false}, 429: {NoEnviado, true},
		500: {NoEnviado, true}, 502: {SinRespuesta, true}, 503: {SinRespuesta, true},
	} {
		s := nuevoServicio(t)
		s.responde = func(w http.ResponseWriter, _ int) bool { w.WriteHeader(status); return false }
		p := Pendiente{ID: "e1", Evento: Event{EventType: "x", RequestID: "r"}}
		got, retry := cliente(s.URL, nil, &bytes.Buffer{}).enviar(p, "jwt-de-prueba")
		if got != want.resultado || retry != want.reintentar {
			t.Errorf("HTTP %d: resultado=%d reintentar=%v, esperado %+v", status, got, retry, want)
		}
	}
}

func TestEventoRechazadoNoDetieneAlResto(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	s.responde = func(w http.ResponseWriter, post int) bool {
		if post == 1 {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		return post != 1
	}
	m.guardar(actor, "malo", "plantilla.creada")
	m.guardar(actor, "bueno", "plantilla.actualizada")
	c := cliente(s.URL, m, &bytes.Buffer{}, time.Millisecond)
	c.Entregar(conJWT(), actor)
	terminar(t, c)
	claves, _, _, _ := s.recibido()
	if p, _, r := m.estado(); p != 0 || r != 1 || !slices.Equal(claves, []string{"malo", "bueno"}) {
		t.Fatalf("pendientes=%d rechazados=%d claves=%v", p, r, claves)
	}
}

func TestPeticionesSimultaneasNoDuplicanNiOlvidan(t *testing.T) {
	s, m := nuevoServicio(t), &memoria{}
	c := cliente(s.URL, m, &bytes.Buffer{})
	const total = 40
	var wg sync.WaitGroup
	for i := range total {
		wg.Go(func() {
			m.guardar(actor, string(rune('A'+i)), "plantilla.creada")
			c.Entregar(conJWT(), actor)
		})
	}
	wg.Wait()
	terminar(t, c)
	claves, _, _, _ := s.recibido()
	if distintas := slices.Compact(slices.Sorted(slices.Values(claves))); len(claves) != total || len(distintas) != total {
		t.Fatalf("envíos = %d, distintos = %d, esperados %d", len(claves), len(distintas), total)
	}
}

func TestCloseInterrumpeLaEsperaYConservaElEvento(t *testing.T) {
	m := &memoria{}
	m.guardar(actor, "e1", "plantilla.creada")
	c := cliente("http://127.0.0.1:1", m, &bytes.Buffer{}, time.Hour)
	c.Entregar(conJWT(), actor)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Close(ctx); err != nil {
		t.Fatal(err)
	}
	c.Entregar(conJWT(), actor) // ya cerrado: no parte otra entrega
	terminar(t, c)
	if p, i, _ := m.estado(); p != 1 || i != 0 {
		t.Fatalf("pendientes=%d inciertos=%d", p, i)
	}
}
