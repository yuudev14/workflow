"""The services of the app. The lifespan builds them, and the routes get them with Depends."""

from dataclasses import dataclass
from typing import TYPE_CHECKING

from fastapi import Request

if TYPE_CHECKING:
    from langgraph.checkpoint.base import BaseCheckpointSaver

    from chat.service import ChatService
    from core.ytsoar import YTSoarClient


@dataclass
class Services:
    ytsoar: "YTSoarClient"
    chat: "ChatService"
    # no route uses it yet: the chat is stateless, and the runs that pause for approval will use it
    checkpointer: "BaseCheckpointSaver"


def get_chat_service(request: Request) -> "ChatService":
    return request.app.state.services.chat
