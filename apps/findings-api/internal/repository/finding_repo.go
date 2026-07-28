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
