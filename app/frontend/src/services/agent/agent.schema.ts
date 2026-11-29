export type OpenRecord = {
  type: "alert" | "incident" | "playbook";
  id: string;
};

export type ChatRequest = {
  thread_id: string;
  message: string;
  context?: OpenRecord;
};

// The events of the chat stream. `done` or `error` ends an answer.
export type ChatEvent =
  | { type: "token"; text: string }
  | { type: "tool"; name: string; status: "success" | "error" }
  | { type: "done" }
  | { type: "error"; message: string };

export type Thread = {
  thread_id: string;
  title: string;
  created_at: string;
  updated_at: string;
};

export type ThreadDetail = Thread & {
  messages: { role: "user" | "assistant"; content: string; created_at: string }[];
};
