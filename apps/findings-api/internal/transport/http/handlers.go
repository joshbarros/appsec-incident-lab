// Package httpapi implements the HTTP transport for the findings service.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"github.com/appsec-incident-lab/findings-api/internal/messaging"
	"github.com/appsec-incident-lab/findings-api/internal/middleware"
	"github.com/appsec-incident-lab/findings-api/internal/repository"
	"github.com/appsec-incident-lab/findings-api/internal/service"
	"github.com/appsec-incident-lab/findings-api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// API is the dependency container for HTTP handlers.
type API struct {
	Service         *service.FindingService
	WebhookService  *service.WebhookService
	Mongo           *mongo.Client
	Redis           *redis.Client
	Rabbit          *messaging.RabbitConn
	Log             *slog.Logger
	Metrics         *telemetry.Metrics
	RateLimiter     *middleware.RateLimiter
	CircuitBreaker  *middleware.CircuitBreaker
	SSEHub          *middleware.SSEHub
}

// Router returns a fully configured chi router.
func (a *API) Router() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recovery)
	r.Use(middleware.Logging(a.Log))
	// OTel HTTP wrapping is done at the top-level handler (see main.go).

	// Public health, metrics, and docs — no auth.
	r.Get("/health/live", a.healthLive)
	r.Get("/health/ready", a.healthReady)
	r.Handle("/metrics", promhttp.Handler())
	r.Get("/docs/openapi.yml", a.openAPISpecHandler)

	// Authenticated routes with rate limiting and circuit breaker.
	r.Route("/api/v1", func(r chi.Router) {
		if a.RateLimiter != nil {
			r.Use(a.RateLimiter.Limit)
		}
		if a.CircuitBreaker != nil {
			r.Use(a.CircuitBreaker.Wrap)
		}
		// In Phase 5 we wire JWT; for now use X-API-Key + X-Tenant-Id.
		// AuthConfig holds both modes so we can layer them in.
		r.Use(middleware.Auth(middleware.AuthConfig{
			APIKey:    apiKeyFromEnv(),
			JWTSecret: []byte(jwtSecretFromEnv()),
			JWTIssuer: jwtIssuerFromEnv(),
		}))
		r.Post("/findings", a.createFinding)
		r.Get("/findings", a.listFindings)
		r.Get("/findings/search", a.searchFindings)
		r.Get("/findings/aggregate", a.aggregateFindings)
		r.Get("/findings/export", a.exportFindingsCSV)
		r.Get("/findings/{id}", a.getFinding)
		r.Patch("/findings/{id}/status", a.patchStatus)
		r.Post("/findings/bulk", a.bulkCreateFindings)
		r.Patch("/findings/bulk/status", a.bulkUpdateStatus)
		r.Get("/audit-logs", a.listAuditLogs)
		r.Post("/webhooks", a.createWebhook)
		r.Get("/webhooks", a.listWebhooks)
		r.Get("/webhooks/{id}", a.getWebhook)
		r.Delete("/webhooks/{id}", a.deleteWebhook)
		r.Get("/webhooks/{id}/deliveries", a.listWebhookDeliveries)
		r.Post("/admin/scenarios/slow-processing", a.adminScenarioSlowProcessing)
		r.Post("/admin/scenarios/processing-failure", a.adminScenarioProcessingFailure)
	})

	// SSE streaming endpoint — no auth for simplicity in the lab.
	if a.SSEHub != nil {
		r.Get("/api/v1/findings/stream", a.SSEHub.Handler(r).ServeHTTP)
	}

	return r
}

// ---------- Health ----------

func (a *API) healthLive(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) healthReady(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{
		"mongodb":  "down",
		"redis":    "down",
		"rabbitmq": "down",
	}
	overall := http.StatusOK
	if err := a.Mongo.Ping(r.Context(), nil); err == nil {
		checks["mongodb"] = "up"
		a.Metrics.DependencyHealth.WithLabelValues("mongodb").Set(1)
	} else {
		a.Metrics.DependencyHealth.WithLabelValues("mongodb").Set(0)
		overall = http.StatusServiceUnavailable
	}
	if a.Redis != nil {
		if err := a.Redis.Ping(r.Context()).Err(); err == nil {
			checks["redis"] = "up"
			a.Metrics.DependencyHealth.WithLabelValues("redis").Set(1)
		} else {
			a.Metrics.DependencyHealth.WithLabelValues("redis").Set(0)
			overall = http.StatusServiceUnavailable
		}
	}
	if a.Rabbit != nil && a.Rabbit.IsReady() {
		checks["rabbitmq"] = "up"
		a.Metrics.DependencyHealth.WithLabelValues("rabbitmq").Set(1)
	} else {
		a.Metrics.DependencyHealth.WithLabelValues("rabbitmq").Set(0)
		overall = http.StatusServiceUnavailable
	}
	if overall != http.StatusOK {
		a.Metrics.ReadinessFailures.Inc()
	}
	writeJSON(w, overall, map[string]any{"status": statusLabel(overall), "checks": checks})
}

