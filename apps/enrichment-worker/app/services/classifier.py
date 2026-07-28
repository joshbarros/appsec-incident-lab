"""Failure classifier — distinguishes transient from permanent failures.

The retry policy uses this to decide whether to:
  - retry (transient) — schedule onto a retry queue
  - dead-letter (permanent) — straight to the DLQ

Anything we don't recognize is treated as transient (safe default).
"""

from __future__ import annotations

import json
from enum import Enum


class FailureKind(str, Enum):
    TRANSIENT = "transient"
    PERMANENT = "permanent"


# Strings we look for in error messages. Keep these lowercase substrings.
_TRANSIENT_TOKENS = (
    "connection",
    "timeout",
    "timed out",
    "temporarily",
    "unavailable",
    "reset",
    "broken pipe",
    "eof",
    "network",
    "i/o",
    "server selection",
)

_PERMANENT_TOKENS = (
    "jsondecodeerror",
    "valueerror",
    "validationerror",
    "schema_version",
    "invalid schema",
    "unsupported schema",
    "unknown event",
    "permanent failure",
)


def classify_failure(exc: BaseException) -> FailureKind:
    """Return the kind of failure represented by the exception."""
    text = (str(exc) + " " + type(exc).__name__).lower()
    for tok in _PERMANENT_TOKENS:
        if tok in text:
            return FailureKind.PERMANENT
    for tok in _TRANSIENT_TOKENS:
        if tok in text:
            return FailureKind.TRANSIENT
    return FailureKind.TRANSIENT


def is_json_decode_error(exc: BaseException) -> bool:
    return isinstance(exc, json.JSONDecodeError) or "jsondecodeerror" in type(exc).__name__.lower()
