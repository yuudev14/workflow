"""The entry point: it builds the services, joins the routers and registers the error handlers."""

import logging
from collections.abc import AsyncIterator, Callable
from contextlib import AbstractAsyncContextManager, asynccontextmanager

import httpx
from fastapi import FastAPI
from langchain.chat_models import init_chat_model

from chat.router import router as chat_router
from chat.service import Assistant, ChatService
from core.database.connection import open_database
from core.dependencies.services import Services
from core.exceptions.handlers import register_error_handlers
from core.ytsoar import YTSoarClient
from settings import Settings
from threads.repository import ThreadRepository
from threads.router import router as threads_router
from threads.service import ThreadService


@asynccontextmanager
async def live_services(settings: Settings) -> AsyncIterator[Services]:
    api = httpx.AsyncClient(base_url=settings.ytsoar_api_url, timeout=10)
    try:
        async with open_database(settings.agent_database_url) as (pool, checkpointer):
            repository = ThreadRepository(pool)
            await repository.setup()
            assistant = Assistant(init_chat_model(settings.agent_model), checkpointer)
            ytsoar = YTSoarClient(api, f"{settings.ytsoar_api_url}/api/v1/mcp")
            yield Services(
                ytsoar=ytsoar,
                chat=ChatService(ytsoar, repository, assistant),
                threads=ThreadService(repository, assistant),
            )
    finally:
        await api.aclose()


def create_app(services: Callable[[], AbstractAsyncContextManager[Services]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI):
        async with services() as ready:
            app.state.services = ready
            yield

    app = FastAPI(title="YTSoar agent", lifespan=lifespan)
    register_error_handlers(app)
    app.include_router(chat_router)
    app.include_router(threads_router)

    @app.get("/health")
    async def health() -> dict:
        return {"status": "ok"}

    return app


def main() -> FastAPI:
    logging.basicConfig(level=logging.INFO)
    settings = Settings()
    return create_app(lambda: live_services(settings))