func statusLabel(code int) string {
	if code == http.StatusOK {
		return "ok"
	}
	return "degraded"
}

// ---------- Handlers ----------

func (a *API) createFinding(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	cid := middleware.CorrelationFromCtx(ctx)

	var input service.CreateFindingInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON", err.Error(), cid)
		return
	}
	idemKey := r.Header.Get("Idempotency-Key")

	result, err := a.Service.CreateFinding(ctx, input, claims, idemKey, cid)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidPayload):
			writeProblem(w, http.StatusBadRequest, "validation failed", err.Error(), cid)
		case errors.Is(err, service.ErrUnauthenticated):
			writeProblem(w, http.StatusUnauthorized, "unauthenticated", "tenant mismatch", cid)
		case errors.Is(err, service.ErrConflict):
			writeProblem(w, http.StatusConflict, "idempotency conflict", "Idempotency-Key reused with different payload", cid)
		default:
			a.Log.Error("create finding failed", slog.String("error", err.Error()), slog.String("correlation_id", cid))
			writeProblem(w, http.StatusInternalServerError, "internal error", "see server logs", cid)
		}
		return
	}

	a.Metrics.FindingsCreated.WithLabelValues(string(result.Finding.Severity), result.Finding.Scanner).Inc()
	if result.Replayed {
		a.Metrics.FindingsDuplicate.WithLabelValues("replay").Inc()
	}

	// 202 Accepted — async processing.
	w.Header().Set("Location", "/api/v1/findings/"+result.Finding.ID)
	if result.Replayed {
		writeJSON(w, http.StatusOK, result.Finding)
		return
	}
	writeJSON(w, http.StatusAccepted, result.Finding)

	// Broadcast to SSE clients.
	if a.SSEHub != nil {
		a.SSEHub.Broadcast(result.Finding)
	}

	// Deliver webhook events.
	if a.WebhookService != nil {
		_ = a.WebhookService.DeliverEvent(ctx, claims.TenantID, "finding.created", result.Finding)
	}
}

func (a *API) listFindings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	skip, _ := strconv.Atoi(q.Get("skip"))
	if limit > 200 {
		limit = 200
	}

	out, err := a.Service.ListFindings(ctx, repository.ListFilter{
		TenantID:         claims.TenantID,
		Severity:         q.Get("severity"),
		Status:           q.Get("status"),
		ProcessingStatus: q.Get("processing_status"),
		Scanner:          q.Get("scanner"),
		Limit:            int64(limit),
		Skip:             int64(skip),
	})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "list failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "count": len(out)})
}

