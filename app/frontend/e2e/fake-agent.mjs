// A fake agent for the browser tests. It speaks the stream of the real agent. The message
// picks the answer: "boom" ends with an error event, and "down" fails with a 500.
import http from "node:http";

const send = (res, event, data) => res.write(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

http
  .createServer((req, res) => {
    if (req.method !== "POST" || req.url !== "/chat") {
      res.writeHead(404).end();
      return;
    }
    let raw = "";
    req.on("data", (chunk) => (raw += chunk));
    req.on("end", async () => {
      const { message, context } = JSON.parse(raw);
      if (message === "down") {
        res.writeHead(500).end();
        return;
      }

      res.writeHead(200, { "Content-Type": "text/event-stream" });
      send(res, "tool", { name: `get_${context?.type}`, status: "success" });
      if (message === "boom") {
        send(res, "token", { text: "Let me look" });
        send(res, "error", { message: "the assistant failed" });
        res.end();
        return;
      }
      // the pieces come one by one, so the test sees a stream
      for (const text of ["Opened ", `${context?.type} `, `${context?.id}`, "."]) {
        send(res, "token", { text });
        await wait(50);
      }
      send(res, "done", {});
      res.end();
    });
  })
  .listen(8091);
