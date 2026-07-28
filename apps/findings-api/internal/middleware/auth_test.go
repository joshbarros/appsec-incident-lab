// Unit tests for the auth middleware: API-key path, JWT path, edge cases.
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func newCtx() (*httptest.ResponseRecorder, *http.Request) {
	return httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil)
}

func okHandler(c *Claims) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c == nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}

func mintToken(t *testing.T, secret []byte, claims Claims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)
	s, err := tok.SignedString(secret)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func TestAuth_RejectsNoAuth(t *testing.T) {
	cfg := AuthConfig{APIKey: "k", JWTSecret: []byte("s"), JWTIssuer: "i"}
	w, r := newCtx()
	Auth(cfg)(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuth_AcceptsAPIKey(t *testing.T) {
	cfg := AuthConfig{APIKey: "the-key", JWTSecret: []byte("s"), JWTIssuer: "i"}
	w, r := newCtx()
	r.Header.Set("X-API-Key", "the-key")
	r.Header.Set("X-Tenant-Id", "tenant-A")
	var seen *Claims
	h := Auth(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = ClaimsFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if seen == nil || seen.TenantID != "tenant-A" {
		t.Fatalf("claims not propagated: %+v", seen)
	}
	if !seen.HasScope("findings:write") || !seen.HasScope("admin:scenarios") {
		t.Fatalf("api-key claims should include all scopes, got %v", seen.Scopes)
	}
}

func TestAuth_RejectsBadAPIKey(t *testing.T) {
	cfg := AuthConfig{APIKey: "the-key", JWTSecret: []byte("s"), JWTIssuer: "i"}
	w, r := newCtx()
	r.Header.Set("X-API-Key", "wrong")
	Auth(cfg)(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuth_AcceptsValidJWT(t *testing.T) {
	secret := []byte("super-secret")
	claims := Claims{
		TenantID: "tenant-B",
		Scopes:   []string{"findings:read", "findings:write"},
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "appsec-incident-lab",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := mintToken(t, secret, claims)

	w, r := newCtx()
	r.Header.Set("Authorization", "Bearer "+tok)
	var seen *Claims
	h := Auth(AuthConfig{APIKey: "k", JWTSecret: secret, JWTIssuer: "appsec-incident-lab"})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = ClaimsFrom(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if seen == nil || seen.TenantID != "tenant-B" {
		t.Fatalf("tenant not propagated: %+v", seen)
	}
	if !seen.HasScope("findings:write") {
		t.Fatalf("scope missing")
	}
}

func TestAuth_RejectsExpiredJWT(t *testing.T) {
	secret := []byte("super-secret")
	claims := Claims{
		TenantID: "tenant-B",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "appsec-incident-lab",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}
	tok := mintToken(t, secret, claims)
	w, r := newCtx()
	r.Header.Set("Authorization", "Bearer "+tok)
	Auth(AuthConfig{APIKey: "k", JWTSecret: secret, JWTIssuer: "appsec-incident-lab"})(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuth_RejectsWrongIssuer(t *testing.T) {
	secret := []byte("super-secret")
	claims := Claims{
		TenantID: "tenant-B",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "evil-issuer",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := mintToken(t, secret, claims)
	w, r := newCtx()
	r.Header.Set("Authorization", "Bearer "+tok)
	Auth(AuthConfig{APIKey: "k", JWTSecret: secret, JWTIssuer: "appsec-incident-lab"})(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuth_RejectsJWTWithoutTenant(t *testing.T) {
	secret := []byte("super-secret")
	claims := Claims{
		// TenantID intentionally empty
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "appsec-incident-lab",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := mintToken(t, secret, claims)
	w, r := newCtx()
	r.Header.Set("Authorization", "Bearer "+tok)
	Auth(AuthConfig{APIKey: "k", JWTSecret: secret, JWTIssuer: "appsec-incident-lab"})(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuth_RejectsTamperedJWT(t *testing.T) {
	secret := []byte("super-secret")
	claims := Claims{
		TenantID: "tenant-B",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "appsec-incident-lab",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := mintToken(t, secret, claims)
	// Flip one char in the signature.
	bad := tok[:len(tok)-2] + "AA"

	w, r := newCtx()
	r.Header.Set("Authorization", "Bearer "+bad)
	Auth(AuthConfig{APIKey: "k", JWTSecret: secret, JWTIssuer: "appsec-incident-lab"})(okHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}
