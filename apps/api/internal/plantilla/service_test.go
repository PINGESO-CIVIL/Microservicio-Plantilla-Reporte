package plantilla

import (
	"context"
	"testing"

	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
)

type fakeRepository struct {
	created       string
	createReplay  bool
	updateErr     error
	deleteErr     error
	deleteVersion int
}

func (f *fakeRepository) Create(ctx context.Context, user string, _ CreateRequest, _ string) (Response, error) {
	f.created = user
	if f.createReplay {
		markReplay(ctx)
	}
	return Response{ID: "plantilla-1", VersionActual: 1}, nil
}
func (*fakeRepository) List(context.Context, string, bool, int, int) ([]Response, int64, error) {
	return nil, 0, nil
}
func (*fakeRepository) Get(context.Context, string, bool, string) (Response, error) {
	return Response{}, nil
}
func (f *fakeRepository) Update(context.Context, string, bool, string, UpdateRequest, string) (Response, error) {
	if f.updateErr != nil {
		return Response{}, f.updateErr
	}
	return Response{ID: "plantilla-1", VersionActual: 2}, nil
}
func (f *fakeRepository) Delete(context.Context, string, bool, string) (int, error) {
	return f.deleteVersion, f.deleteErr
}
func (*fakeRepository) Versions(context.Context, string, bool, string, int, int) ([]VersionResponse, int64, error) {
	return nil, 0, nil
}
func (*fakeRepository) Version(context.Context, string, bool, string, int) (VersionResponse, error) {
	return VersionResponse{}, nil
}

type recorder struct{ events []auditoria.Event }

func (r *recorder) Registrar(_ context.Context, e auditoria.Event) { r.events = append(r.events, e) }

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
	ctx := context.Background()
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
	if _, err := s.Update(ctx, "actor", false, "plantilla-1", validUpdate(1), ""); err != ErrConflict {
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
	if len(rec.events) != len(want) {
		t.Fatalf("eventos = %d, esperados %d", len(rec.events), len(want))
	}
	for i, w := range want {
		e := rec.events[i]
		if e.EventType != w.eventType || e.Level != w.level || e.Metadata["version"] != w.version ||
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
	if len(rec.events) != 0 {
		t.Fatalf("se emitieron eventos: %+v", rec.events)
	}
}

func TestReproduccionIdempotenteNoDuplicaEvento(t *testing.T) {
	rec := &recorder{}
	s := NewService(&fakeRepository{createReplay: true}).WithAuditor(rec)
	if _, err := s.Create(context.Background(), "a", CreateRequest{Nombre: "R", Contenido: map[string]any{"x": 1}}, "clave-1"); err != nil {
		t.Fatal(err)
	}
	if len(rec.events) != 0 {
		t.Fatalf("la reproducción emitió %d evento(s)", len(rec.events))
	}
}
