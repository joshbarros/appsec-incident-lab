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

// WebhookRepo persists webhook configurations and delivery records.
type WebhookRepo struct {
	webhooks   *mongo.Collection
	deliveries *mongo.Collection
}

// NewWebhookRepo creates the webhook collections and indexes.
func NewWebhookRepo(ctx context.Context, db *mongo.Database) (*WebhookRepo, error) {
	webhooks := db.Collection("webhooks")
	deliveries := db.Collection("webhook_deliveries")

	_, err := webhooks.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "status", Value: 1}},
			Options: options.Index().SetName("webhook_tenant_status"),
		},
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "events", Value: 1}},
			Options: options.Index().SetName("webhook_tenant_events"),
		},
	})
	if err != nil {
		return nil, err
	}

	_, err = deliveries.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "webhook_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("delivery_webhook_created"),
		},
		{
			Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("delivery_tenant_created"),
		},
	})
	if err != nil {
		return nil, err
	}

	return &WebhookRepo{webhooks: webhooks, deliveries: deliveries}, nil
}

// CreateWebhook inserts a new webhook configuration.
func (r *WebhookRepo) CreateWebhook(ctx context.Context, w *domain.Webhook) error {
	if w.ID == "" {
		w.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	w.CreatedAt = now
	w.UpdatedAt = now
	_, err := r.webhooks.InsertOne(ctx, w)
	return err
}

// ListWebhooks returns webhooks for a tenant.
func (r *WebhookRepo) ListWebhooks(ctx context.Context, tenantID string) ([]domain.Webhook, error) {
	cur, err := r.webhooks.Find(ctx, bson.M{"tenant_id": tenantID})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Webhook
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetWebhook retrieves a webhook by ID and tenant.
func (r *WebhookRepo) GetWebhook(ctx context.Context, tenantID, id string) (*domain.Webhook, error) {
	var w domain.Webhook
	err := r.webhooks.FindOne(ctx, bson.M{"_id": id, "tenant_id": tenantID}).Decode(&w)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &w, nil
}

// UpdateWebhook updates a webhook configuration.
func (r *WebhookRepo) UpdateWebhook(ctx context.Context, tenantID, id string, updates bson.M) error {
	updates["updated_at"] = time.Now().UTC()
	_, err := r.webhooks.UpdateOne(ctx,
		bson.M{"_id": id, "tenant_id": tenantID},
		bson.M{"$set": updates},
	)
	return err
}

// DeleteWebhook removes a webhook.
func (r *WebhookRepo) DeleteWebhook(ctx context.Context, tenantID, id string) error {
	_, err := r.webhooks.DeleteOne(ctx, bson.M{"_id": id, "tenant_id": tenantID})
	return err
}

// GetActiveWebhooksForEvent returns webhooks subscribed to an event.
func (r *WebhookRepo) GetActiveWebhooksForEvent(ctx context.Context, tenantID, eventType string) ([]domain.Webhook, error) {
	cur, err := r.webhooks.Find(ctx, bson.M{
		"tenant_id": tenantID,
		"status":    domain.WebhookActive,
		"events":    eventType,
	})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Webhook
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RecordDelivery saves a delivery attempt.
func (r *WebhookRepo) RecordDelivery(ctx context.Context, d *domain.WebhookDelivery) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	_, err := r.deliveries.InsertOne(ctx, d)
	return err
}

// ListDeliveries returns delivery history for a webhook.
func (r *WebhookRepo) ListDeliveries(ctx context.Context, webhookID string, limit int64) ([]domain.WebhookDelivery, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(limit)
	cur, err := r.deliveries.Find(ctx, bson.M{"webhook_id": webhookID}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.WebhookDelivery
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
