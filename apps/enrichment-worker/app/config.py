"""Runtime configuration loaded from environment variables."""

from __future__ import annotations

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    """All runtime knobs for the worker.

    Values come from environment variables (see .env.example at repo root).
    """

    model_config = SettingsConfigDict(
        env_file=None,  # we let compose / shell load env
        case_sensitive=False,
        extra="ignore",
    )

    # Service identity
    service_name: str = Field(default="enrichment-worker")
    env: str = Field(default="local")
    log_level: str = Field(default="info")

    # HTTP admin
    admin_host: str = Field(default="0.0.0.0")
    admin_port: int = Field(default=8081)

    # Mongo
    mongo_uri: str = Field(default="mongodb://appsec:appsec_dev_only@mongodb:27017/appsec?authSource=admin")
    mongo_database: str = Field(default="appsec")

    # RabbitMQ
    rabbit_uri: str = Field(default="amqp://appsec:appsec_dev_only@rabbitmq:5672/")
    rmq_exchange: str = Field(default="appsec.findings")
    rmq_queue_main: str = Field(default="findings.enrichment.v1")
    rmq_queue_processed: str = Field(default="findings.processed.v1")
    rmq_queue_dlq: str = Field(default="findings.enrichment.dlq.v1")
    rmq_routing_created: str = Field(default="finding.created.v1")
    rmq_routing_processed: str = Field(default="finding.processed.v1")
    worker_prefetch: int = Field(default=8)

    # Worker behaviour
    worker_max_retries: int = Field(default=3)
    worker_failure_rate: float = Field(default=0.0)
    worker_processing_delay_ms: int = Field(default=0)
    worker_force_invalid_schema: bool = Field(default=False)
    worker_dlq_on_schema_fail: bool = Field(default=True)

    # OpenTelemetry
    otlp_endpoint: str = Field(default="otel-collector:4317")
    otlp_insecure: bool = Field(default=True)

    # Schema
    schema_version: int = Field(default=1)


def get_settings() -> Settings:
    """Construct a fresh Settings on every call (cheap)."""
    return Settings()
