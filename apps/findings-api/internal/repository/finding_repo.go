// Package repository contains persistence adapters.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrConflict signals a unique-index violation when persisting a finding
// that already exists for the same (tenant_id, scanner, external_id).
var ErrConflict = errors.New("finding already exists")

// FindingRepo persists and retrieves Finding documents.
type FindingRepo struct {
	coll *mongo.Collection
}

// NewFindingRepo wires a Mongo collection and ensures required indexes.
func NewFindingRepo(ctx context.Context, db *mongo.Database) (*FindingRepo, error) {
	coll := db.Collection("findings")
	r := &FindingRepo{coll: coll}

	// Unique index on (tenant_id, scanner, external_id) — Layer 2 idempotency.
	_, err := coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "tenant_id", Value: 1},
				{Key: "scanner", Value: 1},
				{Key: "external_id", Value: 1},
			},
			Options: options.Index().SetUnique(true).SetName("uniq_tenant_scanner_external"),
		},
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("tenant_created"),
		},
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "processing_status", Value: 1}},
			Options: options.Index().SetName("tenant_proc_status"),
		},
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// Insert creates a new finding. Returns ErrConflict on a unique-index
// violation, with the existing record populated in existingOut.
func (r *FindingRepo) Insert(ctx context.Context, f *domain.Finding) error {
	_, err := r.coll.InsertOne(ctx, f)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrConflict
		}
		return err
	}
	return nil
}

// FindByID retrieves a finding scoped to a tenant. Returns (nil, nil) if not found.
func (r *FindingRepo) FindByID(ctx context.Context, tenantID, id string) (*domain.Finding, error) {
	var f domain.Finding
	err := r.coll.FindOne(ctx, bson.M{"_id": id, "tenant_id": tenantID}).Decode(&f)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}
	return &f, nil
}

// FindByTenantScannerExternal is used to fetch the existing record on a conflict.
func (r *FindingRepo) FindByTenantScannerExternal(ctx context.Context, tenantID, scanner, externalID string) (*domain.Finding, error) {
	var f domain.Finding
	err := r.coll.FindOne(ctx, bson.M{
		"tenant_id":   tenantID,
		"scanner":     scanner,
		"external_id": externalID,
	}).Decode(&f)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}
	return &f, nil
}

// ListFilter narrows a list query.
type ListFilter struct {
	TenantID         string
	Severity         string
	Status           string
	ProcessingStatus string
	Scanner          string
	Limit            int64
	Skip             int64
}

// List returns findings for a tenant with optional filters.
func (r *FindingRepo) List(ctx context.Context, f ListFilter) ([]domain.Finding, error) {
	filter := bson.M{"tenant_id": f.TenantID}
	if f.Severity != "" {
		filter["severity"] = f.Severity
	}
	if f.Status != "" {
		filter["status"] = f.Status
	}
	if f.ProcessingStatus != "" {
		filter["processing_status"] = f.ProcessingStatus
	}
	if f.Scanner != "" {
		filter["scanner"] = f.Scanner
	}
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetLimit(limit).
		SetSkip(f.Skip)

	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Finding
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateStatus applies a tenant-scoped status change with optimistic concurrency.
func (r *FindingRepo) UpdateStatus(ctx context.Context, tenantID, id string, newStatus domain.Status, expectedVersion int) error {
	now := time.Now().UTC()
	res, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": id, "tenant_id": tenantID, "processing_version": expectedVersion},
		bson.M{
			"$set": bson.M{"status": newStatus, "updated_at": now},
			"$inc": bson.M{"processing_version": 1},
		},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		// Either the doc doesn't exist (tenant mismatch) or the version moved.
		return mongo.ErrNoDocuments
	}
	return nil
}

// SearchFilter supports full-text and range queries.
type SearchFilter struct {
	TenantID    string
	Query       string // full-text search across title, description, remediation
	Severity    string
	Status      string
	Scanner     string
	CWE         string
	FromDate    *time.Time
	ToDate      *time.Time
	Limit       int64
	Skip        int64
}

