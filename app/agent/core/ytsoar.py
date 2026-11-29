"""The YTSoar API as the agent uses it: who the user is, and the tools of the user."""

import logging
from collections.abc import Iterator
from contextlib import contextmanager

import httpx
from langchain_core.tools import BaseTool
from langchain_mcp_adapters.client import MultiServerMCPClient

from core.exceptions.errors import Unauthorized, YTSoarUnavailable

log = logging.getLogger("agent")


@contextmanager
def ytsoar_errors() -> Iterator[None]:
    try:
        yield
    except Unauthorized:
        raise
    except Exception as err:
        log.exception("could not reach YTSoar")
        raise YTSoarUnavailable() from err


class YTSoarClient:
    def __init__(self, api: httpx.AsyncClient, mcp_url: str):
        self.api = api
        self.mcp_url = mcp_url

    async def whoami(self, token: str) -> str:
        with ytsoar_errors():
            response = await self.api.get(
                "/api/v1/auth/me", headers={"Authorization": f"Bearer {token}"}
            )
            if response.status_code == 401:
                raise Unauthorized()
            response.raise_for_status()
            return response.json()["user"]["id"]

    async def tools(self, token: str) -> list[BaseTool]:
        client = MultiServerMCPClient(
            {
                "ytsoar": {
                    "transport": "streamable_http",
                    "url": self.mcp_url,
                    "headers": {"Authorization": f"Bearer {token}"},
                }
            }
        )
        with ytsoar_errors():
            return await client.get_tools()
