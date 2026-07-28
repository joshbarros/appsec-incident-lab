// Package service contains the application orchestration layer: the
// business workflows that combine the repository, messaging, and
// idempotency primitives.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"github.com/appsec-incident-lab/findings-api/internal/messaging"
	"github.com/appsec-incident-lab/findings-api/internal/middleware"
	"github.com/appsec-incident-lab/findings-api/internal/repository"
	"github.com/appsec-incident-lab/findings-api/internal/telemetry"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ErrInvalidPayload signals a 400.
var ErrInvalidPayload = errors.New("invalid payload")

// ErrConflict signals a 409 (same idempotency key, different payload).
var ErrConflict = errors.New("conflict")

// ErrUnauthenticated signals a 401 (used when middleware is bypassed).
var ErrUnauthenticated = errors.New("unauthenticated")

// CreateFindingInput is the JSON body of POST /api/v1/findings.
type CreateFindingInput struct {
	TenantID           string  `json:"tenant_id"            validate:"required"`
	Scanner            string  `json:"scanner"              validate:"required,min=1,max=64"`
	ExternalID         string  `json:"external_id"          validate:"required,min=1,max=256"`
	Repository         string  `json:"repository"           validate:"required"`
	Application        string  `json:"application"          validate:"required"`
	Environment        string  `json:"environment"          validate:"required,oneof=dev staging prod"`
	Title              string  `json:"title"                validate:"required,min=1,max=512"`
	Description        string  `json:"description"          validate:"required,min=1"`
	Severity           string  `json:"severity"             validate:"required,oneof=critical high medium low informational"`
	CVSSScore          float64 `json:"cvss_score"           validate:"gte=0,lte=10"`
	CWE                string  `json:"cwe"`
	FilePath           string  `json:"file_path"`
	LineNumber         int     `json:"line_number"`
	InternetExposed    bool    `json:"internet_exposed"`
	RepositoryCritical bool    `json:"repository_critical"`
}

// FindingService is the orchestrator.
type FindingService struct {
	repo           *repository.FindingRepo
	outbox         *messaging.OutboxRepo
	audit          *repository.AuditRepo
	rdb            *redis.Client
	validate       *validator.Validate
	exchange       string
	routingCreated string
	idemTTL        time.Duration
	log            *slog.Logger
}

// NewFindingService wires the service dependencies.
func NewFindingService(
	repo *repository.FindingRepo,
	outbox *messaging.OutboxRepo,
	audit *repository.AuditRepo,
	rdb *redis.Client,
	exchange, routingCreated string,
	idemTTL time.Duration,
	log *slog.Logger,
) *FindingService {
	return &FindingService{
		repo:           repo,
		outbox:         outbox,
		audit:          audit,
		rdb:            rdb,
		validate:       validator.New(validator.WithRequiredStructEnabled()),
		exchange:       exchange,
		routingCreated: routingCreated,
		idemTTL:        idemTTL,
		log:            log,
	}
}

// CreateFindingResult is the outcome of an idempotent create call.
type CreateFindingResult struct {
	Finding        *domain.Finding
	Replayed       bool // true when served from idempotency cache or unique-index hit
	IdempotencyHit string
}

