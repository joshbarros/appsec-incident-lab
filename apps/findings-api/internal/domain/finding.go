// Package domain holds the business entities and invariants of the findings
// service. It has no dependencies on transport, persistence, or messaging.
package domain

import (
	"errors"
	"time"
)

// Severity is the qualitative danger level of a finding.
type Severity string

const (
	SeverityCritical      Severity = "critical"
	SeverityHigh          Severity = "high"
	SeverityMedium        Severity = "medium"
	SeverityLow           Severity = "low"
	SeverityInformational Severity = "informational"
)

// ValidSeverities is the allowed set, used by validation.
var ValidSeverities = map[Severity]struct{}{
	SeverityCritical: {}, SeverityHigh: {}, SeverityMedium: {},
	SeverityLow: {}, SeverityInformational: {},
}

// Status is the operator-facing state of a finding.
type Status string

const (
	StatusOpen          Status = "open"
	StatusAcknowledged  Status = "acknowledged"
	StatusInProgress    Status = "in_progress"
	StatusResolved      Status = "resolved"
	StatusFalsePositive Status = "false_positive"
)

// allowedStatusTransitions enforces the state machine:
//
//	open -> acknowledged | in_progress | resolved | false_positive
//	acknowledged -> in_progress | resolved | false_positive
//	in_progress -> resolved | false_positive
//	resolved -> in_progress            (re-open if regression found)
//	false_positive -> open             (if disputed)
var allowedStatusTransitions = map[Status]map[Status]bool{
	StatusOpen: {
		StatusAcknowledged: true, StatusInProgress: true,
		StatusResolved: true, StatusFalsePositive: true,
	},
	StatusAcknowledged: {
		StatusInProgress: true, StatusResolved: true, StatusFalsePositive: true,
	},
	StatusInProgress: {
		StatusResolved: true, StatusFalsePositive: true,
	},
	StatusResolved: {
		StatusInProgress: true,
	},
	StatusFalsePositive: {
		StatusOpen: true,
	},
}

// CanTransitionTo reports whether `to` is a legal next status from `from`.
func (s Status) CanTransitionTo(to Status) bool {
	allowed, ok := allowedStatusTransitions[s]
	if !ok {
		return false
	}
	return allowed[to]
}

// ProcessingStatus is the asynchronous-pipeline state of a finding.
type ProcessingStatus string

const (
	ProcReceived     ProcessingStatus = "received"
	ProcQueued       ProcessingStatus = "queued"
	ProcProcessing   ProcessingStatus = "processing"
	ProcProcessed    ProcessingStatus = "processed"
	ProcFailed       ProcessingStatus = "failed"
	ProcDeadLettered ProcessingStatus = "dead_lettered"
)

// Finding is the single source of truth for a vulnerability finding.
type Finding struct {
	ID                  string           `bson:"_id"                    json:"id"`
	TenantID            string           `bson:"tenant_id"              json:"tenant_id"`
	Scanner             string           `bson:"scanner"                json:"scanner"`
	ExternalID          string           `bson:"external_id"            json:"external_id"`
	Repository          string           `bson:"repository"             json:"repository"`
	Application         string           `bson:"application"            json:"application"`
	Environment         string           `bson:"environment"            json:"environment"` // dev|staging|prod
	Title               string           `bson:"title"                  json:"title"`
	Description         string           `bson:"description"            json:"description"`
	Severity            Severity         `bson:"severity"               json:"severity"`
	CVSSScore           float64          `bson:"cvss_score"             json:"cvss_score"`
	CWE                 string           `bson:"cwe"                    json:"cwe"`
	FilePath            string           `bson:"file_path"              json:"file_path"`
	LineNumber          int              `bson:"line_number"            json:"line_number"`
	Status              Status           `bson:"status"                 json:"status"`
	PriorityScore       int              `bson:"priority_score"         json:"priority_score"`
	RemediationGuidance string           `bson:"remediation_guidance"   json:"remediation_guidance"`
	ProcessingStatus    ProcessingStatus `bson:"processing_status"      json:"processing_status"`
	RetryCount          int              `bson:"retry_count"            json:"retry_count"`
	ProcessingVersion   int              `bson:"processing_version"     json:"processing_version"`
	InternetExposed     bool             `bson:"internet_exposed"       json:"internet_exposed"`
	RepositoryCritical  bool             `bson:"repository_critical"    json:"repository_critical"`
	CreatedAt           time.Time        `bson:"created_at"             json:"created_at"`
	UpdatedAt           time.Time        `bson:"updated_at"             json:"updated_at"`
	ProcessedAt         *time.Time       `bson:"processed_at,omitempty" json:"processed_at,omitempty"`
	CorrelationID       string           `bson:"correlation_id"         json:"correlation_id"`
	SchemaVersion       int              `bson:"schema_version"         json:"schema_version"`
}

// ErrInvalidTransition is returned by the status state machine when the
// requested transition is not allowed.
var ErrInvalidTransition = errors.New("invalid status transition")

// ApplyTransition validates and applies a status change.
// Returns ErrInvalidTransition if the move is not allowed.
func (f *Finding) ApplyTransition(to Status) error {
	if !f.Status.CanTransitionTo(to) {
		return ErrInvalidTransition
	}
	f.Status = to
	f.UpdatedAt = time.Now().UTC()
	return nil
}

// MarkQueued transitions processing_status to queued (used by the API
// before publishing to RabbitMQ).
func (f *Finding) MarkQueued() {
	f.ProcessingStatus = ProcQueued
	f.UpdatedAt = time.Now().UTC()
}

// PriorityInputs are the inputs to the priority score formula.
type PriorityInputs struct {
	Severity           Severity
	CVSSScore          float64
	Environment        string // dev | staging | prod
	InternetExposed    bool
	RepositoryCritical bool
}

// ComputePriorityScore is the deterministic priority formula.
// Range: 0-100.
//
// Formula:
//  1. base = severity weight (critical=50, high=35, medium=20, low=10, info=5)
//  2. cvss component = clamp(cvss/10, 0, 1) * 25
//  3. env multiplier = prod=1.10, staging=1.00, dev=0.90
//  4. internet boost = +10 if internet_exposed
//  5. criticality boost = +5 if repository_critical
//  6. raw = (base + cvss_component) * env_multiplier + internet_boost + criticality_boost
//  7. final = clamp(round(raw), 0, 100)
func ComputePriorityScore(in PriorityInputs) int {
	base := map[Severity]float64{
		SeverityCritical: 50, SeverityHigh: 35, SeverityMedium: 20,
		SeverityLow: 10, SeverityInformational: 5,
	}[in.Severity]

	cvssComp := clamp(in.CVSSScore/10.0, 0, 1) * 25
	envMult := map[string]float64{"prod": 1.10, "staging": 1.00, "dev": 0.90}[in.Environment]
	if envMult == 0 {
		envMult = 1.0
	}
	raw := (base+cvssComp)*envMult + boolToFloat(in.InternetExposed)*10 + boolToFloat(in.RepositoryCritical)*5
	return int(clamp(raw, 0, 100))
}

func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
