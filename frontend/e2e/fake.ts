import { createServer, type Server } from "node:http";

// An AI provider for the tests: answers any schema with its smallest value.
function gen(s: any): any {
  if (!s) return {};
  if (s.enum) return s.enum[0];
  if (s.anyOf) return gen(s.anyOf[0]);
  const t = Array.isArray(s.type) ? s.type[0] : s.type;
  if (t === "object") return Object.fromEntries(Object.entries(s.properties ?? {}).map(([k, v]) => [k, gen(v)]));
  if (t === "array") return [gen(s.items)];
  if (t === "integer" || t === "number") return s.minimum ?? 1;
  if (t === "boolean") return false;
  if (t === "null") return null;
  return "text";
}

export const calls: { mode: string; path: string; body: any }[] = [];

// baseUrl: http://127.0.0.1:port/<mode>/v1
export async function fake(): Promise<{ url: (m: string) => string; server: Server }> {
  const server = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      const mode = req.url!.split("/")[1];
      let body: any = {};
      try { body = JSON.parse(raw); } catch {}
      calls.push({ mode, path: req.url!, body });
      const send = (code: number, o: any, h: any = {}) => { res.writeHead(code, { "content-type": "application/json", ...h }); res.end(typeof o === "string" ? o : JSON.stringify(o)); };
      if (mode === "e401") return send(401, { error: { message: "Incorrect API key provided", code: "invalid_api_key" } });
      const reply = () => {
        const sch = body.response_format?.json_schema?.schema;
        const content = sch ? JSON.stringify(gen(sch)) : "OK";
        send(200, { id: "x", object: "chat.completion", model: body.model, choices: [{ index: 0, message: { role: "assistant", content }, finish_reason: "stop" }], usage: { prompt_tokens: 1000, completion_tokens: 200 } });
      };
      reply();
    });
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  const port = (server.address() as any).port;
  return { url: (m) => `http://127.0.0.1:${port}/${m}/v1`, server };
}
