package saliente

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/microservicio-plantilla-reporte/internal/api"
)

func logLine(t *testing.T, out *bytes.Buffer) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatalf("log no es JSON: %v (%q)", err, out.String())
	}
	return fields
}

func TestRegistraLlamadaSaliente(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()
	var out bytes.Buffer
	client := &http.Client{Transport: &Transport{Destino: "usuarios-roles", Log: slog.New(slog.NewJSONHandler(&out, nil))}}
	ctx := api.WithRequestID(context.Background(), "traza-reportes.01")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/.well-known/jwks.json?secreto=no", nil)
	req.Header.Set("Authorization", "Bearer credencial-privada")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	fields := logLine(t, &out)
	for key, want := range map[string]any{
		"msg": "llamada saliente", "request_id": "traza-reportes.01", "servicio_destino": "usuarios-roles",
		"metodo": "GET", "ruta": "/.well-known/jwks.json", "estado": float64(http.StatusTeapot),
	} {
		if fields[key] != want {
			t.Errorf("%s = %v, esperado %v", key, fields[key], want)
		}
	}
	if _, ok := fields["duracion_ms"].(float64); !ok {
		t.Error("falta duracion_ms")
	}
	for _, private := range []string{"secreto", "credencial-privada"} {
		if strings.Contains(out.String(), private) {
			t.Errorf("el log incluye %q", private)
		}
	}
}

func TestRegistraTimeoutSinDetalles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	var out bytes.Buffer
	client := &http.Client{Timeout: 50 * time.Millisecond,
		Transport: &Transport{Destino: "usuarios-roles", Log: slog.New(slog.NewJSONHandler(&out, nil))}}
	if _, err := client.Get(srv.URL + "/lento"); err == nil {
		t.Fatal("se esperaba timeout")
	}
	fields := logLine(t, &out)
	if fields["msg"] != "llamada saliente fallida" || fields["estado"] != float64(0) || fields["falla"] != "timeout" {
		t.Fatalf("log inesperado: %v", fields)
	}
}

func TestClasificaConexionRechazada(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := (&http.Client{Transport: &Transport{Destino: "x"}}).Get(url)
	if err == nil || Classify(err) != "conexion" {
		t.Fatalf("clasificación = %q (%v), esperado conexion", Classify(err), err)
	}
}
