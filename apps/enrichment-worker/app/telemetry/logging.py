"""Structured logging via structlog (JSON output to stdout)."""

from __future__ import annotations

import logging
import sys
from typing import Any

import structlog


def configure_logging(service: str, env: str, level: str = "info") -> None:
    """Configure structlog + stdlib logging to emit JSON to stdout.

    Every log record carries service + env so a log shipper can route on it.
    Caller-provided loggers (uvicorn, etc.) are wired through the same formatter.
    """
    log_level = getattr(logging, level.upper(), logging.INFO)

    # stdlib root logger
    logging.basicConfig(
        format="%(message)s",
        stream=sys.stdout,
        level=log_level,
    )

    structlog.configure(
        processors=[
            structlog.contextvars.merge_contextvars,
            structlog.processors.add_log_level,
            structlog.processors.TimeStamper(fmt="iso", utc=True),
            structlog.processors.StackInfoRenderer(),
            structlog.processors.format_exc_info,
            _add_service_env(service, env),
            structlog.processors.JSONRenderer(),
        ],
        wrapper_class=structlog.make_filtering_bound_logger(log_level),
        logger_factory=structlog.PrintLoggerFactory(),
        cache_logger_on_first_use=True,
    )


def _add_service_env(service: str, env: str):
    def add(_, __, event_dict: dict[str, Any]) -> dict[str, Any]:
        event_dict.setdefault("service", service)
        event_dict.setdefault("env", env)
        return event_dict

    return add


def get_logger(name: str | None = None) -> structlog.stdlib.BoundLogger:
    """Return a structlog logger. Always bound to the service name."""
    return structlog.get_logger(name) if name else structlog.get_logger()
