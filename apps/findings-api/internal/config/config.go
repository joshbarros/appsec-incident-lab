// Package config loads runtime configuration from environment variables.
// The API fails fast on startup if a required variable is missing.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime knob for the findings-api service.
type Config struct {
	Env              string        // local | dev | staging | prod
	ServiceName      string        // findings-api
	LogLevel         string        // debug | info | warn | error
	HTTPAddr         string        // ":8080"
	ShutdownTimeout  time.Duration // graceful shutdown deadline
	MongoURI         string
	MongoDatabase    string
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	RabbitURI        string
	RabbitExchange   string
	RabbitRoutingKey string
	OTLPEndpoint     string
	OTLPInsecure     bool
	APIKey           string        // X-API-Key auth fallback
	JWTSecret        string        // HMAC HS256
	JWTIssuer        string        // iss claim
	JWTAudience      string        // aud claim
	IdempotencyTTL   time.Duration // Redis TTL for Idempotency-Key records
	OutboxPollEvery  time.Duration // how often the publisher drains the outbox
	OutboxBatchSize  int           // max messages per drain cycle
}

// Load reads configuration from the process environment. It returns an
// error describing the first missing or invalid variable.
//
// Required: MONGO_URI, REDIS_ADDR, RABBIT_URI, OTLP_ENDPOINT, API_KEY.
func Load() (*Config, error) {
	cfg := &Config{
		Env:              getString("APP_ENV", "local"),
		ServiceName:      getString("APP_SERVICE_NAME", "findings-api"),
		LogLevel:         getString("LOG_LEVEL", "info"),
		HTTPAddr:         getString("HTTP_ADDR", ":8080"),
		ShutdownTimeout:  getDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
		MongoURI:         os.Getenv("MONGO_URI"),
		MongoDatabase:    getString("MONGO_DATABASE", "appsec"),
		RedisAddr:        os.Getenv("REDIS_ADDR"),
		RedisPassword:    os.Getenv("REDIS_PASSWORD"),
		RabbitURI:        os.Getenv("RABBIT_URI"),
		RabbitExchange:   getString("RMQ_EXCHANGE", "appsec.findings"),
		RabbitRoutingKey: getString("RMQ_ROUTING_CREATED", "finding.created.v1"),
		OTLPEndpoint:     os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		OTLPInsecure:     getBool("OTEL_EXPORTER_OTLP_INSECURE", true),
		APIKey:           os.Getenv("API_KEY"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		JWTIssuer:        getString("JWT_ISSUER", "appsec-incident-lab"),
		JWTAudience:      getString("JWT_AUDIENCE", "findings-api"),
		IdempotencyTTL:   getDuration("IDEMPOTENCY_TTL", 24*time.Hour),
		OutboxPollEvery:  getDuration("OUTBOX_POLL_EVERY", 1*time.Second),
		OutboxBatchSize:  getInt("OUTBOX_BATCH_SIZE", 50),
		RedisDB:          getInt("REDIS_DB", 0),
	}

	missing := []string{}
	if cfg.MongoURI == "" {
		missing = append(missing, "MONGO_URI")
	}
	if cfg.RedisAddr == "" {
		missing = append(missing, "REDIS_ADDR")
	}
	if cfg.RabbitURI == "" {
		missing = append(missing, "RABBIT_URI")
	}
	if cfg.OTLPEndpoint == "" {
		missing = append(missing, "OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	if cfg.APIKey == "" {
		missing = append(missing, "API_KEY")
	}
	if cfg.JWTSecret == "" {
		missing = append(missing, "JWT_SECRET")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env vars: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func getString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func getDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

// ErrInvalidConfig is returned by Load when configuration is invalid.
var ErrInvalidConfig = errors.New("invalid configuration")
