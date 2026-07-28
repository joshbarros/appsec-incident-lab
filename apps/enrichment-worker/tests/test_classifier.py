"""Failure classifier — distinguishes transient from permanent failures."""

from __future__ import annotations

import json

from app.services import FailureKind, classify_failure


def test_classify_transient_connection():
    e = ConnectionError("connection reset by peer")
    assert classify_failure(e) is FailureKind.TRANSIENT


def test_classify_transient_timeout():
    e = TimeoutError("request timed out")
    assert classify_failure(e) is FailureKind.TRANSIENT


def test_classify_permanent_validation():
    e = ValueError("invalid schema_version")
    assert classify_failure(e) is FailureKind.PERMANENT


def test_classify_permanent_json_decode():
    e = json.JSONDecodeError("bad", "doc", 0)
    assert classify_failure(e) is FailureKind.PERMANENT


def test_classify_unknown_defaults_to_transient():
    # We treat unknown errors as transient so retries can surface real signals.
    assert classify_failure(RuntimeError("weird thing")) is FailureKind.TRANSIENT
