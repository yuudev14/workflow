import asyncio
import json
import os
import uuid
from contextlib import asynccontextmanager
from datetime import UTC, datetime, timedelta

import httpx
import pytest
from fastapi.testclient import TestClient
from langchain_core.language_models.fake_chat_models import GenericFakeChatModel
from langchain_core.messages import AIMessage, AIMessageChunk
from langchain_core.outputs import ChatGenerationChunk
from langchain_core.tools import tool
from langgraph.checkpoint.memory import InMemorySaver
from psycopg_pool import AsyncConnectionPool

from chat.service import Assistant, ChatService
from core.dependencies.services import Services
from core.exceptions.errors import Unauthorized, YTSoarUnavailable
from core.ytsoar import YTSoarClient
from main import create_app
from threads.repository import ThreadRepository
from threads.schemas import Thread
from threads.service import ThreadService

ALERT_ID = str(uuid.uuid4())


class MemoryThreads:
    """Keeps the sessions in a dict, with a clock that moves one second on each write."""

    def __init__(self):
        self.rows: dict[tuple[str, uuid.UUID], Thread] = {}
        self.ticks = 0

    async def touch(self, user_id, thread_id, message):
        self.ticks += 1
        now = datetime(2026, 1, 1, tzinfo=UTC) + timedelta(seconds=self.ticks)
        key = (user_id, thread_id)
        row = self.rows.get(key) or Thread(
            thread_id=thread_id, title=message, created_at=now, updated_at=now
        )
        self.rows[key] = row.model_copy(update={"updated_at": now})

    async def recent(self, user_id, limit):
        rows = [row for (owner, _), row in self.rows.items() if owner == user_id]
        return sorted(rows, key=lambda row: row.updated_at, reverse=True)[:limit]

    async def get(self, user_id, thread_id):
        return self.rows.get((user_id, thread_id))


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
    def __init__(self, whoami):
        self.whoami = whoami

    async def tools(self, token):
        return [get_alert, list_alerts]


async def good_user(token):
    if token != "good":
        raise Unauthorized()
    return "user-1"


def make_client(replies, *, whoami=None):
    model = FakeModel(messages=iter(replies), prompts=[])
    assistant = Assistant(model, InMemorySaver())
    ytsoar, threads = FakeYTSoar(whoami or good_user), MemoryThreads()
    services = Services(
        ytsoar=ytsoar,
        chat=ChatService(ytsoar, threads, assistant),
        threads=ThreadService(threads, assistant),
    )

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
        raise YTSoarUnavailable()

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


async def as_user_id(token):
    return token


def get(client, path, token="good"):
    return client.get(path, headers={"Authorization": f"Bearer {token}"})


def test_threads_list_the_sessions_of_the_user_newest_first():
    first, second = str(uuid.uuid4()), str(uuid.uuid4())
    replies = [AIMessage("a"), AIMessage("b"), AIMessage("c"), AIMessage("d")]
    client, _ = make_client(replies, whoami=as_user_id)
    with client:
        chat(client, {"thread_id": first, "message": "first question"}, token="user-1")
        chat(client, {"thread_id": second, "message": "other"}, token="user-1")
        chat(client, {"thread_id": str(uuid.uuid4()), "message": "not mine"}, token="user-2")
        chat(client, {"thread_id": first, "message": "again"}, token="user-1")

        listed = get(client, "/threads", token="user-1").json()

    assert [t["thread_id"] for t in listed] == [first, second]
    assert listed[0]["title"] == "first question"


def test_thread_returns_the_saved_messages_without_the_tool_turns(thread_id):
    client, _ = make_client([call_tool("list_alerts"), AIMessage("There is one alert.")])
    with client:
        chat(client, {"thread_id": thread_id, "message": "What is open?"})
        thread = get(client, f"/threads/{thread_id}").json()

    assert thread["thread_id"] == thread_id
    assert thread["messages"] == [
        {"role": "user", "text": "What is open?"},
        {"role": "assistant", "text": "There is one alert. "},
    ]


def test_thread_of_another_user_is_not_found(thread_id):
    client, _ = make_client([AIMessage("hi")], whoami=as_user_id)
    with client:
        chat(client, {"thread_id": thread_id, "message": "hi"}, token="user-1")
        assert get(client, f"/threads/{thread_id}", token="user-2").status_code == 404
        assert get(client, "/threads", token="user-2").json() == []


def test_threads_reject_a_missing_or_bad_token(thread_id):
    client, _ = make_client([])
    with client:
        assert client.get("/threads").status_code == 401
        assert get(client, "/threads", token="bad").status_code == 401
        assert get(client, f"/threads/{thread_id}", token="bad").status_code == 401


@pytest.mark.skipif(not os.getenv("TEST_AGENT_DATABASE_URL"), reason="needs a Postgres database")
def test_postgres_threads_keep_the_title_and_move_a_used_thread_up():
    async def run():
        pool = AsyncConnectionPool(
            os.environ["TEST_AGENT_DATABASE_URL"],
            kwargs={"autocommit": True, "prepare_threshold": 0},
            open=False,
        )
        await pool.open()
        try:
            store = ThreadRepository(pool)
            await store.setup()
            user, first, second = str(uuid.uuid4()), uuid.uuid4(), uuid.uuid4()
            await store.touch(user, first, "first  question\nhere " + "x" * 100)
            await store.touch(user, second, "second question")
            await store.touch(user, first, "a later message")

            listed = await store.recent(user, 10)
            assert [t.thread_id for t in listed] == [first, second]
            assert listed[0].title == ("first question here " + "x" * 100)[:80]
            assert await store.recent(str(uuid.uuid4()), 10) == []
            assert await store.get(str(uuid.uuid4()), first) is None
        finally:
            await pool.close()

    asyncio.run(run())


def test_ytsoar_client_turns_http_errors_into_domain_errors():
    def reply(request):
        match request.headers["authorization"]:
            case "Bearer good":
                return httpx.Response(200, json={"user": {"id": "user-1"}})
            case "Bearer bad":
                return httpx.Response(401)
            case _:
                raise httpx.ConnectError("down")

    api = httpx.AsyncClient(transport=httpx.MockTransport(reply), base_url="http://ytsoar")
    client = YTSoarClient(api, "http://ytsoar/api/v1/mcp")

    async def run():
        assert await client.whoami("good") == "user-1"
        with pytest.raises(Unauthorized):
            await client.whoami("bad")
        with pytest.raises(YTSoarUnavailable):
            await client.whoami("down")

    asyncio.run(run())
