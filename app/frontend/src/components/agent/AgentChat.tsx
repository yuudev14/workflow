import { useEffect, useRef, useState } from "react";
import { matchPath, useLocation } from "react-router";
import Markdown from "react-markdown";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { History, MessageSquare, Plus, SendHorizontal, Wrench } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Textarea } from "@/components/ui/textarea";
import { usePermission } from "@/hooks/usePermission";
import AgentService, { AgentError } from "@/services/agent/agent";
import { OpenRecord } from "@/services/agent/agent.schema";

type Message =
  | { role: "user"; text: string }
  | { role: "assistant"; text: string; tools: { name: string; status: string }[]; error?: string };

type AssistantMessage = Extract<Message, { role: "assistant" }>;

const RECORD_ROUTES = [
  { path: "/alerts/:id", type: "alert" },
  { path: "/incidents/:id", type: "incident" },
  { path: "/playbooks/:id/*", type: "playbook" },
] as const;

// the API refuses any other id with a 400, so the button is not shown for it
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const MARKDOWN_STYLES =
  "text-sm [&_p]:my-2 [&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-5 " +
  "[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_pre]:my-2 [&_pre]:overflow-x-auto [&_pre]:rounded " +
  "[&_pre]:bg-muted [&_pre]:p-2 [&_a]:underline";

const errorText = (err: unknown): string => {
  if (err instanceof AgentError && err.status === 403) return "You cannot use the assistant.";
  if (err instanceof AgentError && err.status === 401) return "Your session ended. Sign in again.";
  return "The assistant is not available.";
};

const ChatList = ({ onPick }: { onPick: (id: string) => void }) => {
  const { data, isPending, isError } = useQuery({ queryKey: ["agent-threads"], queryFn: AgentService.getThreads });

  if (isPending && !isError) return <p className="text-sm text-muted-foreground">Loading...</p>;
  if (isError) return <p role="alert" className="text-sm text-destructive">The chats could not load.</p>;
  if (data.entries.length === 0) return <p className="text-sm text-muted-foreground">No chats yet.</p>;
  return (
    <ul className="space-y-1">
      {data.entries.map((thread) => (
        <li key={thread.thread_id}>
          <Button variant="ghost" className="h-auto w-full justify-start whitespace-normal text-left" onClick={() => onPick(thread.thread_id)}>
            {thread.title}
          </Button>
        </li>
      ))}
    </ul>
  );
};

