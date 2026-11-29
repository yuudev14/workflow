"""The YTSoar API as the agent uses it: the MCP tools of the user."""

import logging

from langchain_core.tools import BaseTool
from langchain_mcp_adapters.client import MultiServerMCPClient

from core.exceptions.errors import YTSoarUnavailable

log = logging.getLogger("agent")


class YTSoarClient:
    def __init__(self, mcp_url: str):
        self.mcp_url = mcp_url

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
        try:
            return await client.get_tools()
        except Exception as err:
            log.exception("could not reach YTSoar")
            raise YTSoarUnavailable() from err
