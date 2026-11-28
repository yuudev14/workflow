"""The HTTP side of the agent service: settings, the chat route and the live dependencies."""

import json
import logging
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import AbstractAsyncContextManager, asynccontextmanager
from dataclasses import dataclass

import httpx
from fastapi import FastAPI, Header, HTTPException, Request
from fastapi.responses import StreamingResponse
from langchain.chat_models import init_chat_model
from langchain_core.language_models import BaseChatModel
from langchain_core.tools import BaseTool
from langchain_mcp_adapters.client import MultiServerMCPClient
from langgraph.checkpoint.base import BaseCheckpointSaver
from langgraph.checkpoint.postgres.aio import AsyncPostgresSaver
from psycopg_pool import AsyncConnectionPool
from pydantic_settings import BaseSettings

from agent.assistant import ChatRequest, RecordNotLoaded, stream_chat

log = logging.getLogger("agent")


class Settings(BaseSettings):
    # provider:model, for example anthropic:claude-sonnet-5-5. The provider key comes from its
    # own variable (ANTHROPIC_API_KEY and so on).
    agent_model: str
    ytsoar_api_url: str = "http://ytsoar_api:8080"
    agent_database_url: str


class Unauthorized(Exception):
    pass


@dataclass
class Deps:
    model: BaseChatModel
    load_tools: Callable[[str], Awaitable[list[BaseTool]]]
    whoami: Callable[[str], Awaitable[str]]
    checkpointer: BaseCheckpointSaver


@asynccontextmanager
async def live_deps(settings: Settings) -> AsyncIterator[Deps]:
    api = httpx.AsyncClient(base_url=settings.ytsoar_api_url, timeout=10)

    async def whoami(token: str) -> str:
        response = await api.get("/api/v1/auth/me", headers={"Authorization": f"Bearer {token}"})
        if response.status_code == 401:
            raise Unauthorized()
        response.raise_for_status()
        return response.json()["user"]["id"]

    async def load_tools(token: str) -> list[BaseTool]:
        client = MultiServerMCPClient(
            {
                "ytsoar": {
                    "transport": "streamable_http",
                    "url": f"{settings.ytsoar_api_url}/api/v1/mcp",
                    "headers": {"Authorization": f"Bearer {token}"},
                }
            }
        )
        return await client.get_tools()

    pool = AsyncConnectionPool(
        settings.agent_database_url,
        kwargs={"autocommit": True, "prepare_threshold": 0},
        open=False,
    )
    await pool.open()
    try:
        checkpointer = AsyncPostgresSaver(pool)
        await checkpointer.setup()
        yield Deps(
            model=init_chat_model(settings.agent_model),
            load_tools=load_tools,
            whoami=whoami,
            checkpointer=checkpointer,
        )
    finally:
        await pool.close()
        await api.aclose()


def bearer(authorization: str | None) -> str:
    scheme, _, token = (authorization or "").partition(" ")
    if scheme.lower() != "bearer" or not token.strip():
        raise HTTPException(401, "unauthorized")
    return token.strip()


def sse(event: dict) -> str:
    return f"event: {event['event']}\ndata: {json.dumps(event['data'])}\n\n"


async def to_sse(events: AsyncIterator[dict]) -> AsyncIterator[str]:
    try:
        async for event in events:
            yield sse(event)
    except RecordNotLoaded as err:
        yield sse({"event": "error", "data": {"message": str(err)}})
    except Exception:
        log.exception("chat failed")
        yield sse({"event": "error", "data": {"message": "the assistant failed"}})


def create_app(deps: Callable[[], AbstractAsyncContextManager[Deps]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI):
        async with deps() as ready:
            app.state.deps = ready
            yield

    app = FastAPI(title="YTSoar agent", lifespan=lifespan)

    @app.get("/health")
    async def health() -> dict:
        return {"status": "ok"}

    @app.post("/chat")
    async def chat(
        body: ChatRequest, request: Request, authorization: str | None = Header(None)
    ) -> StreamingResponse:
        token = bearer(authorization)
        ready: Deps = request.app.state.deps
        try:
            user_id = await ready.whoami(token)
            tools = await ready.load_tools(token)
        except Unauthorized as err:
            raise HTTPException(401, "unauthorized") from err
        except Exception as err:
            log.exception("could not reach YTSoar")
            raise HTTPException(502, "could not reach YTSoar") from err

        events = stream_chat(ready.model, tools, ready.checkpointer, user_id, body)
        return StreamingResponse(
            to_sse(events),
            media_type="text/event-stream",
            # nginx must not hold the tokens back
            headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
        )

    return app


def main() -> FastAPI:
    logging.basicConfig(level=logging.INFO)
    settings = Settings()
    return create_app(lambda: live_deps(settings))
