/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package identity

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

// testOIDCIssuer is a minimal OIDC issuer serving discovery and JWKS so the
// verifier can be exercised against real signature and claim checking. It is
// the same pattern as the operator's OIDC login handler tests.
type testOIDCIssuer struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	issuer string
}

func newTestOIDCIssuer(t *testing.T) *testOIDCIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	issuer := &testOIDCIssuer{key: key}
	issuer.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/test/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": issuer.issuer, "jwks_uri": issuer.issuer + "/protocol/openid-connect/certs",
				"id_token_signing_alg_values_supported": []string{"RS256"},
				"subject_types_supported":               []string{"public"},
			})
		case "/realms/test/protocol/openid-connect/certs":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(issuer.server.Close)
	issuer.issuer = issuer.server.URL + "/realms/test"
	return issuer
}

// sign returns a signed RS256 token with the given claims. An empty kid signs
// with the issuer's own key; otherwise the header kid points at an unknown
// key while the signature stays valid, which forces a JWKS lookup failure.
func (i *testOIDCIssuer) sign(t *testing.T, claims jwt.MapClaims, kid string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	if kid == "" {
		token.Header["kid"] = "test-key"
	} else {
		token.Header["kid"] = kid
	}
	signed, err := token.SignedString(i.key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func baseClaims(issuer string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": issuer, "sub": "user-1", "aud": "krkn-operator",
		"iat": time.Now().Unix(), "exp": time.Now().Add(10 * time.Minute).Unix(),
		"preferred_username": "alice", "email": "alice@example.com",
		"given_name": "Alice", "family_name": "Doe", "groups": []string{"/chaos-team"},
	}
}

func TestNewAccessTokenVerifier(t *testing.T) {
	issuer := newTestOIDCIssuer(t)
	ctx := context.Background()

	t.Run("valid configuration discovers the issuer", func(t *testing.T) {
		v, err := NewAccessTokenVerifier(ctx, "keycloak", issuer.issuer, "krkn-operator", nil)
		if err != nil {
			t.Fatalf("expected success, got %v", err)
		}
		v.CloseIdleConnections()
	})
	t.Run("incomplete configuration fails", func(t *testing.T) {
		if _, err := NewAccessTokenVerifier(ctx, "", issuer.issuer, "krkn-operator", nil); err == nil {
			t.Error("expected error for empty provider ID")
		}
		if _, err := NewAccessTokenVerifier(ctx, "keycloak", "", "krkn-operator", nil); err == nil {
			t.Error("expected error for empty issuer")
		}
		if _, err := NewAccessTokenVerifier(ctx, "keycloak", issuer.issuer, "", nil); err == nil {
			t.Error("expected error for empty audience")
		}
	})
	t.Run("unreachable issuer fails discovery", func(t *testing.T) {
		if _, err := NewAccessTokenVerifier(ctx, "keycloak", "https://issuer.invalid", "krkn-operator", nil); err == nil {
			t.Error("expected discovery error")
		}
	})
}

func TestAccessTokenVerifierVerify(t *testing.T) {
	issuer := newTestOIDCIssuer(t)
	ctx := context.Background()
	verifier, err := NewAccessTokenVerifier(ctx, "keycloak", issuer.issuer, "krkn-operator", nil)
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	t.Cleanup(verifier.CloseIdleConnections)

	t.Run("valid token returns the principal and expiry", func(t *testing.T) {
		exp := time.Now().Add(10 * time.Minute).Unix()
		principal, gotExp, err := verifier.Verify(ctx, issuer.sign(t, baseClaims(issuer.issuer), ""))
		if err != nil {
			t.Fatalf("expected success, got %v", err)
		}
		ident := principal.Identity
		if ident.Provider != "keycloak" || ident.Issuer != issuer.issuer || ident.Subject != "user-1" {
			t.Errorf("unexpected identity: %+v", ident)
		}
		if principal.Username != "alice" || principal.Email != "alice@example.com" {
			t.Errorf("unexpected username/email: %+v", principal)
		}
		if len(principal.Groups) != 1 || principal.Groups[0] != "/chaos-team" {
			t.Errorf("unexpected groups: %v", principal.Groups)
		}
		if gotExp.Unix() != exp {
			t.Errorf("expected expiry %d, got %d", exp, gotExp.Unix())
		}
	})
	t.Run("wrong audience is rejected", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		claims["aud"] = "some-other-service"
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for wrong audience")
		}
	})
	t.Run("missing audience is rejected", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		delete(claims, "aud")
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for missing audience")
		}
	})
	t.Run("expired token is rejected", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		claims["exp"] = time.Now().Add(-time.Minute).Unix()
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for expired token")
		}
	})
	t.Run("not yet valid token is rejected", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		claims["nbf"] = time.Now().Add(time.Hour).Unix()
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for not yet valid token")
		}
	})
	t.Run("wrong issuer is rejected", func(t *testing.T) {
		claims := baseClaims("https://other-issuer.example.com")
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for wrong issuer")
		}
	})
	t.Run("unknown signing key is rejected", func(t *testing.T) {
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, baseClaims(issuer.issuer), "unknown-kid")); err == nil {
			t.Error("expected error for unknown signing key")
		}
	})
	t.Run("unsigned token is rejected", func(t *testing.T) {
		payload := `{"iss":"` + issuer.issuer + `","sub":"user-1","aud":"krkn-operator","exp":` +
			jsonInt(time.Now().Add(time.Minute).Unix()) + `}`
		unsigned := "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + "."
		if _, _, err := verifier.Verify(ctx, unsigned); err == nil {
			t.Error("expected error for unsigned token")
		}
	})
	t.Run("missing subject is rejected", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		delete(claims, "sub")
		if _, _, err := verifier.Verify(ctx, issuer.sign(t, claims, "")); err == nil {
			t.Error("expected error for missing subject")
		}
	})
	t.Run("empty token is rejected", func(t *testing.T) {
		if _, _, err := verifier.Verify(ctx, ""); err == nil {
			t.Error("expected error for empty token")
		}
	})
	t.Run("username falls back to email then subject", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		delete(claims, "preferred_username")
		principal, _, err := verifier.Verify(ctx, issuer.sign(t, claims, ""))
		if err != nil {
			t.Fatalf("expected success, got %v", err)
		}
		if principal.Username != "alice@example.com" {
			t.Errorf("expected email fallback, got %q", principal.Username)
		}
		delete(claims, "email")
		principal, _, err = verifier.Verify(ctx, issuer.sign(t, claims, ""))
		if err != nil {
			t.Fatalf("expected success, got %v", err)
		}
		if principal.Username != "user-1" {
			t.Errorf("expected subject fallback, got %q", principal.Username)
		}
	})
	t.Run("error messages never carry token material", func(t *testing.T) {
		claims := baseClaims(issuer.issuer)
		claims["aud"] = "some-other-service"
		signed := issuer.sign(t, claims, "")
		_, _, err := verifier.Verify(ctx, signed)
		if err == nil {
			t.Fatal("expected error")
		}
		if len(err.Error()) > 200 ||
			(len(err.Error()) >= 20 && len(signed) >= 20 && err.Error()[:20] == signed[:20]) {
			t.Errorf("error message may leak token material: %q", err.Error())
		}
	})
}

// jsonInt renders an integer as JSON for inline claim construction.
func jsonInt(v int64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
