from uuid import UUID

from psycopg.rows import dict_row
from psycopg_pool import AsyncConnectionPool

from threads.schemas import Thread

TITLE_LENGTH = 80


class ThreadRepository:
    def __init__(self, pool: AsyncConnectionPool):
        self.pool = pool

    async def setup(self) -> None:
        async with self.pool.connection() as conn:
            await conn.execute(
                """CREATE TABLE IF NOT EXISTS agent_threads (
                    user_id TEXT NOT NULL,
                    thread_id UUID NOT NULL,
                    title TEXT NOT NULL,
                    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
                    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
                    PRIMARY KEY (user_id, thread_id)
                )"""
            )
            await conn.execute(
                "CREATE INDEX IF NOT EXISTS agent_threads_recent "
                "ON agent_threads (user_id, updated_at DESC)"
            )

    # the first message is the title, so a later message only moves the thread up the list
    async def touch(self, user_id: str, thread_id: UUID, message: str) -> None:
        title = " ".join(message.split())[:TITLE_LENGTH]
        async with self.pool.connection() as conn:
            await conn.execute(
                "INSERT INTO agent_threads (user_id, thread_id, title) VALUES (%s, %s, %s) "
                "ON CONFLICT (user_id, thread_id) DO UPDATE SET updated_at = now()",
                (user_id, thread_id, title),
            )

    async def recent(self, user_id: str, limit: int) -> list[Thread]:
        rows = await self._fetch(
            "SELECT thread_id, title, created_at, updated_at FROM agent_threads "
            "WHERE user_id = %s ORDER BY updated_at DESC LIMIT %s",
            (user_id, limit),
        )
        return [Thread(**row) for row in rows]

    async def get(self, user_id: str, thread_id: UUID) -> Thread | None:
        rows = await self._fetch(
            "SELECT thread_id, title, created_at, updated_at FROM agent_threads "
            "WHERE user_id = %s AND thread_id = %s",
            (user_id, thread_id),
        )
        return Thread(**rows[0]) if rows else None

    async def _fetch(self, query: str, params: tuple) -> list[dict]:
        async with self.pool.connection() as conn, conn.cursor(row_factory=dict_row) as cur:
            await cur.execute(query, params)
            return await cur.fetchall()
