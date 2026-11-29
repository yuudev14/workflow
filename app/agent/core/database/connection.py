"""The agent database: the LangGraph checkpointer for runs that pause, for example for approval."""

from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

from langgraph.checkpoint.postgres.aio import AsyncPostgresSaver
from psycopg_pool import AsyncConnectionPool


@asynccontextmanager
async def open_database(url: str) -> AsyncIterator[AsyncPostgresSaver]:
    pool = AsyncConnectionPool(url, kwargs={"autocommit": True, "prepare_threshold": 0}, open=False)
    await pool.open()
    try:
        checkpointer = AsyncPostgresSaver(pool)
        await checkpointer.setup()
        yield checkpointer
    finally:
        await pool.close()
