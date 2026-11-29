from typing import Literal
from uuid import UUID

from pydantic import BaseModel, Field


class OpenRecord(BaseModel):
    type: Literal["alert", "incident", "playbook"]
    id: UUID


class Message(BaseModel):
    role: Literal["user", "assistant"]
    content: str


class ChatRequest(BaseModel):
    message: str = Field(min_length=1, max_length=8000)
    # the earlier messages of the chat. The agent keeps nothing, so the caller sends them.
    history: list[Message] = []
    context: OpenRecord | None = None
