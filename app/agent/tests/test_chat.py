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

from agent.app import Deps, Unauthorized, create_app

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


def make_client(replies, *, whoami=None):
    model = FakeModel(messages=iter(replies), prompts=[])

    async def load_tools(token):
        return [get_alert, list_alerts]

    async def default_whoami(token):
        if token != "good":
            raise Unauthorized()
        return "user-1"

    @asynccontextmanager
    async def deps():
        yield Deps(
            model=model,
            load_tools=load_tools,
            whoami=whoami or default_whoami,
            checkpointer=InMemorySaver(),
        )

    return TestClient(create_app(deps)), model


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


@pytest.fixture
def thread_id():
    return str(uuid.uuid4())


def test_health():
    client, _ = make_client([])
    with client:
        assert client.get("/health").json() == {"status": "ok"}


def test_chat_streams_tokens_tools_and_done(thread_id):
    client, model = make_client([call_tool("list_alerts"), AIMessage("There is one alert.")])
    with client:
        body = {"thread_id": thread_id, "message": "What is open?"}
        body["context"] = {"type": "alert", "id": ALERT_ID}
        response, events = chat(client, body)

    assert response.status_code == 200
    assert response.headers["content-type"].startswith("text/event-stream")
    assert events[0] == ("tool", {"name": "list_alerts", "status": "success"})
    assert "".join(e[1]["text"] for e in events if e[0] == "token") == "There is one alert. "
    assert events[-1] == ("done", {})
    system = model.prompts[0][0].content
    assert "Phishing email to the CFO" in system


def test_chat_rejects_a_missing_or_bad_token(thread_id):
    client, _ = make_client([])
    with client:
        body = {"thread_id": thread_id, "message": "hi"}
        assert client.post("/chat", json=body).status_code == 401
        assert chat(client, body, token="bad")[0].status_code == 401


def test_chat_returns_502_when_ytsoar_is_down(thread_id):
    async def whoami(token):
        raise ConnectionError("down")

    client, _ = make_client([], whoami=whoami)
    with client:
        response, _ = chat(client, {"thread_id": thread_id, "message": "hi"})
    assert response.status_code == 502


def test_chat_sends_an_error_event_when_the_record_cannot_load(thread_id):
    client, _ = make_client([AIMessage("never")])
    with client:
        body = {"thread_id": thread_id, "message": "hi"}
        body["context"] = {"type": "alert", "id": str(uuid.uuid4())}
        _, events = chat(client, body)
    assert events == [("error", {"message": "could not load the open alert"})]


def test_chat_keeps_the_history_of_each_user_apart(thread_id):
    users = iter(["user-1", "user-1", "user-2"])

    async def whoami(token):
        return next(users)

    client, model = make_client(
        [AIMessage("one"), AIMessage("two"), AIMessage("three")], whoami=whoami
    )
    with client:
        for message in ["first", "second", "third"]:
            chat(client, {"thread_id": thread_id, "message": message})

    def humans(prompt):
        return [m.content for m in prompt if m.type == "human"]

    assert humans(model.prompts[1]) == ["first", "second"]
    assert humans(model.prompts[2]) == ["third"]
