from typing import Annotated
from uuid import UUID

from fastapi import APIRouter, Depends, Query

from core.dependencies.auth import CurrentUser, current_user
from core.dependencies.services import get_thread_service
from threads.schemas import Thread, ThreadDetail
from threads.service import ThreadService

router = APIRouter(prefix="/threads")


@router.get("")
async def list_threads(
    user: Annotated[CurrentUser, Depends(current_user)],
    service: Annotated[ThreadService, Depends(get_thread_service)],
    limit: Annotated[int, Query(ge=1, le=100)] = 50,
) -> list[Thread]:
    return await service.list_threads(user.id, limit)


@router.get("/{thread_id}")
async def get_thread(
    thread_id: UUID,
    user: Annotated[CurrentUser, Depends(current_user)],
    service: Annotated[ThreadService, Depends(get_thread_service)],
) -> ThreadDetail:
    return await service.get_thread(user.id, thread_id)
