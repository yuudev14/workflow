from typing import Literal
from uuid import UUID

from pydantic import BaseModel


class Message(BaseModel):
    role: Literal["user", "assistant"]
    text: str


class ThreadMessages(BaseModel):
    thread_id: UUID
    messages: list[Message]
