from uuid import UUID

from chat.service import Assistant
from core.exceptions.errors import NotFound
from threads.schemas import ThreadMessages


class ThreadService:
    def __init__(self, assistant: Assistant):
        self.assistant = assistant

    async def get_messages(self, user_id: str, thread_id: UUID) -> ThreadMessages:
        messages = await self.assistant.history(user_id, thread_id)
        if messages is None:
            raise NotFound("thread not found")
        return ThreadMessages(thread_id=thread_id, messages=messages)