// CreateFinding persists a finding, applies idempotency, and enqueues the
// outbox message for asynchronous publication.
func (s *FindingService) CreateFinding(
	ctx context.Context,
	input CreateFindingInput,
	claims *middleware.Claims,
	idempotencyKey, correlationID string,
) (*CreateFindingResult, error) {
	log := telemetry.LoggerFromCtx(ctx)

	// Authorization: tenant must match the claim.
	if claims == nil || claims.TenantID == "" {
		return nil, ErrUnauthenticated
	}
	if input.TenantID != claims.TenantID {
		log.Warn("tenant mismatch", slog.String("claim_tenant", claims.TenantID), slog.String("body_tenant", input.TenantID))
		return nil, ErrUnauthenticated
	}

	// Validation.
	if err := s.validate.Struct(input); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidPayload, err.Error())
	}

	// Idempotency cache lookup (Layer 1).
	if idempotencyKey != "" {
		cached, hit, err := s.idempotencyLookup(ctx, idempotencyKey, input)
		if err != nil {
			if errors.Is(err, ErrConflict) {
				return nil, ErrConflict
			}
			log.Warn("idempotency lookup error", slog.String("error", err.Error()))
		}
		if hit {
			cached.Replayed = true
			cached.IdempotencyHit = idempotencyKey
			return cached, nil
		}
	}

	// Domain construction.
	now := time.Now().UTC()
	severity := domain.Severity(input.Severity)
	f := &domain.Finding{
		ID:                 uuid.NewString(),
		TenantID:           input.TenantID,
		Scanner:            input.Scanner,
		ExternalID:         input.ExternalID,
		Repository:         input.Repository,
		Application:        input.Application,
		Environment:        input.Environment,
		Title:              input.Title,
		Description:        input.Description,
		Severity:           severity,
		CVSSScore:          input.CVSSScore,
		CWE:                input.CWE,
		FilePath:           input.FilePath,
		LineNumber:         input.LineNumber,
		InternetExposed:    input.InternetExposed,
		RepositoryCritical: input.RepositoryCritical,
		Status:             domain.StatusOpen,
		ProcessingStatus:   domain.ProcQueued,
		PriorityScore: domain.ComputePriorityScore(domain.PriorityInputs{
			Severity:           severity,
			CVSSScore:          input.CVSSScore,
			Environment:        input.Environment,
			InternetExposed:    input.InternetExposed,
			RepositoryCritical: input.RepositoryCritical,
		}),
		CreatedAt:         now,
		UpdatedAt:         now,
		CorrelationID:     correlationID,
		SchemaVersion:     1,
		ProcessingVersion: 1,
	}

	// Persist (Layer 2 unique index).
	if err := s.repo.Insert(ctx, f); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			// Find the existing record.
			existing, ferr := s.repo.FindByTenantScannerExternal(ctx, input.TenantID, input.Scanner, input.ExternalID)
			if ferr != nil {
				return nil, fmt.Errorf("find existing: %w", ferr)
			}
			if existing == nil {
				return nil, fmt.Errorf("conflict but no existing record found")
			}
			return &CreateFindingResult{Finding: existing, Replayed: true}, nil
		}
		return nil, err
	}

	// Outbox write (publisher loop will deliver it to RabbitMQ).
	body, err := json.Marshal(map[string]any{
		"event":         "finding.created.v1",
		"schemaVersion": 1,
		"finding":       f,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal outbox body: %w", err)
	}
	outboxMsg := &messaging.OutboxMessage{
		ID:            uuid.NewString(),
		TenantID:      f.TenantID,
		Exchange:      s.exchange,
		RoutingKey:    s.routingCreated,
		Body:          body,
		CorrelationID: correlationID,
		Headers: map[string]any{
			"x-schema-version": int32(1),
			"x-correlation-id": correlationID,
			"x-tenant-id":      f.TenantID,
			"traceparent":      traceparentFromCtx(ctx),
		},
	}
	if err := s.outbox.Insert(ctx, outboxMsg); err != nil {
		log.Error("outbox insert failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("outbox insert: %w", err)
	}

	// Idempotency cache write (best effort).
	if idempotencyKey != "" {
		if err := s.idempotencyStore(ctx, idempotencyKey, input, f.ID); err != nil {
			log.Warn("idempotency store error", slog.String("error", err.Error()))
		}
	}

	// Audit log (best effort).
	if s.audit != nil {
		_ = s.audit.Insert(ctx, &domain.AuditLog{
			TenantID:      f.TenantID,
			Action:        domain.AuditCreateFinding,
			ResourceType:  "finding",
			ResourceID:    f.ID,
			ActorID:       claims.TenantID,
			ActorType:     "tenant",
			After:         f,
			CorrelationID: correlationID,
		})
	}

	log.Info("finding created",
		slog.String("finding_id", f.ID),
		slog.String("tenant_id", f.TenantID),
		slog.String("severity", string(f.Severity)),
		slog.Int("priority_score", f.PriorityScore),
	)

	return &CreateFindingResult{Finding: f}, nil
}

// ListFindings wraps the repo.
func (s *FindingService) ListFindings(ctx context.Context, f repository.ListFilter) ([]domain.Finding, error) {
	return s.repo.List(ctx, f)
}

// GetFinding wraps the repo with tenant scoping.
func (s *FindingService) GetFinding(ctx context.Context, tenantID, id string) (*domain.Finding, error) {
	return s.repo.FindByID(ctx, tenantID, id)
}

// UpdateStatus applies a state transition.
func (s *FindingService) UpdateStatus(ctx context.Context, tenantID, id string, to domain.Status, expectedVersion int, claims *middleware.Claims, correlationID string) error {
	f, err := s.repo.FindByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if f == nil {
		return repository.ErrConflict
	}
	before := f.Status
	if err := s.repo.UpdateStatus(ctx, tenantID, id, to, expectedVersion); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return repository.ErrConflict
		}
		return err
	}
	telemetry.LoggerFromCtx(ctx).Info("finding status updated",
		slog.String("finding_id", id),
		slog.String("tenant_id", tenantID),
		slog.String("new_status", string(to)),
	)
	// Audit log (best effort).
	if s.audit != nil {
		_ = s.audit.Insert(ctx, &domain.AuditLog{
			TenantID:      tenantID,
			Action:        domain.AuditUpdateStatus,
			ResourceType:  "finding",
			ResourceID:    id,
			ActorID:       claims.TenantID,
			ActorType:     "tenant",
			Before:        map[string]string{"status": string(before)},
			After:         map[string]string{"status": string(to)},
			CorrelationID: correlationID,
		})
	}
	return nil
}

