import settings from "@/settings";
import apiClient, { refreshSession } from "@/services/common/client";
import { EntryResponse } from "@/services/common/schema";
import { ChatEvent, ChatRequest, Thread, ThreadDetail } from "./agent.schema";

export class AgentError extends Error {
  constructor(public status: number) {
    super(`the assistant answered with status ${status}`);
  }
}

const EVENTS = ["token", "tool", "done", "error"];

// A block that is not a known event is ignored.
const parseBlock = (block: string): ChatEvent | null => {
  let name = "";
  let data = "";
  for (const line of block.split("\n")) {
    if (line.startsWith("event: ")) name = line.slice(7);
    if (line.startsWith("data: ")) data = line.slice(6);
  }
  if (!EVENTS.includes(name)) return null;
  try {
    return { type: name, ...JSON.parse(data) } as ChatEvent;
  } catch {
    return null;
  }
};

export default class AgentService {
  private static URL = settings.BASE_URL.AUTH_SERVICE_API + "/api/v1/agent/chat";
  private static THREADS_URL = settings.BASE_URL.AUTH_SERVICE_API + "/api/v1/agent/threads";

  public static getThreads = async (): Promise<EntryResponse<Thread>> => {
    const res = await apiClient.get(this.THREADS_URL);
    return res.data;
  };

  public static getThread = async (id: string): Promise<ThreadDetail> => {
    const res = await apiClient.get(`${this.THREADS_URL}/${id}`);
    return res.data;
  };

  private static post = (body: ChatRequest, signal: AbortSignal) =>
    fetch(this.URL, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal,
    });

  // Sends one message and calls onEvent for each event of the answer, as it comes.
  public static chat = async (
    body: ChatRequest,
    onEvent: (event: ChatEvent) => void,
    signal: AbortSignal,
  ): Promise<void> => {
    let res = await this.post(body, signal);
    if (res.status === 401) {
      // a fetch does not pass the axios interceptor, so the session is renewed here, once
      try {
        await refreshSession();
      } catch {
        throw new AgentError(401);
      }
      res = await this.post(body, signal);
    }
    if (!res.ok || !res.body) throw new AgentError(res.status);

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let pending = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return;
      // a read can cut an event in any place, so the text waits for the blank line
      pending += decoder.decode(value, { stream: true });
      for (let end = pending.indexOf("\n\n"); end >= 0; end = pending.indexOf("\n\n")) {
        const event = parseBlock(pending.slice(0, end));
        pending = pending.slice(end + 2);
        if (event) onEvent(event);
      }
    }
  };
}
