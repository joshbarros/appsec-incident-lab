"""Async Mongo repository for findings."""

from __future__ import annotations

from motor.motor_asyncio import AsyncIOMotorClient, AsyncIOMotorDatabase
from pymongo import ReturnDocument

from app.domain import Finding


class FindingRepository:
    """Thin async wrapper around the `findings` collection."""

    def __init__(self, db: AsyncIOMotorDatabase) -> None:
        self._coll = db["findings"]

    @classmethod
    def from_uri(cls, uri: str, database: str) -> tuple[AsyncIOMotorClient, FindingRepository]:
        client: AsyncIOMotorClient = AsyncIOMotorClient(uri)
        return client, cls(client[database])

    async def ping(self) -> None:
        await self._coll.database.client.admin.command("ping")

    async def update_with_version(
        self,
        finding_id: str,
        tenant_id: str,
        expected_version: int,
        update: dict,
    ) -> Finding | None:
        """Optimistic-concurrency update. Returns the new doc, or None on
        version mismatch / not found."""
        doc = await self._coll.find_one_and_update(
            {"_id": finding_id, "tenant_id": tenant_id, "processing_version": expected_version},
            {"$set": update, "$inc": {"processing_version": 1}},
            return_document=ReturnDocument.AFTER,
        )
        if doc is None:
            return None
        return Finding.model_validate(doc)