// BulkCreateFindings creates multiple findings in a single request.
func (s *FindingService) BulkCreateFindings(ctx context.Context, inputs []CreateFindingInput, claims *middleware.Claims, idempotencyKey, correlationID string) ([]*CreateFindingResult, error) {
	if claims == nil || claims.TenantID == "" {
		return nil, ErrUnauthenticated
	}
	results := make([]*CreateFindingResult, 0, len(inputs))
	auditLogs := make([]*domain.AuditLog, 0, len(inputs))
	for _, input := range inputs {
		result, err := s.CreateFinding(ctx, input, claims, "", correlationID)
		if err != nil {
			// Partial success: return what we have + error details.
			return results, fmt.Errorf("bulk create failed at item %d: %w", len(results), err)
		}
		results = append(results, result)
		if s.audit != nil {
			auditLogs = append(auditLogs, &domain.AuditLog{
				TenantID:      result.Finding.TenantID,
				Action:        domain.AuditBulkCreateFinding,
				ResourceType:  "finding",
				ResourceID:    result.Finding.ID,
				ActorID:       claims.TenantID,
				ActorType:     "tenant",
				After:         result.Finding,
				CorrelationID: correlationID,
			})
		}
	}
	if len(auditLogs) > 0 {
		_ = s.audit.InsertMany(ctx, auditLogs)
	}
	return results, nil
}

// BulkUpdateStatus updates the status of multiple findings.
func (s *FindingService) BulkUpdateStatus(ctx context.Context, tenantID string, ids []string, to domain.Status, claims *middleware.Claims, correlationID string) ([]string, error) {
	if claims == nil || claims.TenantID == "" {
		return nil, ErrUnauthenticated
	}
	updated := make([]string, 0, len(ids))
	auditLogs := make([]*domain.AuditLog, 0, len(ids))
	for _, id := range ids {
		f, err := s.repo.FindByID(ctx, tenantID, id)
		if err != nil {
			continue
		}
		if f == nil {
			continue
		}
		before := f.Status
		if err := s.repo.UpdateStatus(ctx, tenantID, id, to, f.ProcessingVersion); err != nil {
			continue
		}
		updated = append(updated, id)
		if s.audit != nil {
			auditLogs = append(auditLogs, &domain.AuditLog{
				TenantID:      tenantID,
				Action:        domain.AuditBulkUpdateStatus,
				ResourceType:  "finding",
				ResourceID:    id,
				ActorID:       claims.TenantID,
				ActorType:     "tenant",
				Before:        map[string]string{"status": string(before)},
				After:         map[string]string{"status": string(to)},
				CorrelationID: correlationID,
			})
		}
	}
	if len(auditLogs) > 0 {
		_ = s.audit.InsertMany(ctx, auditLogs)
	}
	return updated, nil
}

