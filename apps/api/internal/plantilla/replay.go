package plantilla

import (
	"context"
	"sync/atomic"
)

type replayKey struct{}

// trackReplay permite al Service saber si el repositorio respondió una petición
// idempotente reproduciendo la respuesta guardada. En ese caso la operación ya
// ocurrió (y ya se informó a Auditoría), así que no se emite un segundo evento.
func trackReplay(ctx context.Context) (context.Context, *atomic.Bool) {
	flag := new(atomic.Bool)
	return context.WithValue(ctx, replayKey{}, flag), flag
}

func markReplay(ctx context.Context) {
	if flag, ok := ctx.Value(replayKey{}).(*atomic.Bool); ok {
		flag.Store(true)
	}
}
