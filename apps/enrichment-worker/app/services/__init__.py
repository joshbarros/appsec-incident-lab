"""Service layer — orchestration of enrichment logic."""

from __future__ import annotations

from app.services.classifier import FailureKind, classify_failure
from app.services.enrichment import EnrichmentService

__all__ = ["EnrichmentService", "FailureKind", "classify_failure"]
