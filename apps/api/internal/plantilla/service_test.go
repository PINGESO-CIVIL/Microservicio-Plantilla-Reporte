package plantilla

import (
	"context"
	"errors"
	"testing"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
)

// fakeRepository guarda los eventos como PostgresRepository: junto con la escritura que los origina.
type fakeRepository struct {
	created       string
	updateErr     error
	deleteErr     error
	eventErr      error
	deleteVersion int
	events        []auditoria.Event
}

func (f *fakeRepository) Create(_ context.Context, user string, _ CreateRequest, _ string, ev Evento) (Response, error) {
	f.created = user
	f.events = append(f.events, ev("plantilla-1", 1))
	return Response{ID: "plantilla-1", VersionActual: 1}, nil
}
func (*fakeRepository) List(context.Context, string, bool, int, int) ([]Response, int64, error) {
	return nil, 0, nil
}
func (*fakeRepository) Get(context.Context, string, bool, string) (Response, error) {
	return Response{}, nil
}
func (f *fakeRepository) Update(_ context.Context, _ string, _ bool, _ string, _ UpdateRequest, _ string, ev Evento) (Response, error) {
	if f.updateErr != nil {
		return Response{}, f.updateErr
	}
	f.events = append(f.events, ev("plantilla-1", 2))
	return Response{ID: "plantilla-1", VersionActual: 2}, nil
}
func (f *fakeRepository) Delete(_ context.Context, _ string, _ bool, id string, ev Evento) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.events = append(f.events, ev(id, f.deleteVersion))
	return nil
}
func (f *fakeRepository) GuardarEvento(_ context.Context, _ string, e auditoria.Event) error {
	if f.eventErr != nil {
		return f.eventErr
	}
	f.events = append(f.events, e)
	return nil
}
func (*fakeRepository) Versions(context.Context, string, bool, string, int, int) ([]VersionResponse, int64, error) {
	return nil, 0, nil
}
func (*fakeRepository) Version(context.Context, string, bool, string, int) (VersionResponse, error) {
	return VersionResponse{}, nil
}

// recorder anota por qué actor se pidió cada entrega.
type recorder struct{ actors []string }

func (r *recorder) Entregar(_ context.Context, actor string) { r.actors = append(r.actors, actor) }

func validUpdate(version int) UpdateRequest {
	activo := true
	return UpdateRequest{
		CreateRequest:   CreateRequest{Nombre: "Reporte", Contenido: map[string]any{"x": 1}, Activo: &activo},
		VersionEsperada: version,
	}
}

func TestCreateValidatesAndUsesIdentity(t *testing.T) {
	repo := &fakeRepository{}
	s := NewService(repo)
	_, err := s.Create(context.Background(), "user-42", CreateRequest{Nombre: "Reporte", Contenido: map[string]any{"x": 1}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if repo.created != "user-42" {
		t.Fatalf("owner = %q", repo.created)
	}
}
func TestCreateRejectsInvalidName(t *testing.T) {
	s := NewService(&fakeRepository{})
	_, err := s.Create(context.Background(), "u", CreateRequest{Nombre: "  ", Contenido: map[string]any{"x": 1}}, "")
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestEventosHaciaAuditoria(t *testing.T) {
	ctx := api.WithRequestID(context.Background(), "traza-1")
	rec := &recorder{}
	repo := &fakeRepository{deleteVersion: 2}
	s := NewService(repo).WithAuditor(rec)

	if _, err := s.Create(ctx, "actor", CreateRequest{Nombre: "R", Contenido: map[string]any{"x": 1}}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, "actor", false, "plantilla-1", validUpdate(1), ""); err != nil {
		t.Fatal(err)
	}
	repo.updateErr = ErrConflict
	if _, err := s.Update(ctx, "actor", false, "plantilla-1", validUpdate(1), ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if err := s.Delete(ctx, "actor", false, "plantilla-1"); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		eventType, level string
		version          int
	}{
		{EventCreada, "info", 1}, {EventActualizada, "info", 2},
		{EventConflictoVersion, "warn", 1}, {EventEliminada, "info", 2},
	}
	if len(repo.events) != len(want) || len(rec.actors) != len(want) {
		t.Fatalf("eventos guardados = %d y entregas = %d, esperados %d", len(repo.events), len(rec.actors), len(want))
	}
	for i, w := range want {
		e := repo.events[i]
		if rec.actors[i] != "actor" || e.RequestID != "traza-1" || e.Timestamp == "" ||
			e.EventType != w.eventType || e.Level != w.level || e.Metadata["version"] != w.version ||
			e.Metadata["plantilla_id"] != "plantilla-1" || e.Metadata["actor_id"] != "actor" || len(e.Metadata) != 3 {
			t.Errorf("evento %d incorrecto: %+v", i, e)
		}
	}
}

func TestNoHayEventoSiLaOperacionFalla(t *testing.T) {
	rec := &recorder{}
	repo := &fakeRepository{deleteErr: ErrNotFound, updateErr: ErrNotFound}
	s := NewService(repo).WithAuditor(rec)
	if err := s.Delete(context.Background(), "a", false, "p"); err != ErrNotFound {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Update(context.Background(), "a", false, "p", validUpdate(1), ""); err != ErrNotFound {
		t.Fatalf("err = %v", err)
	}
	if len(repo.events) != 0 || len(rec.actors) != 0 {
		t.Fatalf("se guardaron o entregaron eventos: %+v %v", repo.events, rec.actors)
	}
}

func TestConflictoSigueSiendoConflictoAunqueNoSeGuardeSuEvento(t *testing.T) {
	falla := errors.New("PostgreSQL no disponible")
	s := NewService(&fakeRepository{updateErr: ErrConflict, eventErr: falla})
	_, err := s.Update(context.Background(), "a", false, "p", validUpdate(1), "")
	if !errors.Is(err, ErrConflict) || !errors.Is(err, falla) {
		t.Fatalf("err = %v", err)
	}
}

func TestListarPideEntregarLoPendiente(t *testing.T) {
	rec := &recorder{}
	if _, _, err := NewService(&fakeRepository{}).WithAuditor(rec).List(context.Background(), "a", false, 1, 20); err != nil {
		t.Fatal(err)
	}
	if len(rec.actors) != 1 || rec.actors[0] != "a" {
		t.Fatalf("entregas = %v", rec.actors)
	}
}
