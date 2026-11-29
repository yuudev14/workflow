from uuid import UUID

from chat.service import Assistant
from core.exceptions.errors import NotFound
from threads.repository import ThreadRepository
from threads.schemas import Thread, ThreadDetail


class ThreadService:
    def __init__(self, threads: ThreadRepository, assistant: Assistant):
        self.threads = threads
        self.assistant = assistant

    async def list_threads(self, user_id: str, limit: int) -> list[Thread]:
        return await self.threads.recent(user_id, limit)

    async def get_thread(self, user_id: str, thread_id: UUID) -> ThreadDetail:
        thread = await self.threads.get(user_id, thread_id)
        if thread is None:
            raise NotFound("thread not found")
        messages = await self.assistant.history(user_id, thread_id)
        return ThreadDetail(**thread.model_dump(), messages=messages)
