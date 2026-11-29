import json
import logging
from collections.abc import AsyncIterator
from typing import Annotated

from fastapi import APIRouter, Depends
from fastapi.responses import StreamingResponse

from chat.schemas import ChatRequest
from chat.service import ChatService, RecordNotLoaded
from core.dependencies.auth import CurrentUser, current_user
from core.dependencies.services import get_chat_service

log = logging.getLogger("agent")

router = APIRouter()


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


@router.post("/chat")
async def chat(
    body: ChatRequest,
    user: Annotated[CurrentUser, Depends(current_user)],
    service: Annotated[ChatService, Depends(get_chat_service)],
) -> StreamingResponse:
    events = await service.chat(user.id, user.token, body)
    return StreamingResponse(
        to_sse(events),
        media_type="text/event-stream",
        # nginx must not hold the tokens back
        headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
    )
