# test_worker_idempotency.py
# Worker idempotency test: publishing the same finding ID twice must not
# produce duplicate side effects (e.g. double enrichment, wrong version).
import asyncio
import json
import os
import uuid
from datetime import datetime, timezone

import pytest
from aio_pika import Message, connect_robust
from motor.motor_asyncio import AsyncIOMotorClient

# ---------------------------------------------------------------------------
# Config (matches docker-compose defaults)
# ---------------------------------------------------------------------------
MONGO_URI = os.getenv("MONGO_URI", "mongodb://appsec:appsec_dev_only@localhost:27018/appsec?authSource=admin")
RABBIT_URI = os.getenv("RABBIT_URI", "amqp://appsec:appsec_dev_only@localhost:5673/")
EXCHANGE = "appsec.findings"
ROUTING_KEY = "finding.created.v1"


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
def make_finding_payload(tenant_id: str, scanner: str, external_id: str, finding_id: str):
    return {
        "event": "finding.created.v1",
        "schemaVersion": 1,
        "finding": {
            "id": finding_id,
            "tenant_id": tenant_id,
            "scanner": scanner,
            "external_id": external_id,
            "repository": "appsec-lab",
            "application": "api",
            "environment": "prod",
            "title": "Worker idempotency test",
            "description": "Testing duplicate consumption.",
            "severity": "high",
            "cvss_score": 7.5,
            "cwe": "CWE-89",
            "file_path": "src/main.go",
            "line_number": 42,
            "internet_exposed": True,
            "repository_critical": True,
            "status": "open",
            "processing_status": "queued",
            "priority_score": 59,
            "created_at": datetime.now(timezone.utc).isoformat(),
            "updated_at": datetime.now(timezone.utc).isoformat(),
            "correlation_id": str(uuid.uuid4()),
            "schema_version": 1,
            "processing_version": 1,
        },
    }


# ---------------------------------------------------------------------------
# Tests
# ---------------------------------------------------------------------------
@pytest.mark.asyncio
async def test_worker_does_not_double_process():
    """
    Publish the same finding.created.v1 event twice.
    The worker should process it once and ignore the duplicate.
    We verify by checking processing_version == 2 (not 3 or higher).
    """
    mongo_client = AsyncIOMotorClient(MONGO_URI)
    db = mongo_client.get_default_database()
    conn = await connect_robust(RABBIT_URI)

    tenant_id = "worker-idem-test"
    scanner = "worker-idem-scanner"
    external_id = f"WI-{uuid.uuid4().hex[:8]}"
    finding_id = str(uuid.uuid4())

    payload = make_finding_payload(tenant_id, scanner, external_id, finding_id)

    # Pre-insert the finding so the worker can update it (mimics API behavior).
    finding_doc = payload["finding"].copy()
    finding_doc["_id"] = finding_id
    await db.findings.insert_one(finding_doc)

    channel = await conn.channel()
    exchange = await channel.get_exchange(EXCHANGE, ensure=False)

    # Publish twice
    body = json.dumps(payload).encode()
    for _ in range(2):
        await exchange.publish(
            Message(
                body,
                content_type="application/json",
                headers={"x-correlation-id": f"idem-{uuid.uuid4().hex[:6]}"},
            ),
            routing_key=ROUTING_KEY,
        )

    await channel.close()
    await conn.close()

    # Wait for worker to process (generous timeout)
    found = None
    for _ in range(40):
        await asyncio.sleep(2)
        found = await db.findings.find_one({
            "tenant_id": tenant_id,
            "scanner": scanner,
            "external_id": external_id,
        })
        if found and found.get("processing_status") == "processed":
            break

    try:
        assert found is not None, "Finding was never processed"
        assert found["processing_status"] == "processed"
        # processing_version should be exactly 2 (initial 1 → worker increments to 2)
        # If the worker processed twice it would be 3 or higher.
        assert found["processing_version"] == 2, (
            f"Expected processing_version == 2 (no double processing), got {found['processing_version']}"
        )
        assert found.get("remediation_guidance") != "", "Remediation guidance should be populated"
        assert found.get("processed_at") is not None, "processed_at should be set"
    finally:
        await db.findings.delete_one({"_id": finding_id})
        mongo_client.close()
