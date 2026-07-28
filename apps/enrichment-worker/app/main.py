"""FastAPI admin service — health, metrics, scenario stubs."""

from __future__ import annotations

from contextlib import asynccontextmanager

from fastapi import FastAPI, Response
from prometheus_client import CONTENT_TYPE_LATEST, generate_latest

from app.config import Settings
from app.repositories import FindingRepository
from app.telemetry import get_logger


def build_admin_app(settings: Settings, *, repo: FindingRepository | None = None) -> FastAPI:
    """Construct the FastAPI app with health + metrics routes."""
    log = get_logger("worker.admin")

    @asynccontextmanager
    async def lifespan(_: FastAPI):
        log.info("admin starting", service=settings.service_name)
        yield
        log.info("admin stopping")

    app = FastAPI(
        title="enrichment-worker admin",
        version="0.1.0",
        lifespan=lifespan,
    )

    @app.get("/health/live")
    async def health_live() -> dict:
        return {"status": "ok"}

    @app.get("/health/ready")
    async def health_ready() -> tuple[dict, int]:
        if repo is None:
            return {"status": "ok", "checks": {"mongodb": "unknown"}}, 200
        try:
            await repo.ping()
        except Exception as exc:
            log.warning("mongo ping failed", error=str(exc))
            return {"status": "degraded", "checks": {"mongodb": "down"}}, 503
        return {"status": "ok", "checks": {"mongodb": "up"}}, 200

    @app.get("/metrics")
    async def metrics() -> Response:
        return Response(content=generate_latest(), media_type=CONTENT_TYPE_LATEST)

    @app.post("/admin/scenarios/slow-processing")
    async def slow_processing() -> dict:
        # The worker reads WORKER_PROCESSING_DELAY_MS from env on each message;
        # this endpoint documents the scenario rather than mutating state.
        return {
            "scenario": "slow-processing",
            "hint": "set WORKER_PROCESSING_DELAY_MS in worker env",
        }

    @app.post("/admin/scenarios/processing-failure")
    async def processing_failure() -> dict:
        return {
            "scenario": "processing-failure",
            "hint": "set WORKER_FAILURE_RATE in worker env (0.0..1.0)",
        }

    return app


async def run_admin(settings: Settings, repo: FindingRepository) -> None:
    """Run the FastAPI admin service via uvicorn in-process."""
    import uvicorn

    app = build_admin_app(settings, repo=repo)
    config = uvicorn.Config(
        app=app,
        host=settings.admin_host,
        port=settings.admin_port,
        log_level=settings.log_level.lower(),
        access_log=False,
    )
    server = uvicorn.Server(config)
    await server.serve()