// ListAuditLogs retrieves audit logs for a tenant.
func (s *FindingService) ListAuditLogs(ctx context.Context, f repository.AuditListFilter) ([]domain.AuditLog, error) {
	if s.audit == nil {
		return nil, nil
	}
	return s.audit.List(ctx, f)
}

// SearchFindings performs full-text and range queries.
func (s *FindingService) SearchFindings(ctx context.Context, f repository.SearchFilter) ([]domain.Finding, int64, error) {
	return s.repo.Search(ctx, f)
}

// AggregateFindings runs aggregation pipelines for analytics.
func (s *FindingService) AggregateFindings(ctx context.Context, tenantID string, fromDate, toDate *time.Time) (*repository.AggregationResult, error) {
	return s.repo.Aggregate(ctx, tenantID, fromDate, toDate)
}

// ---------- Idempotency cache (Redis) ----------

type idemRecord struct {
	Key         string    `json:"key"`
	TenantID    string    `json:"tenant_id"`
	PayloadHash string    `json:"payload_hash"`
	ResourceID  string    `json:"resource_id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *FindingService) idempotencyLookup(ctx context.Context, key string, input CreateFindingInput) (*CreateFindingResult, bool, error) {
	if s.rdb == nil {
		return nil, false, nil
	}
	raw, err := s.rdb.Get(ctx, "idem:"+key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var rec idemRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, false, err
	}
	if rec.TenantID != input.TenantID {
		return nil, false, ErrConflict
	}
	if rec.PayloadHash != hashPayload(input) {
		return nil, false, ErrConflict
	}
	f, err := s.repo.FindByID(ctx, rec.TenantID, rec.ResourceID)
	if err != nil {
		return nil, false, err
	}
	if f == nil {
		// Resource was deleted or never persisted; treat as miss.
		return nil, false, nil
	}
	return &CreateFindingResult{Finding: f}, true, nil
}

func (s *FindingService) idempotencyStore(ctx context.Context, key string, input CreateFindingInput, resourceID string) error {
	if s.rdb == nil {
		return nil
	}
	rec := idemRecord{
		Key:         key,
		TenantID:    input.TenantID,
		PayloadHash: hashPayload(input),
		ResourceID:  resourceID,
		Status:      "stored",
		CreatedAt:   time.Now().UTC(),
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, "idem:"+key, b, s.idemTTL).Err()
}

func hashPayload(input CreateFindingInput) string {
	// Stable serialization: strip tenant since it's already in the key.
	type stable struct {
		Scanner            string  `json:"scanner"`
		ExternalID         string  `json:"external_id"`
		Repository         string  `json:"repository"`
		Application        string  `json:"application"`
		Environment        string  `json:"environment"`
		Title              string  `json:"title"`
		Description        string  `json:"description"`
		Severity           string  `json:"severity"`
		CWE                string  `json:"cwe"`
		FilePath           string  `json:"file_path"`
		CVSSScore          float64 `json:"cvss_score"`
		LineNumber         int     `json:"line_number"`
		InternetExposed    bool    `json:"internet_exposed"`
		RepositoryCritical bool    `json:"repository_critical"`
	}
	b, _ := json.Marshal(stable{
		Scanner:            input.Scanner,
		ExternalID:         input.ExternalID,
		Repository:         input.Repository,
		Application:        input.Application,
		Environment:        input.Environment,
		Title:              input.Title,
		Description:        input.Description,
		Severity:           input.Severity,
		CWE:                input.CWE,
		FilePath:           input.FilePath,
		CVSSScore:          input.CVSSScore,
		LineNumber:         input.LineNumber,
		InternetExposed:    input.InternetExposed,
		RepositoryCritical: input.RepositoryCritical,
	})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func traceparentFromCtx(ctx context.Context) string {
	return traceSpanFromContext(ctx)
}
