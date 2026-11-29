import asyncio
import json
import uuid
from contextlib import asynccontextmanager

import pytest
from fastapi.testclient import TestClient
from langchain_core.language_models.fake_chat_models import GenericFakeChatModel
from langchain_core.messages import AIMessage, AIMessageChunk
from langchain_core.outputs import ChatGenerationChunk
from langchain_core.tools import tool
from langgraph.checkpoint.memory import InMemorySaver

from chat.service import Assistant, ChatService
from core.dependencies.services import Services
from core.exceptions.errors import YTSoarUnavailable
from core.ytsoar import YTSoarClient
from main import create_app

ALERT_ID = str(uuid.uuid4())


class FakeModel(GenericFakeChatModel):
    """Plays the given replies in order and keeps the prompts it got."""

    prompts: list = []

    def bind_tools(self, tools, **kwargs):
        return self

    def _stream(self, messages, *args, **kwargs):
        self.prompts.append(messages)
        reply = next(self.messages)
        calls = [
            {"name": c["name"], "args": json.dumps(c["args"]), "id": c["id"], "index": 0}
            for c in reply.tool_calls
        ]
        if calls:
            yield ChatGenerationChunk(message=AIMessageChunk("", tool_call_chunks=calls))
        for word in reply.content.split(" ") if reply.content else []:
            yield ChatGenerationChunk(message=AIMessageChunk(word + " "))


@tool
def get_alert(id: str) -> str:
    """Get one alert."""
    if id != ALERT_ID:
        raise ValueError("not found")
    return '{"title": "Phishing email to the CFO"}'


@tool
def list_alerts() -> str:
    """List alerts."""
    return '[{"title": "Phishing email to the CFO"}]'


class FakeYTSoar:
    def __init__(self, down=False):
        self.down = down

    async def tools(self, token):
        if self.down:
            raise YTSoarUnavailable()
        return [get_alert, list_alerts]


def make_client(replies, *, down=False):
    model = FakeModel(messages=iter(replies), prompts=[])
    ytsoar = FakeYTSoar(down)
    chat = ChatService(ytsoar, Assistant(model))
    services = Services(ytsoar=ytsoar, chat=chat, checkpointer=InMemorySaver())

    @asynccontextmanager
    async def live():
        yield services

    return TestClient(create_app(live)), model


def chat(client, body, token="good"):
    response = client.post("/chat", json=body, headers={"Authorization": f"Bearer {token}"})
    events = []
    if response.status_code != 200:
        return response, events
    for block in response.text.strip().split("\n\n"):
        if block:
            name, data = block.split("\n")
            events.append((name.removeprefix("event: "), json.loads(data.removeprefix("data: "))))
    return response, events


def call_tool(name):
    return AIMessage("", tool_calls=[{"name": name, "args": {}, "id": "call-1"}])


def test_health():
    client, _ = make_client([])
    with client:
        assert client.get("/health").json() == {"status": "ok"}


def test_chat_streams_tokens_tools_and_done():
    client, model = make_client([call_tool("list_alerts"), AIMessage("There is one alert.")])
    with client:
        body = {"message": "What is open?", "context": {"type": "alert", "id": ALERT_ID}}
        response, events = chat(client, body)

    assert response.status_code == 200
    assert response.headers["content-type"].startswith("text/event-stream")
    assert events[0] == ("tool", {"name": "list_alerts", "status": "success"})
    assert "".join(e[1]["text"] for e in events if e[0] == "token") == "There is one alert. "
    assert events[-1] == ("done", {})
    system = model.prompts[0][0].content
    assert "Phishing email to the CFO" in system


def test_chat_rejects_a_missing_token():
    client, _ = make_client([])
    with client:
        assert client.post("/chat", json={"message": "hi"}).status_code == 401


def test_chat_returns_502_when_ytsoar_is_down():
    client, _ = make_client([], down=True)
    with client:
        response, _ = chat(client, {"message": "hi"})
    assert response.status_code == 502


def test_chat_sends_an_error_event_when_the_record_cannot_load():
    client, _ = make_client([AIMessage("never")])
    with client:
        body = {"message": "hi", "context": {"type": "alert", "id": str(uuid.uuid4())}}
        _, events = chat(client, body)
    assert events == [("error", {"message": "could not load the open alert"})]


def test_chat_gives_the_model_the_history_and_the_new_message_in_order():
    client, model = make_client([AIMessage("two")])
    history = [{"role": "user", "content": "first"}, {"role": "assistant", "content": "one"}]
    with client:
        chat(client, {"message": "second", "history": history})

    prompt = [(m.type, m.content) for m in model.prompts[0] if m.type != "system"]
    assert prompt == [("human", "first"), ("ai", "one"), ("human", "second")]


def test_ytsoar_client_turns_a_connection_error_into_unavailable():
    # nothing listens on this port
    client = YTSoarClient("http://127.0.0.1:9/api/v1/mcp")

    with pytest.raises(YTSoarUnavailable):
        asyncio.run(client.tools("token"))
