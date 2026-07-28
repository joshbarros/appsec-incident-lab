package domain

import (
	"testing"
)

func TestComputePriorityScore_ProductionCritical(t *testing.T) {
	got := ComputePriorityScore(PriorityInputs{
		Severity:           SeverityCritical,
		CVSSScore:          9.8,
		Environment:        "prod",
		InternetExposed:    true,
		RepositoryCritical: true,
	})
	// base=50, cvss=24.5, *1.10 = 81.95, +10 +5 = 96.95 → 96
	if got != 96 {
		t.Fatalf("expected 96, got %d", got)
	}
}

func TestComputePriorityScore_DevInformational(t *testing.T) {
	got := ComputePriorityScore(PriorityInputs{
		Severity:    SeverityInformational,
		CVSSScore:   0.5,
		Environment: "dev",
	})
	// base=5, cvss=1.25, *0.90 = 5.625 → 5
	if got != 5 {
		t.Fatalf("expected 5, got %d", got)
	}
}

func TestComputePriorityScore_StagingHigh(t *testing.T) {
	got := ComputePriorityScore(PriorityInputs{
		Severity:    SeverityHigh,
		CVSSScore:   7.5,
		Environment: "staging",
	})
	// base=35, cvss=18.75, *1.00 = 53.75 → 53
	if got != 53 {
		t.Fatalf("expected 53, got %d", got)
	}
}

func TestComputePriorityScore_Clamped(t *testing.T) {
	got := ComputePriorityScore(PriorityInputs{
		Severity:           SeverityCritical,
		CVSSScore:          10.0,
		Environment:        "prod",
		InternetExposed:    true,
		RepositoryCritical: true,
	})
	// (50 + 25) * 1.10 + 10 + 5 = 82.5 + 15 = 97.5 → 97 (not 100)
	if got != 97 {
		t.Fatalf("expected 97, got %d", got)
	}
}

func TestStatusTransitions(t *testing.T) {
	cases := []struct {
		from, to Status
		ok       bool
	}{
		{StatusOpen, StatusAcknowledged, true},
		{StatusOpen, StatusInProgress, true},
		{StatusOpen, StatusResolved, true},
		{StatusOpen, StatusFalsePositive, true},
		{StatusAcknowledged, StatusOpen, false},
		{StatusAcknowledged, StatusResolved, true},
		{StatusInProgress, StatusResolved, true},
		{StatusInProgress, StatusOpen, false},
		{StatusResolved, StatusInProgress, true},
		{StatusResolved, StatusOpen, false},
		{StatusFalsePositive, StatusOpen, true},
		{Status("bogus"), StatusOpen, false},
	}
	for _, tc := range cases {
		got := tc.from.CanTransitionTo(tc.to)
		if got != tc.ok {
			t.Errorf("%s -> %s: expected %v, got %v", tc.from, tc.to, tc.ok, got)
		}
	}
}

func TestApplyTransition(t *testing.T) {
	f := &Finding{Status: StatusOpen}
	if err := f.ApplyTransition(StatusAcknowledged); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.Status != StatusAcknowledged {
		t.Errorf("expected acknowledged, got %s", f.Status)
	}
	if f.UpdatedAt.IsZero() {
		t.Errorf("expected UpdatedAt to be set")
	}
	if err := f.ApplyTransition(StatusOpen); err == nil {
		t.Errorf("expected error transitioning acknowledged -> open")
	}
}