func (a *API) getFinding(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	id := chi.URLParam(r, "id")
	f, err := a.Service.GetFinding(ctx, claims.TenantID, id)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "get failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	if f == nil {
		// 404 without leaking existence across tenants.
		writeProblem(w, http.StatusNotFound, "not found", "finding not found", middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (a *API) patchStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	id := chi.URLParam(r, "id")

	var body struct {
		Status          string `json:"status"`
		ExpectedVersion int    `json:"expected_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	to := domain.Status(body.Status)
	f, err := a.Service.GetFinding(ctx, claims.TenantID, id)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "lookup failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	if f == nil {
		writeProblem(w, http.StatusNotFound, "not found", "finding not found", middleware.CorrelationFromCtx(ctx))
		return
	}
	if err := a.Service.UpdateStatus(ctx, claims.TenantID, id, to, body.ExpectedVersion, claims, middleware.CorrelationFromCtx(ctx)); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			writeProblem(w, http.StatusConflict, "version mismatch", "retry with current processing_version", middleware.CorrelationFromCtx(ctx))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "update failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	a.Log.Info("status transition",
		slog.String("finding_id", id),
		slog.String("tenant_id", claims.TenantID),
		slog.String("from", string(f.Status)),
		slog.String("to", string(to)),
		slog.String("correlation_id", middleware.CorrelationFromCtx(ctx)),
	)
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": string(to)})
}

func (a *API) bulkCreateFindings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	cid := middleware.CorrelationFromCtx(ctx)

	var inputs []service.CreateFindingInput
	if err := json.NewDecoder(r.Body).Decode(&inputs); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON", err.Error(), cid)
		return
	}
	if len(inputs) == 0 {
		writeProblem(w, http.StatusBadRequest, "empty batch", "provide at least one finding", cid)
		return
	}
	if len(inputs) > 100 {
		writeProblem(w, http.StatusBadRequest, "batch too large", "max 100 findings per batch", cid)
		return
	}

	results, err := a.Service.BulkCreateFindings(ctx, inputs, claims, "", cid)
	if err != nil {
		a.Log.Error("bulk create failed", slog.String("error", err.Error()), slog.String("correlation_id", cid))
		writeProblem(w, http.StatusInternalServerError, "bulk create failed", err.Error(), cid)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"created": len(results),
		"items":   results,
	})
}

func (a *API) bulkUpdateStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	cid := middleware.CorrelationFromCtx(ctx)

	var body struct {
		IDs    []string `json:"ids"`
		Status string   `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON", err.Error(), cid)
		return
	}
	if len(body.IDs) == 0 {
		writeProblem(w, http.StatusBadRequest, "empty batch", "provide at least one id", cid)
		return
	}
	if len(body.IDs) > 100 {
		writeProblem(w, http.StatusBadRequest, "batch too large", "max 100 ids per batch", cid)
		return
	}

	to := domain.Status(body.Status)
	updated, err := a.Service.BulkUpdateStatus(ctx, claims.TenantID, body.IDs, to, claims, cid)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "bulk update failed", err.Error(), cid)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"updated": len(updated),
		"ids":     updated,
	})
}

func (a *API) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	skip, _ := strconv.Atoi(q.Get("skip"))
	if limit > 200 {
		limit = 200
	}

	out, err := a.Service.ListAuditLogs(ctx, repository.AuditListFilter{
		TenantID:   claims.TenantID,
		Action:     q.Get("action"),
		ResourceID: q.Get("resource_id"),
		ActorID:    q.Get("actor_id"),
		Limit:      int64(limit),
		Skip:       int64(skip),
	})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "audit log query failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "count": len(out)})
}

func (a *API) searchFindings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	skip, _ := strconv.Atoi(q.Get("skip"))
	if limit > 200 {
		limit = 200
	}

	var fromDate, toDate *time.Time
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			fromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			toDate = &t
		}
	}

	out, total, err := a.Service.SearchFindings(ctx, repository.SearchFilter{
		TenantID: claims.TenantID,
		Query:    q.Get("q"),
		Severity: q.Get("severity"),
		Status:   q.Get("status"),
		Scanner:  q.Get("scanner"),
		CWE:      q.Get("cwe"),
		FromDate: fromDate,
		ToDate:   toDate,
		Limit:    int64(limit),
		Skip:     int64(skip),
	})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "search failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "count": len(out)})
}

func (a *API) aggregateFindings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	q := r.URL.Query()

	var fromDate, toDate *time.Time
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			fromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			toDate = &t
		}
	}

	result, err := a.Service.AggregateFindings(ctx, claims.TenantID, fromDate, toDate)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "aggregation failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) exportFindingsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit > 10000 {
		limit = 10000
	}
	if limit <= 0 {
		limit = 1000
	}

	out, _, err := a.Service.SearchFindings(ctx, repository.SearchFilter{
		TenantID: claims.TenantID,
		Query:    q.Get("q"),
		Severity: q.Get("severity"),
		Status:   q.Get("status"),
		Scanner:  q.Get("scanner"),
		Limit:    int64(limit),
	})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "export failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=findings.csv")
	w.WriteHeader(http.StatusOK)

	// CSV header.
	w.Write([]byte("id,tenant_id,scanner,external_id,repository,application,environment,title,description,severity,cvss_score,cwe,file_path,line_number,status,priority_score,processing_status,created_at,updated_at\n"))

	for _, f := range out {
		line := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%q,%q,%s,%.1f,%s,%s,%d,%s,%d,%s,%s,%s\n",
			f.ID, f.TenantID, f.Scanner, f.ExternalID, f.Repository, f.Application,
			f.Environment, f.Title, f.Description, f.Severity, f.CVSSScore,
			f.CWE, f.FilePath, f.LineNumber, f.Status, f.PriorityScore,
			f.ProcessingStatus, f.CreatedAt.Format(time.RFC3339), f.UpdatedAt.Format(time.RFC3339),
		)
		w.Write([]byte(line))
	}
}

