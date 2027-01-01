package e2e

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
	"github.com/example/microservicio-plantilla-reporte/internal/plantilla"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// receptor es una Auditoría que se puede encender, apagar o hacer fallar. Igual que la real,
// no descarta duplicados y registra como autor al dueño del JWT.
type receptor struct {
	addr   string
	mu     sync.Mutex
	falla  string // "", "corta" (registra y pierde la respuesta) o "rechaza" (422)
	tipos  []string
	claves []string
	lineas []map[string]any
}

func nuevoReceptor(t *testing.T) *receptor {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return &receptor{addr: l.Addr().String()} // apagado: la dirección existe, pero nadie escucha
}

func (a *receptor) encender(t *testing.T) {
	t.Helper()
	l, err := net.Listen("tcp", a.addr)
	if err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: l, Config: &http.Server{Handler: a}}
	srv.Start()
	t.Cleanup(srv.Close)
}

func (a *receptor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Method == http.MethodGet {
		data := []map[string]any{}
		for _, e := range a.lineas {
			if e["request_id"] == r.URL.Query().Get("request_id") && e["event_type"] == r.URL.Query().Get("event_type") {
				data = append(data, e)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "pagination": map[string]any{"limit": 100}})
		return
	}
	a.claves = append(a.claves, r.Header.Get("Idempotency-Key"))
	if a.falla == "rechaza" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	var e map[string]any
	_ = json.NewDecoder(r.Body).Decode(&e)
	a.lineas = append(a.lineas, e)
	a.tipos = append(a.tipos, e["event_type"].(string))
	if a.falla == "corta" {
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			_ = conn.Close()
		}
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *receptor) recibido() (tipos, claves []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.tipos), slices.Clone(a.claves)
}

type pendientes struct {
	total, inciertos, rechazados, enviando, intentos int
	texto                                            string
}

// fallo indica que ya hubo un intento y que no hay otro en curso.
func (p pendientes) fallo() bool { return p.intentos > 0 && p.enviando == 0 }

