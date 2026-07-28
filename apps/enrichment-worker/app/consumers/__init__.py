"""RabbitMQ consumer for the worker.

Pulls messages off `findings.enrichment.v1`, restores the W3C trace context
from the AMQP headers, runs enrichment, and only ACKs after the Mongo update
succeeds. On failure, schedules a retry via a TTL queue or routes to the DLQ.
"""

from __future__ import annotations

import asyncio
import json
import random
import time
from typing import Any, cast

import aio_pika
from aio_pika.abc import (
    AbstractIncomingMessage,
    AbstractRobustChannel,
    AbstractRobustConnection,
    AbstractRobustExchange,
)
from opentelemetry import trace
from opentelemetry.propagate import extract
from opentelemetry.trace import Status, StatusCode

from app.config import Settings
from app.domain import (
    Finding,
    FindingEnvelope,
)
from app.services import EnrichmentService, FailureKind, classify_failure
from app.telemetry import get_logger
from app.telemetry import metrics as m

log = get_logger("worker.consumer")

# Retry queues by tier (delay ms). Must match infrastructure/rabbitmq/definitions.json.
RETRY_QUEUES: dict[int, str] = {
    5_000: "findings.enrichment.retry.5s.v1",
    30_000: "findings.enrichment.retry.30s.v1",
    120_000: "findings.enrichment.retry.2m.v1",
}