// ---------- Webhook handlers ----------

func (a *API) createWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	cid := middleware.CorrelationFromCtx(ctx)

	var body struct {
		URL    string   `json:"url"`
		Secret string   `json:"secret"`
		Events []string `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON", err.Error(), cid)
		return
	}
	if body.URL == "" || len(body.Events) == 0 {
		writeProblem(w, http.StatusBadRequest, "missing fields", "url and events are required", cid)
		return
	}

	webhook, err := a.WebhookService.CreateWebhook(ctx, claims.TenantID, body.URL, body.Secret, body.Events)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "create webhook failed", err.Error(), cid)
		return
	}
	writeJSON(w, http.StatusCreated, webhook)
}

func (a *API) listWebhooks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)

	webhooks, err := a.WebhookService.ListWebhooks(ctx, claims.TenantID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "list webhooks failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": webhooks, "count": len(webhooks)})
}

func (a *API) getWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	id := chi.URLParam(r, "id")

	webhook, err := a.WebhookService.GetWebhook(ctx, claims.TenantID, id)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "get webhook failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	if webhook == nil {
		writeProblem(w, http.StatusNotFound, "not found", "webhook not found", middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, webhook)
}

func (a *API) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := middleware.ClaimsFrom(ctx)
	id := chi.URLParam(r, "id")

	if err := a.WebhookService.DeleteWebhook(ctx, claims.TenantID, id); err != nil {
		writeProblem(w, http.StatusInternalServerError, "delete webhook failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (a *API) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	deliveries, err := a.WebhookService.ListDeliveries(ctx, id, 50)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "list deliveries failed", err.Error(), middleware.CorrelationFromCtx(ctx))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": deliveries, "count": len(deliveries)})
}

// ---------- Admin scenarios (Phase 3 stub; expanded Phase 5) ----------

func (a *API) adminScenarioSlowProcessing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusAccepted, map[string]string{
		"scenario":  "slow-processing",
		"hint":      "set WORKER_PROCESSING_DELAY_MS in worker env",
		"id":        uuid.NewString(),
		"appliedAt": time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *API) adminScenarioProcessingFailure(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusAccepted, map[string]string{
		"scenario":  "processing-failure",
		"hint":      "set WORKER_FAILURE_RATE in worker env",
		"id":        uuid.NewString(),
		"appliedAt": time.Now().UTC().Format(time.RFC3339),
	})
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func writeProblem(w http.ResponseWriter, code int, title, detail, correlationID string) {
	writeJSON(w, code, map[string]any{
		"type":          "about:blank",
		"title":         title,
		"status":        code,
		"detail":        detail,
		"correlationId": correlationID,
		"timestamp":     time.Now().UTC().Format(time.RFC3339),
	})
}

func apiKeyFromEnv() string    { return getEnv("API_KEY", "") }
func jwtSecretFromEnv() string { return getEnv("JWT_SECRET", "") }
func jwtIssuerFromEnv() string { return getEnv("JWT_ISSUER", "appsec-incident-lab") }

func getEnv(key, def string) string {
	if v := readEnv(key); v != "" {
		return v
	}
	return def
}

func readEnv(key string) string {
	// Tiny indirection so tests can override via package var.
	return envGetter(key)
}

var envGetter = func(key string) string {
	// Wrapped so tests can substitute.
	return osGetenv(key)
}

// osGetenv delegates to os.Getenv but keeps the dependency isolated
// for future fakes.
var osGetenv = func(key string) string {
	return getOSEnv(key)
}

// fmt import is used by other helpers in this package; suppress unused.
var _ = fmt.Sprintf
