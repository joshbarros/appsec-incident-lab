// Package repository contains persistence adapters.
package repository

import (
	"context"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AuditRepo persists immutable audit log entries.
type AuditRepo struct {
	coll *mongo.Collection
}

// NewAuditRepo wires a Mongo collection and ensures indexes.
func NewAuditRepo(ctx context.Context, db *mongo.Database) (*AuditRepo, error) {
	coll := db.Collection("audit_logs")
	_, err := coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("audit_tenant_created"),
		},
		{
			Keys:    bson.D{{Key: "resource_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("audit_resource_created"),
		},
		{
			Keys:    bson.D{{Key: "actor_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("audit_actor_created"),
		},
		{
			Keys:    bson.D{{Key: "action", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("audit_action_created"),
		},
	})
	if err != nil {
		return nil, err
	}
	return &AuditRepo{coll: coll}, nil
}

// Insert writes a single audit log entry.
func (r *AuditRepo) Insert(ctx context.Context, log *domain.AuditLog) error {
	if log.ID == "" {
		log.ID = uuid.NewString()
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now().UTC()
	}
	_, err := r.coll.InsertOne(ctx, log)
	return err
}

// InsertMany writes multiple audit log entries atomically.
func (r *AuditRepo) InsertMany(ctx context.Context, logs []*domain.AuditLog) error {
	if len(logs) == 0 {
		return nil
	}
	docs := make([]any, len(logs))
	for i, log := range logs {
		if log.ID == "" {
			log.ID = uuid.NewString()
		}
		if log.CreatedAt.IsZero() {
			log.CreatedAt = time.Now().UTC()
		}
		docs[i] = log
	}
	_, err := r.coll.InsertMany(ctx, docs)
	return err
}

// ListFilter narrows an audit log query.
type AuditListFilter struct {
	TenantID     string
	Action       string
	ResourceID   string
	ActorID      string
	Limit        int64
	Skip         int64
}

// List retrieves audit logs with tenant scoping.
func (r *AuditRepo) List(ctx context.Context, f AuditListFilter) ([]domain.AuditLog, error) {
	q := bson.M{"tenant_id": f.TenantID}
	if f.Action != "" {
		q["action"] = f.Action
	}
	if f.ResourceID != "" {
		q["resource_id"] = f.ResourceID
	}
	if f.ActorID != "" {
		q["actor_id"] = f.ActorID
	}
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	if f.Limit > 0 {
		opts.SetLimit(f.Limit)
	}
	if f.Skip > 0 {
		opts.SetSkip(f.Skip)
	}
	cur, err := r.coll.Find(ctx, q, opts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cur.Close(ctx) }()
	var out []domain.AuditLog
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
