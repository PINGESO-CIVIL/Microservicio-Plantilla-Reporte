package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWKSRotationAndAvailability(t *testing.T) {
	const issuer, audience = "pingeso-identidad", "pingeso"
	const subject = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	newKey := func() *rsa.PrivateKey {
		t.Helper()
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	first, second := newKey(), newKey()
	sign := func(kid string, key *rsa.PrivateKey) string {
		t.Helper()
		now := time.Now()
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
			Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: subject,
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		})
		token.Header["kid"] = kid
		raw, err := token.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	const unavailable, initial, rotated = 0, 1, 2
	var phase, requests atomic.Int32
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		kid, key := "initial", first
		switch phase.Load() {
		case unavailable:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case rotated:
			kid, key = "rotated", second
		}
		encode := base64.RawURLEncoding.EncodeToString
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string][]jsonKey{"keys": {{
			ID: kid, Type: "RSA", Use: "sig", Alg: "RS256",
			N: encode(key.N.Bytes()), E: encode(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer idp.Close()
	initialToken, rotatedToken := sign("initial", first), sign("rotated", second)
	ctx := context.Background()
	cold := NewJWT(idp.URL, issuer, audience)
	if _, err := cold.Authenticate(ctx, initialToken); !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatalf("JWKS no disponible y sin caché: se obtuvo %v", err)
	}

	phase.Store(initial)
	verifier := NewJWT(idp.URL, issuer, audience)
	if verifier.keys.client.Timeout != 5*time.Second {
		t.Fatalf("timeout JWKS = %s; se esperaban 5s", verifier.keys.client.Timeout)
	}
	requireIdentity := func(raw string) {
		t.Helper()
		id, err := verifier.Authenticate(ctx, raw)
		if err != nil || id.ID != subject {
			t.Fatalf("identidad no validada: UUID=%s, error=%v", id.ID, err)
		}
	}
	requireIdentity(initialToken)
	phase.Store(unavailable)
	before := requests.Load()
	requireIdentity(initialToken)
	if requests.Load() != before {
		t.Fatal("se consultó JWKS pese a tener una llave vigente en caché")
	}

	// Simular el paso de la ventana de refresco sin dormir ni vencer el JWT.
	phase.Store(rotated)
	verifier.keys.mu.Lock()
	verifier.keys.lastFetch = time.Time{}
	verifier.keys.mu.Unlock()
	requireIdentity(rotatedToken)
	if requests.Load() != before+1 {
		t.Fatal("la rotación no actualizó JWKS exactamente una vez")
	}

	phase.Store(unavailable)
	verifier.keys.mu.Lock()
	verifier.keys.lastFetch, verifier.keys.expires = time.Time{}, time.Time{}
	verifier.keys.mu.Unlock()
	if _, err := verifier.Authenticate(ctx, rotatedToken); !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatalf("JWKS no disponible y caché vencida: se obtuvo %v", err)
	}
}
