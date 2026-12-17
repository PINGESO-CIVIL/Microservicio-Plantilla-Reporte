package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Una petición cuyo cliente ya se desconectó (por ejemplo, Reportes venció su timeout mientras
// Plantillas estaba lento) no puede dejar marcada la caché de JWKS como "proveedor caído":
// eso devolvería 503 a todos los usuarios durante la ventana de reintento aunque Usuarios esté arriba.
func TestJWKSPeticionCanceladaNoBloqueaAOtros(t *testing.T) {
	const issuer, audience = "pingeso-identidad", "pingeso"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		encode := base64.RawURLEncoding.EncodeToString
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string][]jsonKey{"keys": {{
			ID: "k1", Type: "RSA", Use: "sig", Alg: "RS256",
			N: encode(key.N.Bytes()), E: encode(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer idp.Close()
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	})
	token.Header["kid"] = "k1"
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	verifier := NewJWT(idp.URL, issuer, audience)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = verifier.Authenticate(canceled, raw)

	if _, err := verifier.Authenticate(context.Background(), raw); err != nil {
		t.Fatalf("una petición cancelada dejó la caché de JWKS inutilizable: %v", err)
	}
}
