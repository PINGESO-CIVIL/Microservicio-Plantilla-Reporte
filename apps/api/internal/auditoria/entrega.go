package auditoria

import (
	"context"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/auth"
)

// maxActivos acota las entregas simultáneas. Lo que no cabe sigue guardado.
const maxActivos = 128

const plazoAlmacen = 5 * time.Second

// Pendiente es un evento guardado que Auditoría todavía no confirma.
type Pendiente struct {
	ID     string // se repite como Idempotency-Key en todos sus envíos
	Evento Event
	// Incierto indica que un envío anterior quedó sin respuesta: pudo haber llegado.
	Incierto bool
}

// Resultado de un intento de envío.
type Resultado int

const (
	Entregado    Resultado = iota // Auditoría lo tiene: se borra
	NoEnviado                     // se sabe que no quedó registrado: se puede reenviar
	SinRespuesta                  // no se sabe: antes de reenviar hay que consultar
	Rechazado                     // no cumple el contrato: queda para revisión, sin reintentos
)

// Almacen guarda los eventos pendientes. Lo implementa plantilla.PostgresRepository.
type Almacen interface {
	// TomarEvento reserva por un tiempo el evento pendiente más antiguo del actor, o devuelve nil.
	TomarEvento(ctx context.Context, actor string, reserva time.Duration) (*Pendiente, error)
	// CerrarEvento registra el resultado del envío y suelta la reserva.
	CerrarEvento(ctx context.Context, id string, r Resultado) error
}

type entrega struct {
	token string
	otra  bool // llegó otra petición del mismo actor mientras se enviaba
}

// Entregar envía en segundo plano los eventos pendientes del actor y retorna de inmediato.
//
// Auditoría registra como autor al dueño del JWT. Por eso cada evento viaja sólo con un JWT
// de su propio actor: el de la petición en curso, que vive en memoria y nunca se guarda.
func (c *Client) Entregar(ctx context.Context, actor string) {
	token := auth.Token(ctx)
	if token == "" || actor == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.activos[actor]; ok {
		e.token, e.otra = token, true
		return
	}
	select {
	case <-c.cerrado:
		return
	default:
	}
	if len(c.activos) >= maxActivos {
		c.log.Warn("demasiadas entregas en curso: los eventos quedan pendientes")
		return
	}
	c.activos[actor] = &entrega{token: token}
	c.wg.Add(1)
	go c.entregar(actor)
}

func (c *Client) entregar(actor string) {
	defer c.wg.Done()
	for intento := 0; ; intento++ {
		for c.vaciar(actor) {
			if c.terminar(actor, false) {
				return
			}
			intento = 0
		}
		if intento >= len(c.esperas) {
			c.log.Warn("Auditoría no responde: los eventos quedan pendientes hasta la próxima petición del usuario")
			c.terminar(actor, true)
			return
		}
		select {
		case <-c.cerrado:
			c.terminar(actor, true)
			return
		case <-time.After(c.esperas[intento]):
		}
	}
}

// vaciar envía los pendientes del actor, del más antiguo al más nuevo. Devuelve false si
// Auditoría falló y conviene reintentar en unos segundos.
func (c *Client) vaciar(actor string) bool {
	// La reserva cubre la consulta y el envío. Si el proceso muere, vence y otro puede retomarlo.
	reserva := 2*c.timeout + plazoAlmacen
	for {
		select {
		case <-c.cerrado:
			return true
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), plazoAlmacen)
		p, err := c.almacen.TomarEvento(ctx, actor, reserva)
		cancel()
		if err != nil {
			c.log.Error("no se pudieron leer los eventos pendientes")
			return false
		}
		if p == nil {
			return true
		}
		resultado, reintentar := c.enviar(*p, c.token(actor))
		ctx, cancel = context.WithTimeout(context.Background(), plazoAlmacen)
		err = c.almacen.CerrarEvento(ctx, p.ID, resultado)
		cancel()
		if err != nil {
			// La reserva vence sola y el evento queda incierto: el próximo intento consulta antes.
			c.log.Error("no se pudo registrar el resultado del envío", "request_id", p.Evento.RequestID)
			return false
		}
		if resultado == NoEnviado || resultado == SinRespuesta {
			return !reintentar
		}
	}
}

func (c *Client) token(actor string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activos[actor].token
}

// terminar da por finalizada la entrega del actor, salvo que haya llegado otra petición.
func (c *Client) terminar(actor string, siempre bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.activos[actor]; e.otra && !siempre {
		e.otra = false
		return false
	}
	delete(c.activos, actor)
	return true
}

// Close deja de reintentar y espera el envío en curso de cada actor, acotado por el timeout,
// o hasta que ctx expire. Lo que falte queda guardado para después del reinicio.
func (c *Client) Close(ctx context.Context) error {
	c.mu.Lock()
	select {
	case <-c.cerrado:
	default:
		close(c.cerrado)
	}
	c.mu.Unlock()
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
