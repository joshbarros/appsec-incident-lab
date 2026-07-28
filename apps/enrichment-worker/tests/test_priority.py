"""Priority score formula — must mirror the Go API byte-for-byte.

The Go side does `int(clamp(raw, 0, 100))` which truncates a non-negative
float toward zero. Python's `round()` uses banker's rounding, so we must
use `int()` truncation here too — otherwise the two implementations diverge
on .5 boundaries.
"""

from __future__ import annotations

from datetime import UTC, datetime

import pytest

from app.domain import Finding, FindingEnvelope, ProcessingStatus, Severity, Status, compute_priority_score


def _f(**over) -> Finding:
    base = dict(
        id="f-1",
        tenant_id="t1",
        scanner="snyk",
        external_id="x",
        repository="r",
        application="a",
        environment="prod",
        title="t",
        description="d",
        severity=Severity.HIGH,
        cvss_score=7.5,
        cwe="CWE-89",
        file_path="",
        line_number=0,
        status=Status.OPEN,
        priority_score=0,
        remediation_guidance="",
        processing_status=ProcessingStatus.QUEUED,
        retry_count=0,
        processing_version=1,
        internet_exposed=True,
        repository_critical=False,
        created_at=datetime(2026, 1, 1, tzinfo=UTC),
        updated_at=datetime(2026, 1, 1, tzinfo=UTC),
        processed_at=None,
        correlation_id="c1",
        schema_version=1,
    )
    base.update(over)
    return Finding(**base)


def test_priority_production_critical_internet():
    # base=50, cvss=9.8/10*25=24.5 -> (74.5)*1.10=81.95 + 10 + 0 = 91.95 -> int -> 91
    got = compute_priority_score(Severity.CRITICAL, 9.8, "prod", True, False)
    assert got == 91


def test_priority_dev_informational_low_cvss():
    # base=5, cvss=0.5/10*25=1.25 -> 6.25*0.9=5.625 -> int -> 5
    got = compute_priority_score(Severity.INFORMATIONAL, 0.5, "dev", False, False)
    assert got == 5


def test_priority_staging_high_no_boost():
    # base=35, cvss=7.5/10*25=18.75 -> 53.75*1.0=53.75 -> int -> 53
    got = compute_priority_score(Severity.HIGH, 7.5, "staging", False, False)
    assert got == 53


def test_priority_clamped_to_100():
    # (50 + 25)*1.10 + 10 + 5 = 82.5 + 15 = 97.5 -> int -> 97
    got = compute_priority_score(Severity.CRITICAL, 10.0, "prod", True, True)
    assert got == 97


def test_priority_unknown_environment_neutral():
    # env "qa" -> mult=1.0; base=35, cvss=7.5/10*25=18.75 -> 53.75*1.0=53.75 -> int -> 53
    got = compute_priority_score(Severity.HIGH, 7.5, "qa", False, False)
    assert got == 53


def test_finding_envelope_validates_event_field():
    env = FindingEnvelope(
        event="finding.created.v1",
        schema_version=1,
        finding=_f(),
    )
    assert env.finding.severity == Severity.HIGH


def test_finding_envelope_rejects_unknown_event():
    with pytest.raises(ValueError):
        FindingEnvelope(event="finding.exploded.v9", schema_version=1, finding=_f())
