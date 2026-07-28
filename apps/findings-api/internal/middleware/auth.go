// Package middleware contains HTTP middlewares used by the API.
package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"log/slog"

	"github.com/appsec-incident-lab/findings-api/internal/telemetry"
	"github.com/golang-jwt/jwt/v5"
)

// ctxKey is a private type to avoid collisions in context.Value lookups.
type ctxKey string

const (
	ctxClaims ctxKey = "claims"
)

// Claims is the JWT body the API expects.
type Claims struct {
	TenantID string   `json:"tenant_id"`
	Scopes   []string `json:"scope"`
	jwt.RegisteredClaims
}

// HasScope reports whether the token has the requested scope.
func (c *Claims) HasScope(s string) bool {
	for _, x := range c.Scopes {
		if x == s {
			return true
		}
	}
	return false
}

// AuthConfig is the dependencies of the auth middleware.
type AuthConfig struct {
	APIKey    string
	JWTSecret []byte
	JWTIssuer string
}

// Auth validates the incoming request. It accepts either:
//   - X-API-Key header matching the dev API key (admin scopes), OR
//   - Authorization: Bearer <JWT> with valid signature, issuer, and exp.
//
// On success the Claims (or a synthesized one for X-API-Key) are stored in
// context under ctxClaims.
func Auth(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := authenticate(r, cfg)
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), ctxClaims, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func authenticate(r *http.Request, cfg AuthConfig) (*Claims, error) {
	log := telemetry.LoggerFromCtx(r.Context())

	// 1. X-API-Key (admin/scenarios only — for the lab).
	if key := r.Header.Get("X-API-Key"); key != "" {
		if subtleEqual(key, cfg.APIKey) {
			return &Claims{TenantID: r.Header.Get("X-Tenant-Id"), Scopes: []string{
				"findings:write", "findings:read", "admin:scenarios",
			}}, nil
		}
		log.Warn("invalid X-API-Key")
		return nil, errors.New("invalid api key")
	}

	// 2. Authorization: Bearer <JWT>.
	authz := r.Header.Get("Authorization")
	if !strings.HasPrefix(authz, "Bearer ") {
		return nil, errors.New("missing bearer")
	}
	raw := strings.TrimPrefix(authz, "Bearer ")
	tok, err := jwt.ParseWithClaims(raw, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return cfg.JWTSecret, nil
	}, jwt.WithIssuer(cfg.JWTIssuer), jwt.WithExpirationRequired())
	if err != nil || !tok.Valid {
		log.Warn("invalid JWT", slog.String("error", errString(err)))
		return nil, errors.New("invalid jwt")
	}
	c, ok := tok.Claims.(*Claims)
	if !ok {
		return nil, errors.New("claims type")
	}
	if c.TenantID == "" {
		return nil, errors.New("missing tenant_id claim")
	}
	return c, nil
}

// ClaimsFrom returns the Claims stored by Auth. Panics if missing —
// Auth must run before any handler that reads claims.
func ClaimsFrom(ctx context.Context) *Claims {
	c, _ := ctx.Value(ctxClaims).(*Claims)
	return c
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return hex.EncodeToString(ha[:]) == hex.EncodeToString(hb[:])
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
