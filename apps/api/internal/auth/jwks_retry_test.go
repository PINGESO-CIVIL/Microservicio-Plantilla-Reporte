package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestJWKSReintentaSoloFallasTransitorias(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		attempts int32
	}{
		{"503 se reintenta hasta el tope", http.StatusServiceUnavailable, 3},
		{"404 no se reintenta", http.StatusNotFound, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(tc.status)
			}))
			defer idp.Close()
			start := time.Now()
			_, err := NewJWT(idp.URL, "i", "a").keys.key(context.Background(), "k1")
			if !errors.Is(err, ErrIdentityUnavailable) {
				t.Fatalf("error = %v", err)
			}
			if got := requests.Load(); got != tc.attempts {
				t.Fatalf("intentos = %d, se esperaban %d", got, tc.attempts)
			}
			// Espera creciente: 200 ms + 400 ms entre los tres intentos.
			if tc.attempts == 3 && time.Since(start) < 600*time.Millisecond {
				t.Fatalf("no hubo espera creciente: %s", time.Since(start))
			}
		})
	}
}
