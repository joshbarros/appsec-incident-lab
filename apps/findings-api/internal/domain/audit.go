// Package domain holds the business entities and invariants of the findings
// service. It has no dependencies on transport, persistence, or messaging.
package domain

import "time"

// AuditAction is the type of mutation recorded.
type AuditAction string

const (
	AuditCreateFinding      AuditAction = "create_finding"
	AuditBulkCreateFinding  AuditAction = "bulk_create_finding"
	AuditUpdateStatus       AuditAction = "update_status"
	AuditBulkUpdateStatus   AuditAction = "bulk_update_status"
)

// AuditLog is an immutable record of a mutation for compliance and forensics.
type AuditLog struct {
	ID            string      `bson:"_id"              json:"id"`
	TenantID      string      `bson:"tenant_id"        json:"tenant_id"`
	Action        AuditAction `bson:"action"             json:"action"`
	ResourceType  string      `bson:"resource_type"      json:"resource_type"`
	ResourceID    string      `bson:"resource_id"        json:"resource_id"`
	ResourceIDs   []string    `bson:"resource_ids,omitempty" json:"resource_ids,omitempty"`
	ActorID       string      `bson:"actor_id"           json:"actor_id"`
	ActorType     string      `bson:"actor_type"         json:"actor_type"`
	Before        any         `bson:"before,omitempty"   json:"before,omitempty"`
	After         any         `bson:"after,omitempty"    json:"after,omitempty"`
	CorrelationID string      `bson:"correlation_id"     json:"correlation_id"`
	IPAddress     string      `bson:"ip_address"         json:"ip_address"`
	UserAgent     string      `bson:"user_agent"         json:"user_agent"`
	CreatedAt     time.Time   `bson:"created_at"         json:"created_at"`
}
