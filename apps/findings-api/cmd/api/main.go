// Command api is the HTTP entrypoint for the findings-api service.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/config"
	"github.com/appsec-incident-lab/findings-api/internal/messaging"
	"github.com/appsec-incident-lab/findings-api/internal/middleware"
	"github.com/appsec-incident-lab/findings-api/internal/repository"
	"github.com/appsec-incident-lab/findings-api/internal/service"
	"github.com/appsec-incident-lab/findings-api/internal/telemetry"
	httpapi "github.com/appsec-incident-lab/findings-api/internal/transport/http"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	mongoOpts "go.mongodb.org/mongo-driver/v2/mongo/options"
)

func main() {
	if err := run(); err != nil {
		// At this point the logger may not exist; print and exit.
		_, _ = os.Stderr.WriteString("fatal: " + err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := telemetry.NewLogger(cfg.ServiceName, cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)
	log.Info("starting", slog.String("addr", cfg.HTTPAddr))

	rootCtx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// OpenTelemetry.
	otelShutdown, err := telemetry.InitTracer(rootCtx, telemetry.OTelConfig{
		ServiceName:    cfg.ServiceName,
		ServiceVersion: "0.1.0",
		Env:            cfg.Env,
		Endpoint:       cfg.OTLPEndpoint,
		Insecure:       cfg.OTLPInsecure,
	})
	if err != nil {
		log.Warn("OTel init failed", slog.String("error", err.Error()))
	} else {
		defer func() { _ = otelShutdown(context.Background()) }()
	}

	// MongoDB.
	mongoCtx, mongoCancel := context.WithTimeout(rootCtx, 10*time.Second)
	defer mongoCancel()
	mc, err := mongo.Connect(mongoOpts.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return err
	}
	if err := mc.Ping(mongoCtx, nil); err != nil {
		return err
	}
	defer func() { _ = mc.Disconnect(context.Background()) }()
	db := mc.Database(cfg.MongoDatabase)

	findingRepo, err := repository.NewFindingRepo(mongoCtx, db)
	if err != nil {
		return err
	}
	outboxRepo, err := messaging.NewOutboxRepo(mongoCtx, db)
	if err != nil {
		return err
	}

	// Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := rdb.Ping(rootCtx).Err(); err != nil {
		log.Warn("redis ping failed", slog.String("error", err.Error()))
	}
	defer func() { _ = rdb.Close() }()

	// RabbitMQ.
	rabbit, err := messaging.NewRabbitConn(rootCtx, cfg.RabbitURI)
	if err != nil {
		log.Warn("rabbitmq connect failed", slog.String("error", err.Error()))
	}
	if rabbit != nil {
		defer func() { _ = rabbit.Close() }()
	}

	// Audit repository.
	auditRepo, err := repository.NewAuditRepo(mongoCtx, db)
	if err != nil {
		return err
	}

	// Outbox publisher.
	svc := service.NewFindingService(findingRepo, outboxRepo, auditRepo, rdb,
		cfg.RabbitExchange, cfg.RabbitRoutingKey, cfg.IdempotencyTTL, log)
	publisher := messaging.NewPublisher(outboxRepo, rabbit, cfg.OutboxPollEvery, cfg.OutboxBatchSize)
	publisherCtx, publisherCancel := context.WithCancel(rootCtx)
	defer publisherCancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := publisher.Run(publisherCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("publisher terminated", slog.String("error", err.Error()))
		}
	}()

	// Webhook repository and service.
	webhookRepo, err := repository.NewWebhookRepo(mongoCtx, db)
	if err != nil {
		return err
	}
	webhookSvc := service.NewWebhookService(webhookRepo, log)

	// HTTP server.
	rateLimiter := middleware.NewRateLimiter(10, 20) // 10 rps, burst 20
	circuitBreaker := middleware.NewCircuitBreaker(5, 3, 30*time.Second) // trip after 5 failures, close after 3 successes, 30s timeout

	api := &httpapi.API{
		Service:        svc,
		WebhookService: webhookSvc,
		Mongo:          mc,
		Redis:          rdb,
		Rabbit:         rabbit,
		Log:            log,
		Metrics:        telemetry.NewMetrics(cfg.ServiceName),
		RateLimiter:    rateLimiter,
		CircuitBreaker: circuitBreaker,
		SSEHub:         middleware.NewSSEHub(log),
	}
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           withRequestMetrics(api.Router(), api.Metrics),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return err
		}
	case <-rootCtx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	publisherCancel()
	wg.Wait()
	log.Info("stopped")
	return nil
}

// withRequestMetrics wraps the router to record Prometheus HTTP metrics.
func withRequestMetrics(h http.Handler, m *telemetry.Metrics) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m.HTTPInFlight.Inc()
		defer m.HTTPInFlight.Dec()
		rw := &metricsRecorder{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(rw, r)
		endpoint := normalizeEndpoint(r.URL.Path)
		m.HTTPRequestsTotal.WithLabelValues(r.Method, endpoint, strconvI(rw.status)).Inc()
		m.HTTPRequestDuration.WithLabelValues(r.Method, endpoint, strconvI(rw.status)).Observe(time.Since(start).Seconds())
	})
}

type metricsRecorder struct {
	http.ResponseWriter
	status int
}

func (m *metricsRecorder) WriteHeader(code int) {
	m.status = code
	m.ResponseWriter.WriteHeader(code)
}

// normalizeEndpoint collapses IDs in the URL to avoid label cardinality blow-up.
func normalizeEndpoint(path string) string {
	// /api/v1/findings/{id} -> /api/v1/findings/_id
	// /api/v1/findings/{id}/status -> /api/v1/findings/_id/status
	switch {
	case len(path) >= len("/api/v1/findings/") && path[:len("/api/v1/findings/")] == "/api/v1/findings/":
		rest := path[len("/api/v1/findings/"):]
		// Find the next slash.
		for i := 0; i < len(rest); i++ {
			if rest[i] == '/' {
				return "/api/v1/findings/_id" + rest[i:]
			}
		}
		return "/api/v1/findings/_id"
	}
	return path
}

// strconvI is a tiny helper to keep the import set small.
func strconvI(i int) string {
	// Avoid importing strconv in main.go just for this.
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	buf := [20]byte{}
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = digits[i%10]
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
