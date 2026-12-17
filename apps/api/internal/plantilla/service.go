package plantilla

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
	"github.com/example/microservicio-plantilla-reporte/internal/auditoria"
)

// Catálogo de event_type que Plantillas envía a Auditoría.
const (
	EventCreada           = "plantilla.creada"
	EventActualizada      = "plantilla.actualizada"
	EventEliminada        = "plantilla.eliminada"
	EventConflictoVersion = "plantilla.conflicto_version"
)

// Auditor recibe los eventos de negocio. Lo implementa auditoria.Client.
type Auditor interface {
	Registrar(context.Context, auditoria.Event)
}

type noopAuditor struct{}

func (noopAuditor) Registrar(context.Context, auditoria.Event) {}

type Service struct {
	repo  Repository
	audit Auditor
}

func NewService(r Repository) *Service { return &Service{repo: r, audit: noopAuditor{}} }

// WithAuditor conecta el envío de eventos hacia el microservicio de Auditoría.
func (s *Service) WithAuditor(a Auditor) *Service {
	if a != nil {
		s.audit = a
	}
	return s
}

// emit informa sólo identificadores (plantilla, versión y actor), nunca el contenido.
func (s *Service) emit(ctx context.Context, level, eventType, message, actor, plantillaID string, version int) {
	s.audit.Registrar(ctx, auditoria.Event{
		Level: level, EventType: eventType, Message: message,
		Metadata: map[string]any{"plantilla_id": plantillaID, "version": version, "actor_id": actor},
	})
}
func validate(name string, content map[string]any) error {
	if name != strings.TrimSpace(name) || name == "" || utf8.RuneCountInString(name) > 150 {
		return fmt.Errorf("%w: nombre debe tener de 1 a 150 caracteres sin espacios en los extremos", ErrValidation)
	}
	if len(content) == 0 {
		return fmt.Errorf("%w: contenido debe ser un objeto JSON no vacío", ErrValidation)
	}
	return nil
}
func (s *Service) Create(ctx context.Context, user string, in CreateRequest, key string) (Response, error) {
	if e := validate(in.Nombre, in.Contenido); e != nil {
		return Response{}, e
	}
	if utf8.RuneCountInString(in.Descripcion) > 1000 {
		return Response{}, fmt.Errorf("%w: descripcion supera 1000 caracteres", ErrValidation)
	}
	ctx, replayed := trackReplay(ctx)
	out, err := s.repo.Create(ctx, user, in, key)
	if err == nil && !replayed.Load() {
		s.emit(ctx, "info", EventCreada, "Se creó la plantilla", user, out.ID, out.VersionActual)
	}
	return out, err
}
func (s *Service) List(ctx context.Context, user string, all bool, p, l int) ([]Response, int64, error) {
	return s.repo.List(ctx, user, all, p, l)
}
func (s *Service) Get(ctx context.Context, user string, all bool, id string) (Response, error) {
	return s.repo.Get(ctx, user, all, id)
}
func (s *Service) Update(ctx context.Context, user string, all bool, id string, in UpdateRequest, key string) (Response, error) {
	if e := validate(in.Nombre, in.Contenido); e != nil {
		return Response{}, e
	}
	if in.Activo == nil {
		return Response{}, fmt.Errorf("%w: activo es obligatorio", ErrValidation)
	}
	if in.VersionEsperada < 1 || in.VersionEsperada > api.MaxInt {
		return Response{}, fmt.Errorf("%w: version_esperada fuera de rango", ErrValidation)
	}
	if utf8.RuneCountInString(in.Descripcion) > 1000 {
		return Response{}, fmt.Errorf("%w: descripcion supera 1000 caracteres", ErrValidation)
	}
	ctx, replayed := trackReplay(ctx)
	out, err := s.repo.Update(ctx, user, all, id, in, key)
	switch {
	case err == nil && !replayed.Load():
		s.emit(ctx, "info", EventActualizada, "Se creó una nueva versión inmutable de la plantilla", user, out.ID, out.VersionActual)
	case errors.Is(err, ErrConflict):
		// version = la versión que el cliente esperaba y no coincidió.
		s.emit(ctx, "warn", EventConflictoVersion, "La versión esperada no coincide con la vigente", user, id, in.VersionEsperada)
	}
	return out, err
}
func (s *Service) Delete(ctx context.Context, user string, all bool, id string) error {
	version, err := s.repo.Delete(ctx, user, all, id)
	if err != nil {
		return err
	}
	s.emit(ctx, "info", EventEliminada, "Se dio de baja la plantilla", user, id, version)
	return nil
}
func (s *Service) Versions(ctx context.Context, user string, all bool, id string, p, l int) ([]VersionResponse, int64, error) {
	return s.repo.Versions(ctx, user, all, id, p, l)
}
func (s *Service) Version(ctx context.Context, user string, all bool, id string, n int) (VersionResponse, error) {
	return s.repo.Version(ctx, user, all, id, n)
}
