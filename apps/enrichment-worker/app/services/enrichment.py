"""Enrichment orchestration — pure logic, easy to unit-test."""

from __future__ import annotations

from app.domain import (
    Finding,
    FindingEnvelope,
    ProcessingStatus,
    compute_priority_score,
    generate_remediation_guidance,
    to_mongo_update,
    utcnow,
)
from app.repositories import FindingRepository


class EnrichmentService:
    """Takes a FindingEnvelope, computes enrichment fields, updates Mongo."""

    def __init__(self, repo: FindingRepository) -> None:
        self._repo = repo

    async def enrich(self, envelope: FindingEnvelope, *, retry_count: int) -> Finding:
        """Enrich a finding and persist the changes. Returns the updated doc."""
        finding = envelope.finding.model_copy()
        finding.retry_count = retry_count
        finding.processing_status = ProcessingStatus.PROCESSING
        finding.updated_at = utcnow()

        # Recompute priority deterministically (defensive — API also does it).
        finding.priority_score = compute_priority_score(
            severity=finding.severity,
            cvss_score=finding.cvss_score,
            environment=finding.environment,
            internet_exposed=finding.internet_exposed,
            repository_critical=finding.repository_critical,
        )

        # Generate remediation guidance.
        guidance = generate_remediation_guidance(cwe=finding.cwe, severity=finding.severity)
        finding.remediation_guidance = guidance.summary + "\n- " + "\n- ".join(guidance.steps)

        # Mark as processed + persist.
        finding.processing_status = ProcessingStatus.PROCESSED
        finding.processed_at = utcnow()

        update_doc = to_mongo_update(finding)
        updated = await self._repo.update_with_version(
            finding_id=finding.id,
            tenant_id=finding.tenant_id,
            expected_version=finding.processing_version,
            update=update_doc,
        )
        if updated is None:
            # Either the doc vanished or the processing_version moved.
            raise RuntimeError(
                f"optimistic-concurrency conflict updating finding {finding.id} (v{finding.processing_version})"
            )
        return updated