// Search performs full-text and range queries.
func (r *FindingRepo) Search(ctx context.Context, f SearchFilter) ([]domain.Finding, int64, error) {
	filter := bson.M{"tenant_id": f.TenantID}
	if f.Severity != "" {
		filter["severity"] = f.Severity
	}
	if f.Status != "" {
		filter["status"] = f.Status
	}
	if f.Scanner != "" {
		filter["scanner"] = f.Scanner
	}
	if f.CWE != "" {
		filter["cwe"] = f.CWE
	}
	if f.FromDate != nil || f.ToDate != nil {
		dateFilter := bson.M{}
		if f.FromDate != nil {
			dateFilter["$gte"] = *f.FromDate
		}
		if f.ToDate != nil {
			dateFilter["$lte"] = *f.ToDate
		}
		filter["created_at"] = dateFilter
	}
	if f.Query != "" {
		filter["$or"] = []bson.M{
			{"title": bson.M{"$regex": f.Query, "$options": "i"}},
			{"description": bson.M{"$regex": f.Query, "$options": "i"}},
			{"remediation_guidance": bson.M{"$regex": f.Query, "$options": "i"}},
		}
	}

	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	total, err := r.coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetLimit(limit).
		SetSkip(f.Skip)

	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var out []domain.Finding
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// AggregationResult holds computed metrics.
type AggregationResult struct {
	SeverityDistribution []struct {
		Severity string `bson:"_id" json:"severity"`
		Count    int64  `bson:"count" json:"count"`
	} `json:"severity_distribution"`
	ScannerBreakdown []struct {
		Scanner string `bson:"_id" json:"scanner"`
		Count   int64  `bson:"count" json:"count"`
	} `json:"scanner_breakdown"`
	StatusTrends []struct {
		Date  string `bson:"_id" json:"date"`
		Count int64  `bson:"count" json:"count"`
	} `json:"status_trends"`
	TopCWEs []struct {
		CWE   string `bson:"_id" json:"cwe"`
		Count int64  `bson:"count" json:"count"`
	} `json:"top_cwes"`
}

// Aggregate runs aggregation pipelines for dashboard analytics.
func (r *FindingRepo) Aggregate(ctx context.Context, tenantID string, fromDate, toDate *time.Time) (*AggregationResult, error) {
	match := bson.M{"tenant_id": tenantID}
	if fromDate != nil || toDate != nil {
		dateFilter := bson.M{}
		if fromDate != nil {
			dateFilter["$gte"] = *fromDate
		}
		if toDate != nil {
			dateFilter["$lte"] = *toDate
		}
		match["created_at"] = dateFilter
	}

	// Severity distribution.
	severityPipe := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{"_id": "$severity", "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.M{"count": -1}}},
	}
	severityCur, err := r.coll.Aggregate(ctx, severityPipe)
	if err != nil {
		return nil, err
	}
	defer severityCur.Close(ctx)

	// Scanner breakdown.
	scannerPipe := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{"_id": "$scanner", "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.M{"count": -1}}},
		{{Key: "$limit", Value: 10}},
	}
	scannerCur, err := r.coll.Aggregate(ctx, scannerPipe)
	if err != nil {
		return nil, err
	}
	defer scannerCur.Close(ctx)

	// Status trends by day.
	statusPipe := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{
			"_id":   bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$created_at"}},
			"count": bson.M{"$sum": 1},
		}}},
		{{Key: "$sort", Value: bson.M{"_id": 1}}},
	}
	statusCur, err := r.coll.Aggregate(ctx, statusPipe)
	if err != nil {
		return nil, err
	}
	defer statusCur.Close(ctx)

	// Top CWEs.
	cwePipe := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{"_id": "$cwe", "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.M{"count": -1}}},
		{{Key: "$limit", Value: 10}},
	}
	cweCur, err := r.coll.Aggregate(ctx, cwePipe)
	if err != nil {
		return nil, err
	}
	defer cweCur.Close(ctx)

	result := &AggregationResult{}
	if err := severityCur.All(ctx, &result.SeverityDistribution); err != nil {
		return nil, err
	}
	if err := scannerCur.All(ctx, &result.ScannerBreakdown); err != nil {
		return nil, err
	}
	if err := statusCur.All(ctx, &result.StatusTrends); err != nil {
		return nil, err
	}
	if err := cweCur.All(ctx, &result.TopCWEs); err != nil {
		return nil, err
	}

	return result, nil
}
