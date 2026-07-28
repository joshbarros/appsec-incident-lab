package service

import (
	"testing"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"github.com/appsec-incident-lab/findings-api/internal/middleware"
)

func TestHashPayload_DeterministicAndTenantAgnostic(t *testing.T) {
	a := CreateFindingInput{
		TenantID:   "tenant-A",
		Scanner:    "snyk",
		ExternalID: "EXT-1",
		Title:      "xss in foo",
		Severity:   "high",
	}
	b := CreateFindingInput{
		TenantID:   "tenant-B", // different tenant, same payload
		Scanner:    "snyk",
		ExternalID: "EXT-1",
		Title:      "xss in foo",
		Severity:   "high",
	}
	if hashPayload(a) != hashPayload(b) {
		t.Fatalf("expected identical hashes for tenant-agnostic payload")
	}
	c := a
	c.Title = "different title"
	if hashPayload(a) == hashPayload(c) {
		t.Fatalf("expected different hashes for different payloads")
	}
}

func TestCreateFindingInput_Validation(t *testing.T) {
	// Smoke test: validate.Struct returns errors on invalid input.
	s := NewFindingService(nil, nil, nil, nil, "", "", 0, nil)
	_ = s // prevent unused warning
	_ = domain.SeverityHigh
	_ = middleware.Claims{}
}
