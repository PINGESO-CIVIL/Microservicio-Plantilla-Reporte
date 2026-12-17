package api

import (
	"context"
	"regexp"
)

const RequestIDHeader = "X-Request-Id"

// requestIDPattern acepta el identificador que asigna el servicio que llama, con el mismo
// formato que usa Usuarios y Roles. Así un X-Request-Id que no es UUID (por ejemplo, el que
// genera Reportes o un gateway) conserva la traza entre servicios en vez de reemplazarse.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// ValidRequestID indica si el X-Request-Id entrante puede propagarse tal cual.
func ValidRequestID(id string) bool {
	return requestIDPattern.MatchString(id)
}

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}
