// Package domain holds the business entities and invariants of the findings
// service. It has no dependencies on transport, persistence, or messaging.
package domain

import "time"

// WebhookStatus represents the current state of a webhook configuration.
type WebhookStatus string

const (
	WebhookActive   WebhookStatus = "active"
	WebhookPaused   WebhookStatus = "paused"
	WebhookDisabled WebhookStatus = "disabled"
)

// Webhook represents a customer-configured HTTP callback.
type Webhook struct {
	ID            string        `bson:"_id"              json:"id"`
	TenantID      string        `bson:"tenant_id"        json:"tenant_id"`
	URL           string        `bson:"url"              json:"url"`
	Secret        string        `bson:"secret"           json:"-"` // never serialized
	Events        []string      `bson:"events"           json:"events"`
	Status        WebhookStatus `bson:"status"             json:"status"`
	RetryCount    int           `bson:"retry_count"      json:"retry_count"`
	CreatedAt     time.Time     `bson:"created_at"       json:"created_at"`
	UpdatedAt     time.Time     `bson:"updated_at"       json:"updated_at"`
	LastDeliveredAt *time.Time  `bson:"last_delivered_at,omitempty" json:"last_delivered_at,omitempty"`
}

// WebhookDelivery is a record of a single webhook delivery attempt.
type WebhookDelivery struct {
	ID          string    `bson:"_id"              json:"id"`
	WebhookID   string    `bson:"webhook_id"       json:"webhook_id"`
	TenantID    string    `bson:"tenant_id"        json:"tenant_id"`
	EventType   string    `bson:"event_type"       json:"event_type"`
	Payload     []byte    `bson:"payload"          json:"payload"`
	StatusCode  int       `bson:"status_code"      json:"status_code"`
	ResponseBody string   `bson:"response_body"    json:"response_body"`
	Success     bool      `bson:"success"          json:"success"`
	Attempt     int       `bson:"attempt"          json:"attempt"`
	Error       string    `bson:"error,omitempty"  json:"error,omitempty"`
	DurationMs  int64     `bson:"duration_ms"      json:"duration_ms"`
	CreatedAt   time.Time `bson:"created_at"       json:"created_at"`
}
