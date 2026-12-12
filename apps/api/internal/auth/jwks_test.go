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
	"slices"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestProviderClaims(t *testing.T) {
	const issuer = "pingeso-identidad"
	const audience = "pingeso"
	const subject = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
	const normalized = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const kid = "provider-test"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks.json" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected JWKS request")
		}
		encode := base64.RawURLEncoding.EncodeToString
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"$schema": "https://example.com/schemas/JWKS.json",
			"keys": []jsonKey{{
				ID: kid, Type: "RSA", Use: "sig", Alg: "RS256",
				N: encode(key.N.Bytes()), E: encode(big.NewInt(int64(key.E)).Bytes()),
			}},
		})
	}))
	defer idp.Close()

	verifier := NewJWT(idp.URL+"/.well-known/jwks.json", issuer, audience)
	now := time.Now()
	tests := []struct {
		name   string
		change func(jwt.MapClaims)
		want   []string
	}{
		{name: "permissions and UUID", want: []string{"plantillas:leer", "plantillas:operar"}},
		{name: "administrator role without permission", change: func(c jwt.MapClaims) { c["permisos"] = nil }, want: []string{}},
		{name: "missing permissions do not imply permissions", change: func(c jwt.MapClaims) { delete(c, "permisos"); c["perfil"] = "administrador" }, want: []string{}},
		{name: "wrong issuer", change: func(c jwt.MapClaims) { c["iss"] = "other" }},
		{name: "wrong audience", change: func(c jwt.MapClaims) { c["aud"] = []string{"other"} }},
		{name: "invalid UUID", change: func(c jwt.MapClaims) { c["sub"] = "non-uuid" }},
		{name: "expired", change: func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Minute).Unix() }},
		{name: "missing expiry", change: func(c jwt.MapClaims) { delete(c, "exp") }},
		{name: "not active yet", change: func(c jwt.MapClaims) { c["nbf"] = now.Add(time.Minute).Unix() }},
		{name: "wrong permission type", change: func(c jwt.MapClaims) { c["permisos"] = "plantillas:leer" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.MapClaims{
				"iss": issuer, "sub": subject, "aud": []string{audience},
				"exp": now.Add(time.Minute).Unix(), "iat": now.Unix(), "nbf": now.Unix(),
				"roles": []string{"administrador"}, "permisos": []string{"plantillas:leer", "plantillas:operar"},
			}
			if tc.change != nil {
				tc.change(claims)
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = kid
			raw, err := token.SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			id, err := verifier.Authenticate(context.Background(), raw)
			if tc.want == nil {
				if !errors.Is(err, ErrInvalidToken) {
					t.Fatalf("expected invalid token error, got %v", err)
				}
				return
			}
			if err != nil || id.ID != normalized || !slices.Equal(id.Permisos, tc.want) {
				t.Fatalf("unexpected identity: %+v, err=%v", id, err)
			}
		})
	}
}
