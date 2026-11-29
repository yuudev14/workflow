from typing import Literal
from uuid import UUID

from pydantic import BaseModel, Field


class OpenRecord(BaseModel):
    type: Literal["alert", "incident", "playbook"]
    id: UUID


class ChatRequest(BaseModel):
    thread_id: UUID
    message: str = Field(min_length=1, max_length=8000)
    context: OpenRecord | None = None