func TestReenvioDeEventosAAuditoria(t *testing.T) {
	db, bin := os.Getenv("TEST_DATABASE_URL"), os.Getenv("E2E_API_BIN")
	if db == "" {
		t.Skip("requiere TEST_DATABASE_URL")
	}
	if bin == "" {
		t.Fatal("falta E2E_API_BIN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, db)
	if err != nil {
		t.Fatal("conexión de prueba inválida")
	}
	t.Cleanup(pool.Close)
	issuer, sign := identity(t)
	const creation = `{"nombre":"Reenvío","contenido":{"x":1}}`
	const update = `{"nombre":"Reenvío","contenido":{"x":2},"activo":true,"version_esperada":1}`

	preparar := func(t *testing.T) (actor, token string, leer func() pendientes, esperar func(string, func(pendientes) bool)) {
		t.Helper()
		actor = api.NewUUID()
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), `DELETE FROM eventos_pendientes WHERE actor_id=$1;
				DELETE FROM plantilla_versiones WHERE autor_id=$1;
				DELETE FROM plantillas WHERE propietario_id=$1`, pgx.QueryExecModeSimpleProtocol, actor); err != nil {
				t.Error("limpieza fallida")
			}
		})
		leer = func() (p pendientes) {
			t.Helper()
			err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE incierto), count(*) FILTER (WHERE estado = 'rechazado'),
				count(*) FILTER (WHERE reservado_hasta > now()), coalesce(sum(intentos), 0), coalesce(string_agg(e::text, ' '), '')
				FROM eventos_pendientes e WHERE actor_id=$1`, actor).Scan(&p.total, &p.inciertos, &p.rechazados, &p.enviando, &p.intentos, &p.texto)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		esperar = func(que string, listo func(pendientes) bool) {
			t.Helper()
			for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(25 * time.Millisecond) {
				if listo(leer()) {
					return
				}
			}
			t.Fatalf("no se cumplió: %s (%+v)", que, leer())
		}
		return actor, sign(actor, "editor", audience, time.Now().Add(time.Minute)), leer, esperar
	}
	vacio := func(p pendientes) bool { return p.total == 0 }

	t.Run("caida y reinicio", func(t *testing.T) {
		_, token, leer, esperar := preparar(t)
		_, ajeno, _, _ := preparar(t)
		audit := nuevoReceptor(t)
		s, stop := start(t, bin, db, issuer, "http://"+audit.addr)
		created := decode[api.Response](t, s.request("POST", base, token, creation, false).check(t, 201))
		s.request("PUT", base+"/"+created.ID, token, update, false).check(t, 200)
		esperar("dos eventos pendientes, con certeza de que no llegaron",
			func(p pendientes) bool { return p.total == 2 && p.inciertos == 0 && p.fallo() })
		if texto := leer().texto; strings.Contains(texto, token) || strings.Contains(texto, "Bearer") {
			t.Fatal("se guardó el JWT del usuario")
		}
		stop()

		audit.encender(t)
		s, _ = start(t, bin, db, issuer, "http://"+audit.addr)
		s.request("GET", base, ajeno, "", false).check(t, 200)
		time.Sleep(300 * time.Millisecond)
		if tipos, _ := audit.recibido(); len(tipos) != 0 {
			t.Fatalf("se enviaron eventos con el JWT de otro usuario: %v", tipos)
		}
		s.request("GET", base, token, "", false).check(t, 200)
		esperar("todo entregado tras el reinicio", vacio)
		time.Sleep(300 * time.Millisecond)
		if tipos, claves := audit.recibido(); !slices.Equal(tipos, []string{"plantilla.creada", "plantilla.actualizada"}) || claves[0] == claves[1] {
			t.Fatalf("eventos = %v, claves = %v", tipos, claves)
		}
	})

	t.Run("vuelve sola", func(t *testing.T) {
		_, token, _, esperar := preparar(t)
		audit := nuevoReceptor(t)
		s, _ := start(t, bin, db, issuer, "http://"+audit.addr)
		s.request("POST", base, token, creation, false).check(t, 201)
		esperar("un envío fallido", func(p pendientes) bool { return p.total == 1 && p.fallo() })
		audit.encender(t)
		esperar("entregado sin otra petición del usuario", vacio)
		if tipos, _ := audit.recibido(); !slices.Equal(tipos, []string{"plantilla.creada"}) {
			t.Fatalf("eventos = %v", tipos)
		}
	})

	t.Run("respuesta perdida", func(t *testing.T) {
		_, token, _, esperar := preparar(t)
		audit := nuevoReceptor(t)
		audit.falla = "corta"
		audit.encender(t)
		s, _ := start(t, bin, db, issuer, "http://"+audit.addr)
		s.request("POST", base, token, creation, false).check(t, 201)
		esperar("el evento queda incierto", func(p pendientes) bool { return p.inciertos == 1 && p.fallo() })
		esperar("se confirma en Auditoría y se borra", vacio)
		if tipos, claves := audit.recibido(); len(tipos) != 1 || len(claves) != 1 {
			t.Fatalf("Auditoría recibió %d eventos en %d envíos, esperado uno", len(tipos), len(claves))
		}
	})

	t.Run("rechazado", func(t *testing.T) {
		_, token, _, esperar := preparar(t)
		audit := nuevoReceptor(t)
		audit.falla = "rechaza"
		audit.encender(t)
		s, _ := start(t, bin, db, issuer, "http://"+audit.addr)
		s.request("POST", base, token, creation, false).check(t, 201)
		esperar("queda rechazado para revisión", func(p pendientes) bool { return p.rechazados == 1 })
		s.request("GET", base, token, "", false).check(t, 200)
		time.Sleep(300 * time.Millisecond)
		if _, claves := audit.recibido(); len(claves) != 1 {
			t.Fatalf("un evento rechazado se reintentó: %d envíos", len(claves))
		}
	})

	t.Run("misma transaccion", func(t *testing.T) {
		actor, token, _, _ := preparar(t)
		s, _ := start(t, bin, db, issuer, "http://"+nuevoReceptor(t).addr)
		if _, err := pool.Exec(ctx, "ALTER TABLE eventos_pendientes RENAME TO eventos_ocultos"); err != nil {
			t.Fatal(err)
		}
		r := s.request("POST", base, token, creation, false)
		if _, err := pool.Exec(ctx, "ALTER TABLE eventos_ocultos RENAME TO eventos_pendientes"); err != nil {
			t.Fatal(err)
		}
		r.check(t, 500)
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM plantillas WHERE propietario_id=$1", actor).Scan(&count); err != nil || count != 0 {
			t.Fatalf("la plantilla quedó guardada sin su evento: %d (%v)", count, err)
		}
	})
}

// Dos procesos no envían el mismo evento, y uno interrumpido se retoma sabiendo que pudo llegar.
func TestReservaDeEventos(t *testing.T) {
	db := os.Getenv("TEST_DATABASE_URL")
	if db == "" {
		t.Skip("requiere TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, db)
	if err != nil {
		t.Fatal("conexión de prueba inválida")
	}
	t.Cleanup(pool.Close)
	actor := api.NewUUID()
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM eventos_pendientes WHERE actor_id=$1", actor); err != nil {
			t.Error("limpieza fallida")
		}
	})
	repo := plantilla.NewPostgresRepository(pool)
	if err := repo.GuardarEvento(ctx, actor, auditoria.NewEvent(ctx, "info", plantilla.EventCreada, "m", nil)); err != nil {
		t.Fatal(err)
	}
	tomar := func(reserva time.Duration) *auditoria.Pendiente {
		t.Helper()
		p, err := repo.TomarEvento(ctx, actor, reserva)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	tomados := make(chan *auditoria.Pendiente, 8)
	for range cap(tomados) {
		go func() {
			p, err := repo.TomarEvento(ctx, actor, 400*time.Millisecond)
			if err != nil {
				t.Error(err)
			}
			tomados <- p
		}()
	}
	var unico *auditoria.Pendiente
	for range cap(tomados) {
		if p := <-tomados; p != nil {
			if unico != nil {
				t.Fatal("dos procesos tomaron el mismo evento")
			}
			unico = p
		}
	}
	if unico == nil || unico.Incierto || unico.Evento.EventType != plantilla.EventCreada {
		t.Fatalf("primer intento = %+v", unico)
	}
	// Nadie cerró el envío: cuando vence la reserva, el evento vuelve a salir como incierto.
	time.Sleep(500 * time.Millisecond)
	retomado := tomar(time.Minute)
	if retomado == nil || retomado.ID != unico.ID || !retomado.Incierto {
		t.Fatalf("evento retomado = %+v", retomado)
	}
	for _, paso := range []struct {
		cierre   auditoria.Resultado
		queda    bool
		incierto bool
	}{{auditoria.NoEnviado, true, false}, {auditoria.SinRespuesta, true, true}, {auditoria.Rechazado, false, false}} {
		if err := repo.CerrarEvento(ctx, unico.ID, paso.cierre); err != nil {
			t.Fatal(err)
		}
		if p := tomar(time.Minute); (p != nil) != paso.queda || (p != nil && p.Incierto != paso.incierto) {
			t.Fatalf("tras cerrar con %d: %+v", paso.cierre, p)
		}
	}
}
