from datetime import datetime
from typing import Literal
from uuid import UUID

from pydantic import BaseModel


class Thread(BaseModel):
    thread_id: UUID
    title: str
    created_at: datetime
    updated_at: datetime


class Message(BaseModel):
    role: Literal["user", "assistant"]
    text: str


class ThreadDetail(Thread):
    messages: list[Message]
