from typing import Annotated
from uuid import UUID

from fastapi import APIRouter, Depends

from core.dependencies.auth import CurrentUser, current_user
from core.dependencies.services import get_thread_service
from threads.schemas import ThreadMessages
from threads.service import ThreadService

router = APIRouter(prefix="/threads")


@router.get("/{thread_id}")
async def get_thread_messages(
    thread_id: UUID,
    user: Annotated[CurrentUser, Depends(current_user)],
    service: Annotated[ThreadService, Depends(get_thread_service)],
) -> ThreadMessages:
    return await service.get_messages(user.id, thread_id)
