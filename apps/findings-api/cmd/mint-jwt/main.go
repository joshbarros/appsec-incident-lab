// Command mint-jwt mints a short-lived HS256 JWT for the dev API.
//
// Usage:
//
//	JWT_SECRET=... JWT_ISSUER=... go run ./cmd/mint-jwt \
//	  --tenant acme-corp --scope findings:read --scope findings:write --ttl 1h
//
// Defaults: --ttl=1h, --scope=findings:read,findings:write.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type claims struct {
	TenantID string   `json:"tenant_id"`
	Scope    []string `json:"scope"`
	jwt.RegisteredClaims
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mint-jwt:", err)
		os.Exit(1)
	}
}

func run() error {
	tenant := flag.String("tenant", "", "tenant_id claim (required)")
	scopes := flag.String("scope", "findings:read,findings:write", "comma-separated scopes")
	ttl := flag.Duration("ttl", time.Hour, "token lifetime")
	flag.Parse()

	if *tenant == "" {
		return fmt.Errorf("--tenant is required")
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return fmt.Errorf("JWT_SECRET env var is required")
	}
	issuer := os.Getenv("JWT_ISSUER")
	if issuer == "" {
		issuer = "appsec-incident-lab"
	}

	scopeList := strings.Split(*scopes, ",")
	for i := range scopeList {
		scopeList[i] = strings.TrimSpace(scopeList[i])
	}

	c := claims{
		TenantID: *tenant,
		Scope:    scopeList,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   *tenant,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(*ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, &c)
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		return err
	}
	fmt.Println(signed)
	return nil
}
