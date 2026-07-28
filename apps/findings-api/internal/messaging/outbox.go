// Package messaging implements the RabbitMQ publisher and the outbox
// pattern. Together they guarantee that a finding persisted to MongoDB
// will eventually be published to RabbitMQ, even if the publish fails
// or the API crashes mid-request.
//
// Flow:
//  1. API handler writes the Finding AND an OutboxMessage in one Mongo
//     transaction (single-document atomicity for the outbox row).
//  2. The Publisher goroutine polls the outbox collection every N
//     milliseconds, claims a batch, publishes each message with
//     publisher confirms enabled, and on success marks the outbox row
//     as published (or deletes it).
//  3. If publishing fails, the outbox row is left in pending state and
//     retried indefinitely. No message is ever lost.
package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// OutboxMessage is a message waiting to be published to RabbitMQ.
type OutboxMessage struct {
	ID            string         `bson:"_id"`
	TenantID      string         `bson:"tenant_id"`
	Exchange      string         `bson:"exchange"`
	RoutingKey    string         `bson:"routing_key"`
	Body          []byte         `bson:"body"`
	Headers       map[string]any `bson:"headers,omitempty"`
	PublishedAt   *time.Time     `bson:"published_at,omitempty"`
	CreatedAt     time.Time      `bson:"created_at"`
	Attempts      int            `bson:"attempts"`
	LastError     string         `bson:"last_error,omitempty"`
	CorrelationID string         `bson:"correlation_id"`
}

// OutboxRepo persists outbox messages in Mongo.
type OutboxRepo struct {
	coll *mongo.Collection
}

// NewOutboxRepo creates the outbox collection and an index for fast polling.
func NewOutboxRepo(ctx context.Context, db *mongo.Database) (*OutboxRepo, error) {
	coll := db.Collection("outbox_messages")
	_, err := coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "published_at", Value: 1},
				{Key: "created_at", Value: 1},
			},
			Options: options.Index().SetName("pending_order").SetPartialFilterExpression(bson.M{"published_at": nil}),
		},
	})
	if err != nil {
		return nil, err
	}
	return &OutboxRepo{coll: coll}, nil
}

// Insert writes a new outbox message (called from inside the API handler
// in the same logical write as the finding).
func (r *OutboxRepo) Insert(ctx context.Context, msg *OutboxMessage) error {
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	_, err := r.coll.InsertOne(ctx, msg)
	return err
}

// FetchPending returns up to `limit` unpublished messages ordered by created_at.
func (r *OutboxRepo) FetchPending(ctx context.Context, limit int64) ([]OutboxMessage, error) {
	cur, err := r.coll.Find(ctx,
		bson.M{"published_at": nil},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(limit),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []OutboxMessage
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// MarkPublished sets the published_at timestamp. Idempotent: if already
// published, this is a no-op.
func (r *OutboxRepo) MarkPublished(ctx context.Context, id string) error {
	now := time.Now().UTC()
	res, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": id, "published_at": nil},
		bson.M{"$set": bson.M{"published_at": now}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errors.New("outbox row already published or missing")
	}
	return nil
}

// MarkFailed increments attempts and records the last error.
func (r *OutboxRepo) MarkFailed(ctx context.Context, id string, errStr string) error {
	_, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{
			"$inc": bson.M{"attempts": 1},
			"$set": bson.M{"last_error": errStr},
		},
	)
	return err
}

// Publisher drains the outbox into RabbitMQ.
type Publisher struct {
	repo     *OutboxRepo
	rabbit   RabbitPublisher
	interval time.Duration
	batch    int64
}

// RabbitPublisher is the minimal interface the Publisher needs.
// We use an interface to enable unit tests with a fake.
type RabbitPublisher interface {
	Publish(ctx context.Context, exchange, routingKey string, body []byte, headers map[string]any) error
	Close() error
}

// NewPublisher wires a Publisher with the given dependencies.
func NewPublisher(repo *OutboxRepo, rabbit RabbitPublisher, interval time.Duration, batch int) *Publisher {
	return &Publisher{repo: repo, rabbit: rabbit, interval: interval, batch: int64(batch)}
}

// Run blocks until ctx is cancelled. It polls the outbox every `interval`
// and publishes up to `batch` messages per cycle.
func (p *Publisher) Run(ctx context.Context) error {
	t := time.NewTicker(p.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := p.drainOnce(ctx); err != nil {
				// Errors are not fatal; we log and continue.
				fmt.Printf("[publisher] drain error: %v\n", err)
			}
		}
	}
}

// drainOnce processes one batch. Exposed for tests.
func (p *Publisher) drainOnce(ctx context.Context) error {
	msgs, err := p.repo.FetchPending(ctx, p.batch)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if err := p.rabbit.Publish(ctx, m.Exchange, m.RoutingKey, m.Body, m.Headers); err != nil {
			_ = p.repo.MarkFailed(ctx, m.ID, err.Error())
			return fmt.Errorf("publish %s: %w", m.ID, err)
		}
		if err := p.repo.MarkPublished(ctx, m.ID); err != nil {
			return fmt.Errorf("mark published %s: %w", m.ID, err)
		}
	}
	return nil
}
