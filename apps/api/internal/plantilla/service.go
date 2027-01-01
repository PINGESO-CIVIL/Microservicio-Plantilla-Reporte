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

// Auditor entrega a Auditoría los eventos que el repositorio dejó guardados. Lo implementa auditoria.Client.
type Auditor interface {
	Entregar(ctx context.Context, actor string)
}

type noopAuditor struct{}

func (noopAuditor) Entregar(context.Context, string) {}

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

// evento informa sólo identificadores (plantilla, versión y actor), nunca el contenido.
func evento(ctx context.Context, level auditoria.LogLevel, eventType, message, actor string) Evento {
	return func(plantillaID string, version int) auditoria.Event {
		return auditoria.NewEvent(ctx, level, eventType, message,
			map[string]any{"plantilla_id": plantillaID, "version": version, "actor_id": actor})
	}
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
	out, err := s.repo.Create(ctx, user, in, key,
		evento(ctx, auditoria.LogLevelInfo, EventCreada, "Se creó la plantilla", user))
	if err == nil {
		s.audit.Entregar(ctx, user)
	}
	return out, err
}
func (s *Service) List(ctx context.Context, user string, all bool, p, l int) ([]Response, int64, error) {
	// Abrir el listado trae un JWT vigente: aprovecha de enviar lo que quedó pendiente.
	s.audit.Entregar(ctx, user)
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
	out, err := s.repo.Update(ctx, user, all, id, in, key,
		evento(ctx, auditoria.LogLevelInfo, EventActualizada, "Se creó una nueva versión inmutable de la plantilla", user))
	if errors.Is(err, ErrConflict) {
		// El rechazo no deja ninguna escritura, así que su evento se guarda aparte.
		// version = la versión que el cliente esperaba y no coincidió.
		conflicto := evento(ctx, auditoria.LogLevelWarn, EventConflictoVersion, "La versión esperada no coincide con la vigente", user)
		err = errors.Join(err, s.repo.GuardarEvento(ctx, user, conflicto(id, in.VersionEsperada)))
	}
	if err == nil || errors.Is(err, ErrConflict) {
		s.audit.Entregar(ctx, user)
	}
	return out, err
}
func (s *Service) Delete(ctx context.Context, user string, all bool, id string) error {
	err := s.repo.Delete(ctx, user, all, id,
		evento(ctx, auditoria.LogLevelInfo, EventEliminada, "Se dio de baja la plantilla", user))
	if err == nil {
		s.audit.Entregar(ctx, user)
	}
	return err
}
func (s *Service) Versions(ctx context.Context, user string, all bool, id string, p, l int) ([]VersionResponse, int64, error) {
	return s.repo.Versions(ctx, user, all, id, p, l)
}
func (s *Service) Version(ctx context.Context, user string, all bool, id string, n int) (VersionResponse, error) {
	return s.repo.Version(ctx, user, all, id, n)
}