class EnrichmentConsumer:
    """Pulls messages, enriches, and ACKs / retries / DLQs."""

    def __init__(self, settings: Settings, service: EnrichmentService) -> None:
        self._s = settings
        self._service = service
        self._conn: AbstractRobustConnection | None = None
        self._channel: AbstractRobustChannel | None = None
        self._exchange: AbstractRobustExchange | None = None
        self._dlx: AbstractRobustExchange | None = None
        self._stopped = asyncio.Event()
        self.tracer = trace.get_tracer("enrichment-worker.consumer")

    async def start(self) -> None:
        self._conn = await aio_pika.connect_robust(self._s.rabbit_uri)
        ch = await self._conn.channel()  # type: ignore[assignment]
        ch = cast(AbstractRobustChannel, ch)
        self._channel = ch
        await self._channel.set_qos(prefetch_count=self._s.worker_prefetch)
        self._exchange = cast(AbstractRobustExchange, await self._channel.get_exchange(self._s.rmq_exchange))
        self._dlx = cast(AbstractRobustExchange, await self._channel.get_exchange("appsec.dlx"))

        # The queue is declared by topology in infrastructure/rabbitmq/definitions.json
        # (including DLX policy). We use passive=True so we consume the existing
        # declaration and don't trigger PRECONDITION_FAILED on arg mismatch.
        queue = await self._channel.declare_queue(self._s.rmq_queue_main, passive=True)
        await queue.consume(self._on_message)
        log.info("consumer started", queue=self._s.rmq_queue_main, prefetch=self._s.worker_prefetch)

    async def stop(self) -> None:
        self._stopped.set()
        if self._channel is not None:
            await self._channel.close()
        if self._conn is not None:
            await self._conn.close()

    async def run_forever(self) -> None:
        """Block until stop() is called."""
        await self._stopped.wait()

    async def _on_message(self, message: AbstractIncomingMessage) -> None:
        # Extract trace context from AMQP headers.
        headers = dict(message.headers or {})
        ctx = extract(headers)
        correlation_id = str(headers.get("x-correlation-id") or message.message_id or "")
        tenant_id = str(headers.get("x-tenant-id") or "")

        def _hdr_int(name: str, default: int = 0) -> int:
            raw = headers.get(name, default)
            if raw is None:
                return default
            if isinstance(raw, int):
                return raw
            if isinstance(raw, bytes | bytearray):
                raw = raw.decode("utf-8", errors="ignore")
            try:
                return int(raw)  # type: ignore[arg-type]
            except (TypeError, ValueError):
                return default

        retry_count = _hdr_int("x-retry-count", 0)
        schema_version = _hdr_int("x-schema-version", 0)

        m.messages_consumed_total.labels(queue=self._s.rmq_queue_main).inc()
        m.worker_in_flight.inc()
        start = time.perf_counter()

        with self.tracer.start_as_current_span(
            "enrichment.process_message",
            context=ctx,
            attributes={
                "messaging.system": "rabbitmq",
                "messaging.destination": self._s.rmq_queue_main,
                "messaging.rabbitmq.routing_key": message.routing_key or "",
                "app.correlation_id": correlation_id,
                "app.tenant_id": tenant_id,
                "app.retry_count": retry_count,
            },
        ) as span:
            try:
                # Failure-mode knobs (testing).
                if self._s.worker_force_invalid_schema:
                    raise ValueError("simulated: worker_force_invalid_schema=true")
                if self._s.worker_processing_delay_ms > 0:
                    await asyncio.sleep(self._s.worker_processing_delay_ms / 1000.0)
                if self._s.worker_failure_rate > 0 and random.random() < self._s.worker_failure_rate:
                    raise ConnectionError(f"simulated transient failure (rate={self._s.worker_failure_rate})")

                # Schema version check.
                expected_version = self._s.schema_version
                if schema_version and schema_version != expected_version:
                    raise ValueError(
                        f"unsupported schema version {schema_version}; expected {expected_version}"
                    )

                # Decode.
                body = message.body.decode("utf-8")
                payload = json.loads(body)
                envelope = FindingEnvelope.model_validate(payload)
                span.set_attribute("app.finding_id", envelope.finding.id)

                # Enrich + persist.
                updated = await self._service.enrich(envelope, retry_count=retry_count)

                # Publish finding.processed.v1 (best-effort; we still ACK only
                # after the Mongo update succeeded, which already happened).
                await self._publish_processed(updated, correlation_id=correlation_id)

                # ACK only after success.
                await message.ack()
                m.findings_enriched_total.labels(severity=updated.severity.value).inc()
                m.messages_processed_total.labels(queue=self._s.rmq_queue_main).inc()
                m.message_processing_duration_seconds.labels(queue=self._s.rmq_queue_main).observe(
                    time.perf_counter() - start
                )
                span.set_status(Status(StatusCode.OK))
                log.info(
                    "finding processed",
                    finding_id=updated.id,
                    tenant_id=tenant_id,
                    correlation_id=correlation_id,
                    retry_count=retry_count,
                    priority_score=updated.priority_score,
                )

            except Exception as exc:
                span.record_exception(exc)
                span.set_status(Status(StatusCode.ERROR, str(exc)))
                m.worker_failures_total.labels(kind=type(exc).__name__).inc()
                await self._handle_failure(message, exc, retry_count, tenant_id, correlation_id, span)
            finally:
                m.worker_in_flight.dec()

    async def _publish_processed(self, finding: Finding, *, correlation_id: str) -> None:
        assert self._exchange is not None, "consumer not started"
        payload = {
            "event": "finding.processed.v1",
            "schema_version": 1,
            "finding": finding.model_dump(mode="json"),
        }
        body = json.dumps(payload).encode("utf-8")
        headers: dict[str, Any] = {
            "x-schema-version": 1,
            "x-correlation-id": correlation_id,
            "x-tenant-id": finding.tenant_id,
        }
        # Propagate trace context.
        from opentelemetry.propagate import inject

        inject(headers)

        msg = aio_pika.Message(
            body=body,
            content_type="application/json",
            delivery_mode=aio_pika.DeliveryMode.PERSISTENT,
            headers=headers,
            correlation_id=correlation_id or None,
        )
        await self._exchange.publish(msg, routing_key=self._s.rmq_routing_processed)

    async def _handle_failure(
        self,
        message: AbstractIncomingMessage,
        exc: BaseException,
        retry_count: int,
        tenant_id: str,
        correlation_id: str,
        span,
    ) -> None:
        kind = classify_failure(exc)
        new_retry_count = retry_count + 1

        if kind is FailureKind.PERMANENT or new_retry_count > self._s.worker_max_retries:
            # Dead-letter immediately.
            m.messages_dead_lettered_total.labels(
                queue=self._s.rmq_queue_main,
                reason=kind.value,
            ).inc()
            log.error(
                "message dead-lettered",
                reason=kind.value,
                retry_count=retry_count,
                max_retries=self._s.worker_max_retries,
                error=str(exc),
                correlation_id=correlation_id,
                tenant_id=tenant_id,
            )
            # Republish to DLQ via appsec.dlx.
            await self._publish_to_dlq(message, exc, kind, new_retry_count, tenant_id, correlation_id)
            await message.ack()  # ACK so the message is removed from main queue
            return

        # Pick the smallest retry tier.
        delay = min(RETRY_QUEUES.keys())
        retry_queue = RETRY_QUEUES[delay]
        m.message_retries_total.labels(queue=self._s.rmq_queue_main).inc()
        log.warning(
            "scheduling retry",
            retry_count=new_retry_count,
            retry_queue=retry_queue,
            delay_ms=delay,
            error=str(exc),
            correlation_id=correlation_id,
            tenant_id=tenant_id,
        )
        await self._publish_retry(message, exc, retry_queue, new_retry_count, tenant_id, correlation_id)
        await message.ack()

    async def _publish_retry(
        self,
        message: AbstractIncomingMessage,
        exc: BaseException,
        retry_queue: str,
        new_retry_count: int,
        tenant_id: str,
        correlation_id: str,
    ) -> None:
        assert self._channel is not None, "consumer not started"
        # Re-publish with same body, additional headers for tracking.
        headers: dict[str, Any] = dict(message.headers or {})
        headers["x-retry-count"] = new_retry_count
        headers["x-correlation-id"] = correlation_id
        headers["x-tenant-id"] = tenant_id
        headers["x-last-error"] = str(exc)[:512]
        from opentelemetry.propagate import inject

        inject(headers)
        # Use the default exchange so we can address the queue by name.
        msg = aio_pika.Message(
            body=message.body,
            content_type=message.content_type,
            delivery_mode=aio_pika.DeliveryMode.PERSISTENT,
            headers=headers,
            correlation_id=correlation_id or None,
        )
        await self._channel.default_exchange.publish(msg, routing_key=retry_queue)

    async def _publish_to_dlq(
        self,
        message: AbstractIncomingMessage,
        exc: BaseException,
        kind: FailureKind,
        new_retry_count: int,
        tenant_id: str,
        correlation_id: str,
    ) -> None:
        assert self._channel is not None, "consumer not started"
        headers: dict[str, Any] = dict(message.headers or {})
        headers["x-retry-count"] = new_retry_count
        headers["x-correlation-id"] = correlation_id
        headers["x-tenant-id"] = tenant_id
        headers["x-failure-kind"] = kind.value
        headers["x-last-error"] = str(exc)[:512]
        from opentelemetry.propagate import inject

        inject(headers)
        msg = aio_pika.Message(
            body=message.body,
            content_type=message.content_type,
            delivery_mode=aio_pika.DeliveryMode.PERSISTENT,
            headers=headers,
            correlation_id=correlation_id or None,
        )
        # appsec.dlx is bound to findings.enrichment.dlq.v1 with routing key dlq.
        assert self._dlx is not None, "consumer not started"
        await self._dlx.publish(msg, routing_key="dlq")