// The state lives here and not in the sheet, so closing the panel does not stop an answer.
// The parent gives a new key for each record, so a new record starts a new chat.
const ChatSession = ({ record }: { record: OpenRecord }) => {
  const [open, setOpen] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [threadId, setThreadId] = useState<string>(() => crypto.randomUUID());
  const [showList, setShowList] = useState(false);
  const [loadError, setLoadError] = useState("");
  const queryClient = useQueryClient();
  const abort = useRef<AbortController | null>(null);
  const bottom = useRef<HTMLDivElement>(null);

  useEffect(() => () => abort.current?.abort(), []);
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" });
  }, [messages, open]);

  const updateAnswer = (change: (answer: AssistantMessage) => AssistantMessage) =>
    setMessages((all) =>
      all.map((m, i) => (i === all.length - 1 && m.role === "assistant" ? change(m) : m)),
    );

  const startChat = (id: string, saved: Message[]) => {
    setThreadId(id);
    setMessages(saved);
    setLoadError("");
    setShowList(false);
  };

  const openChat = async (id: string) => {
    try {
      const thread = await AgentService.getThread(id);
      const saved = thread.messages.map((m): Message =>
        m.role === "user" ? { role: "user", text: m.content } : { role: "assistant", text: m.content, tools: [] },
      );
      startChat(id, saved);
    } catch {
      setLoadError("The messages could not load.");
    }
  };

  const send = async () => {
    const message = draft.trim();
    if (!message || busy) return;
    setDraft("");
    setBusy(true);
    setMessages((all) => [
      ...all,
      { role: "user", text: message },
      { role: "assistant", text: "", tools: [] },
    ]);

    const controller = new AbortController();
    abort.current = controller;
    let ended = false;
    try {
      await AgentService.chat(
        { thread_id: threadId, message, context: record },
        (event) => {
          if (event.type === "token") {
            updateAnswer((a) => ({ ...a, text: a.text + event.text }));
          } else if (event.type === "tool") {
            updateAnswer((a) => ({ ...a, tools: [...a.tools, { name: event.name, status: event.status }] }));
          } else if (event.type === "error") {
            ended = true;
            updateAnswer((a) => ({ ...a, error: event.message }));
          } else {
            ended = true;
          }
        },
        controller.signal,
      );
      if (!ended) updateAnswer((a) => ({ ...a, error: "The answer stopped early." }));
    } catch (err) {
      if (controller.signal.aborted) return;
      updateAnswer((a) => ({ ...a, error: errorText(err) }));
    } finally {
      setBusy(false);
      void queryClient.invalidateQueries({ queryKey: ["agent-threads"] });
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button size="icon" aria-label="Open assistant" className="fixed bottom-4 right-4 z-40 h-12 w-12 rounded-full shadow-lg">
          <MessageSquare />
        </Button>
      </SheetTrigger>
      <SheetContent className="flex w-full flex-col gap-0 p-0 sm:max-w-md">
        <SheetHeader className="border-b p-4">
          <SheetTitle>Assistant</SheetTitle>
          <SheetDescription>Ask a question about this {record.type}.</SheetDescription>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" disabled={busy} onClick={() => setShowList((v) => !v)}>
              <History /> Chats
            </Button>
            <Button variant="outline" size="sm" disabled={busy} onClick={() => startChat(crypto.randomUUID(), [])}>
              <Plus /> New chat
            </Button>
          </div>
        </SheetHeader>

        <div className="flex-1 space-y-4 overflow-y-auto p-4">
          {loadError && (
            <p role="alert" className="text-sm text-destructive">
              {loadError}
            </p>
          )}
          {showList && <ChatList onPick={(id) => void openChat(id)} />}
          {!showList && messages.length === 0 && (
            <p className="text-sm text-muted-foreground">
              The assistant reads the data that you can see. It cannot change anything.
            </p>
          )}
          {!showList && messages.map((m, i) =>
            m.role === "user" ? (
              <div key={i} className="ml-8 whitespace-pre-wrap rounded-md bg-primary px-3 py-2 text-sm text-primary-foreground">
                {m.text}
              </div>
            ) : (
              <div key={i} className="mr-4 space-y-1">
                {m.tools.map((tool, n) => (
                  <div key={n} className="flex items-center gap-1 text-xs text-muted-foreground">
                    <Wrench className="h-3 w-3" />
                    {tool.status === "error" ? `${tool.name} failed` : `Ran ${tool.name}`}
                  </div>
                ))}
                {m.text ? (
                  <div className={MARKDOWN_STYLES}>
                    <Markdown
                      // an image URL can send data out, and the answer can quote text from outside senders
                      disallowedElements={["img"]}
                      components={{ a: ({ node: _node, ...props }) => <a {...props} target="_blank" rel="noreferrer noopener" /> }}
                    >
                      {m.text}
                    </Markdown>
                  </div>
                ) : (
                  !m.error && busy && i === messages.length - 1 && <p className="text-sm text-muted-foreground">Thinking...</p>
                )}
                {m.error && (
                  <p role="alert" className="text-sm text-destructive">
                    {m.error}
                  </p>
                )}
              </div>
            ),
          )}
          <div ref={bottom} />
        </div>

        <form
          className="flex items-end gap-2 border-t p-4"
          onSubmit={(event) => {
            event.preventDefault();
            void send();
          }}
        >
          <Textarea
            aria-label="Message"
            value={draft}
            maxLength={8000}
            disabled={busy}
            placeholder="Ask a question"
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                void send();
              }
            }}
          />
          <Button type="submit" size="icon" aria-label="Send" disabled={busy || !draft.trim()}>
            <SendHorizontal />
          </Button>
        </form>
      </SheetContent>
    </Sheet>
  );
};

const AgentChat = () => {
  const { pathname } = useLocation();
  const allowed = usePermission("agent", "execute");

  if (!allowed) return null;
  for (const route of RECORD_ROUTES) {
    const id = matchPath(route.path, pathname)?.params.id;
    if (id && UUID.test(id)) {
      return <ChatSession key={`${route.type}:${id}`} record={{ type: route.type, id }} />;
    }
  }
  return null;
};

export default AgentChat;
