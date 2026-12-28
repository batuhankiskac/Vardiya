import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import { createServer as tlsServer } from "node:https";
import { connect as dial, createServer as portServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { Page } from "@playwright/test";

const root = path.resolve(import.meta.dirname, "../..");
export const sql = (data: string, q: string, write = false) => {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout=5000");
  try { if (write) { db.exec(q); return []; } return db.prepare(q).all() as Record<string, any>[]; } finally { db.close(); }
};
const ids = new Map<string, number>();
const bdir = path.join(root, "frontend/bindings/github.com/batuhankiskac/vardiya/services");
for (const f of readdirSync(bdir).filter((f) => f.endsWith("service.ts"))) {
  const src = readFileSync(path.join(bdir, f), "utf8");
  for (const m of src.matchAll(/export function (\w+)\([\s\S]*?ByID\((\d+)/g)) ids.set(f.replace(".ts", "") + "." + m[1].toLowerCase(), Number(m[2]));
}
/** Calls a service of the app, as another window would. */
export async function svc(page: Page, name: string, ...args: unknown[]): Promise<any> {
  const methodID = ids.get(name.toLowerCase());
  if (!methodID) throw new Error("no " + name);
  const r = await page.evaluate(async ([methodID, args]) => {
    const r = await fetch("/wails/runtime", { method: "POST", headers: { "content-type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": "k" + Math.random(), methodID, args } }) });
    return { ok: r.ok, text: await r.text() };
  }, [methodID, args] as const);
  if (!r.ok) throw new Error(name + ": " + r.text);
  try { return JSON.parse(r.text); } catch { return r.text; }
}
export interface Posting { id: number; title: string; city?: string; text?: string }
export const board = {} as Record<string, { jobs?: Posting[]; raw?: string; code?: number; delay?: number; headers?: Record<string, string> }>;
export const seen: string[] = [];
export async function boards() {
  const dir = mkdtempSync(path.join(tmpdir(), "r93b-ca-"));
  const f = (n: string) => path.join(dir, n);
  writeFileSync(f("ext"), "subjectAltName=DNS:boards-api.greenhouse.io,DNS:api.lever.co\n");
  const ssl = (...a: string[]) => execFileSync("openssl", a, { stdio: "ignore" });
  ssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", f("ca.key"), "-out", f("ca.pem"), "-days", "2", "-subj", "/CN=r93b");
  ssl("req", "-newkey", "rsa:2048", "-nodes", "-keyout", f("k.pem"), "-out", f("c.csr"), "-subj", "/CN=boards");
  ssl("x509", "-req", "-in", f("c.csr"), "-CA", f("ca.pem"), "-CAkey", f("ca.key"), "-CAcreateserial", "-out", f("c.pem"), "-days", "2", "-extfile", f("ext"));
  const job = (p: Posting) => ({ id: p.id, title: p.title, absolute_url: `https://boards.greenhouse.io/x/jobs/${p.id}`, location: { name: p.city ?? "Istanbul, Turkey" }, content: `&lt;p&gt;${p.text ?? "We look for somebody who keeps the ward running."}&lt;/p&gt;`, first_published: new Date().toISOString() });
  const tls = tlsServer({ key: readFileSync(f("k.pem")), cert: readFileSync(f("c.pem")) }, (req, res) => {
    const b = board[/boards\/([^/]+)\//.exec(req.url!)?.[1] ?? ""] ?? { code: 404, raw: "{}" };
    seen.push(req.url! + " " + (req.headers["if-none-match"] ?? ""));
    setTimeout(() => {
      if (b.headers?.etag && req.headers["if-none-match"] === b.headers.etag) return void (res.writeHead(304, b.headers), res.end());
      res.writeHead(b.code ?? 200, { "content-type": "application/json", ...b.headers });
      res.end(b.raw ?? JSON.stringify({ jobs: (b.jobs ?? []).map(job) }));
    }, b.delay ?? 0);
  });
  await new Promise<void>((r) => tls.listen(0, "127.0.0.1", r));
  const proxy: Server = createServer((_q, s) => (s.writeHead(502), s.end()));
  proxy.on("connect", (_req, sock, head) => {
    const up = dial((tls.address() as any).port, "127.0.0.1", () => (sock.write("HTTP/1.1 200 OK\r\n\r\n"), up.write(head), up.pipe(sock), sock.pipe(up)));
    up.on("error", () => sock.destroy());
    sock.on("error", () => up.destroy());
  });
  await new Promise<void>((r) => proxy.listen(0, "127.0.0.1", r));
  return { url: `http://127.0.0.1:${(proxy.address() as any).port}`, ca: f("ca.pem"), close: () => (proxy.closeAllConnections(), proxy.close(), tls.closeAllConnections(), tls.close(), rmSync(dir, { recursive: true, force: true })) };
}
export async function start(b: { url: string; ca: string }, lang = "en", more: string[] = [], tz = "Europe/Istanbul") {
  const home = mkdtempSync(path.join(tmpdir(), "vardiya-r93b-"));
  const env = { ...process.env, TZ: tz, NO_PROXY: "127.0.0.1", no_proxy: "127.0.0.1", HOME: home, XDG_CONFIG_HOME: path.join(home, "config"), HTTPS_PROXY: b.url, HTTP_PROXY: b.url, https_proxy: b.url, http_proxy: b.url, SSL_CERT_FILE: b.ca, SSL_CERT_DIR: "/nonexistent" };
  const data = path.join(home, "config", "Vardiya");
  execFileSync(path.join(root, "bin/e2e/demodata"), ["-dir", data, "-lang", lang, ...more], { cwd: root, env });
  let log = "", app: ReturnType<typeof spawn>, gone: Promise<void>, url = "";
  const run = async () => {
    const port = await new Promise<number>((r) => { const s = portServer(); s.listen(0, "127.0.0.1", () => { const p = (s.address() as any).port; s.close(() => r(p)); }); });
    app = spawn(path.join(root, "bin/e2e/vardiya"), { cwd: home, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: String(port) }, stdio: ["ignore", "pipe", "pipe"] });
    app.stdout!.on("data", (d) => (log += d));
    app.stderr!.on("data", (d) => (log += d));
    gone = new Promise<void>((r) => app.once("exit", () => r()));
    url = `http://127.0.0.1:${port}/`;
    for (let i = 0; i < 100 && !(await fetch(url).then((r) => r.ok, () => false)); i++) await new Promise((r) => setTimeout(r, 100));
    return url;
  };
  await run();
  const kill = async () => { app.kill(); await gone; };
  return { get url() { return url; }, data, log: () => log, restart: async () => { await kill(); return run(); }, stop: async () => { await kill(); rmSync(home, { recursive: true, force: true }); } };
}
export async function fetched(page: Page, slug: string) {
  for (let i = 0; i < 40; i++) {
    try { await svc(page, "SourceService.FetchCompany", slug); break; } catch (e) { if (!/already|sürüyor|running/i.test(String(e))) throw e; }
    await page.waitForTimeout(200);
  }
  for (let i = 0; i < 100 && (await svc(page, "SourceService.Progress")).running; i++) await page.waitForTimeout(100);
}
