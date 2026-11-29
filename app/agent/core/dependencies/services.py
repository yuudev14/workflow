"""The services of the app. The lifespan builds them, and the routes get them with Depends."""

from dataclasses import dataclass
from typing import TYPE_CHECKING

from fastapi import Request

if TYPE_CHECKING:
    from chat.service import ChatService
    from core.ytsoar import YTSoarClient
    from threads.service import ThreadService


@dataclass
class Services:
    ytsoar: "YTSoarClient"
    chat: "ChatService"
    threads: "ThreadService"


def get_chat_service(request: Request) -> "ChatService":
    return request.app.state.services.chat


def get_thread_service(request: Request) -> "ThreadService":
    return request.app.state.services.threads
