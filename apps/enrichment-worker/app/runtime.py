"""Process entry point — wires consumer + admin service together."""

from __future__ import annotations

import asyncio
import signal

from app.config import get_settings
from app.consumers import EnrichmentConsumer
from app.main import run_admin
from app.repositories import FindingRepository
from app.services import EnrichmentService
from app.telemetry import configure_logging, get_logger
from app.telemetry import otel as otel_bootstrap


async def amain() -> int:
    settings = get_settings()
    configure_logging(settings.service_name, settings.env, settings.log_level)
    log = get_logger("worker.main")
    log.info("starting", service=settings.service_name, env=settings.env)

    otel_bootstrap.init_tracer(
        service_name=settings.service_name,
        service_version="0.1.0",
        env=settings.env,
        endpoint=settings.otlp_endpoint,
        insecure=settings.otlp_insecure,
    )

    # Mongo
    client, repo = FindingRepository.from_uri(settings.mongo_uri, settings.mongo_database)
    try:
        await repo.ping()
        log.info("mongo ping ok")
    except Exception as exc:
        log.warning("mongo ping failed (continuing)", error=str(exc))

    # Service + consumer
    service = EnrichmentService(repo)
    consumer = EnrichmentConsumer(settings, service)
    await consumer.start()

    # Admin service (FastAPI/uvicorn) + consumer share one process.
    admin_task = asyncio.create_task(run_admin(settings, repo))

    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        try:
            loop.add_signal_handler(sig, stop.set)
        except NotImplementedError:
            pass

    log.info("running", consumer=settings.rmq_queue_main, admin_port=settings.admin_port)
    await stop.wait()

    log.info("shutting down")
    admin_task.cancel()
    try:
        await admin_task
    except asyncio.CancelledError:
        pass
    await consumer.stop()
    client.close()
    otel_bootstrap.shutdown_tracer()
    log.info("stopped")
    return 0


def main() -> None:
    raise SystemExit(asyncio.run(amain()))


if __name__ == "__main__":
    main()
