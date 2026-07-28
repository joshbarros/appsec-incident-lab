"""Prometheus metrics for the worker."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram

# Worker-level instruments. Labels use low-cardinality dimensions only.

messages_consumed_total = Counter(
    "messages_consumed_total",
    "Count of RabbitMQ messages received by the worker.",
    labelnames=("queue",),
)

messages_processed_total = Counter(
    "messages_processed_total",
    "Count of messages fully processed and ACKed.",
    labelnames=("queue",),
)

message_processing_duration_seconds = Histogram(
    "message_processing_duration_seconds",
    "Wall-clock time spent processing a single message.",
    labelnames=("queue",),
    buckets=(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10),
)

message_retries_total = Counter(
    "message_retries_total",
    "Count of message retries (forwarded to retry queues).",
    labelnames=("queue",),
)

messages_dead_lettered_total = Counter(
    "messages_dead_lettered_total",
    "Count of messages routed to the DLQ.",
    labelnames=("queue", "reason"),
)

worker_failures_total = Counter(
    "worker_failures_total",
    "Count of worker failures (any cause).",
    labelnames=("kind",),
)

worker_in_flight = Gauge(
    "worker_in_flight",
    "Number of messages currently being processed.",
)

findings_enriched_total = Counter(
    "findings_enriched_total",
    "Count of findings that were successfully enriched and updated.",
    labelnames=("severity",),
)
