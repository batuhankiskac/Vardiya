import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import { createServer as tlsServer } from "node:https";
import { connect as dial, createServer as portServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

test.setTimeout(90_000);

/** The job boards on this computer: a proxy that ends every TLS connection itself. */
async function boards() {
  const dir = mkdtempSync(path.join(tmpdir(), "r80b-ca-"));
  const f = (n: string) => path.join(dir, n);
  writeFileSync(f("ext"), "subjectAltName=DNS:boards-api.greenhouse.io,DNS:api.lever.co,DNS:api.smartrecruiters.com,DNS:api.ashbyhq.com,DNS:apply.workable.com,DNS:*.recruitee.com\n");
  const ssl = (...a: string[]) => execFileSync("openssl", a, { stdio: "ignore" });
  ssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", f("ca.key"), "-out", f("ca.pem"), "-days", "2", "-subj", "/CN=r80b");
  ssl("req", "-newkey", "rsa:2048", "-nodes", "-keyout", f("k.pem"), "-out", f("c.csr"), "-subj", "/CN=boards");
  ssl("x509", "-req", "-in", f("c.csr"), "-CA", f("ca.pem"), "-CAkey", f("ca.key"), "-CAcreateserial", "-out", f("c.pem"), "-days", "2", "-extfile", f("ext"));
  const seen: string[] = [];
  const job = (id: number, title: string) => ({ id, title, absolute_url: `https://boards.greenhouse.io/x/jobs/${id}`, location: { name: "Istanbul, Turkey" }, content: "&lt;p&gt;We look for somebody who keeps the ward running.&lt;/p&gt;", first_published: new Date().toISOString() });
  const tls = tlsServer({ key: readFileSync(f("k.pem")), cert: readFileSync(f("c.pem")) }, (req, res) => {
    seen.push(req.headers.host + req.url!);
    const board = /boards\/([^/]+)\//.exec(req.url!)?.[1] ?? "";
    const send = (code: number, body: unknown) => (res.writeHead(code, { "content-type": "application/json" }), res.end(typeof body === "string" ? body : JSON.stringify(body)));
    if (board === "empty") return send(200, { jobs: [] });
    if (board === "slow") return void setTimeout(() => send(200, { jobs: [job(1, "Slow Nurse")] }), 4000);
    if (board === "e500") return send(500, "oops");
    if (board === "html") return send(200, "<html>moved</html>");
    if (board.startsWith("good")) return send(200, { jobs: [job(11, "Ward Nurse " + board), job(12, "Night Nurse " + board)] });
    return send(404, { status: 404, error: "Job not found" });
  });
  await new Promise<void>((r) => tls.listen(0, "127.0.0.1", r));
  const proxy: Server = createServer((_q, s) => (s.writeHead(502), s.end()));
  proxy.on("connect", (_req, sock, head) => {
    const up = dial((tls.address() as any).port, "127.0.0.1", () => (sock.write("HTTP/1.1 200 OK\r\n\r\n"), up.write(head), up.pipe(sock), sock.pipe(up)));
    up.on("error", () => sock.destroy());
    sock.on("error", () => up.destroy());
  });
  await new Promise<void>((r) => proxy.listen(0, "127.0.0.1", r));
  return { url: `http://127.0.0.1:${(proxy.address() as any).port}`, ca: f("ca.pem"), seen, close: () => (proxy.closeAllConnections(), proxy.close(), tls.closeAllConnections(), tls.close(), rmSync(dir, { recursive: true, force: true })) };
}

/** startApp with a network of its own. */
async function startWith(b: { url: string; ca: string }, lang: string) {
  const root = path.resolve(import.meta.dirname, "../..");
  const home = mkdtempSync(path.join(tmpdir(), "vardiya-r80b-"));
  const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, "config"), HTTPS_PROXY: b.url, HTTP_PROXY: b.url, https_proxy: b.url, http_proxy: b.url, SSL_CERT_FILE: b.ca, SSL_CERT_DIR: "/nonexistent" };
  const data = path.join(home, "config", "Vardiya");
  execFileSync(path.join(root, "bin/e2e/demodata"), ["-dir", data, "-lang", lang], { cwd: root, env });
  const port = await new Promise<number>((r) => { const s = portServer(); s.listen(0, "127.0.0.1", () => { const p = (s.address() as any).port; s.close(() => r(p)); }); });
  const app = spawn(path.join(root, "bin/e2e/vardiya"), { cwd: home, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: String(port) }, stdio: "ignore" });
  const gone = new Promise<void>((r) => app.once("exit", () => r()));
  const url = `http://127.0.0.1:${port}/`;
  for (let i = 0; i < 100 && !(await fetch(url).then((r) => r.ok, () => false)); i++) await new Promise((r) => setTimeout(r, 100));
  return { url, data, stop: async () => { app.kill(); await gone; rmSync(home, { recursive: true, force: true }); } };
}

test("R80B a company is added only as it was tested (passes today)", async ({ browser }) => {
  const b = await boards();
  const app = await startWith(b, "en");
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB" });
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await nav(page, "Sources");
    const dlg = page.getByRole("dialog");
    await page.getByRole("button", { name: "Add company" }).click();
    const board = dlg.getByLabel("Board").first();
    const tryIt = dlg.getByRole("button", { name: "Test" });
    const add = dlg.getByRole("button", { name: "Add", exact: true });
    for (const v of ["nosuch", "e500", "html"]) {
      await board.fill(v);
      await tryIt.click();
      await expect(tryIt).toBeEnabled({ timeout: 20_000 });
      await expect(add, v).toBeDisabled();
    }
    await board.fill("good1");
    await tryIt.click();
    await expect(dlg.getByText("The board works")).toBeVisible();
    await board.fill("nosuch");
    await expect(add, "changed after the test").toBeDisabled();
    await board.fill("slow");
    await tryIt.click();
    await page.waitForTimeout(500);
    if (await board.isEnabled()) await board.fill("nosuch");
    await page.waitForTimeout(5000);
    if ((await board.inputValue()) === "nosuch") await expect(add, "changed during the test").toBeDisabled();
    await board.fill("good1");
    await tryIt.click();
    await expect(add).toBeEnabled();
    await dlg.getByLabel(/name/i).first().fill("Good Clinic");
    if (!(await add.isEnabled())) await tryIt.click();
    await add.click();
    const row = page.locator("tr").filter({ hasText: "Good Clinic" });
    await expect(row.getByText("Working")).toBeVisible();
    await row.getByTitle("Remove this company from the list").click();
    await page.getByRole("alertdialog").getByRole("button").last().click();
    await expect(row).toHaveCount(0);
  } finally {
    await page.close();
    await app.stop();
    b.close();
  }
});

/** A run in English with its own data. */
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB" });
  page.setDefaultTimeout(7000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
let srv: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (srv = await provider()));
test.afterAll(() => srv.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));

async function wizard(page: Page) {
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  return w;
}

// What the model read from the CV was paid for: "Back" keeps it, "Close the wizard" drops it
// without a question.
for (const how of ["control: Back and Start", "Close the wizard and open it again"])
  test(`R80B the reading of a CV is still there after: ${how}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await connect(page, srv.url);
      const w = await wizard(page);
      if (!(await w.locator("textarea").count())) await w.getByRole("button", { name: /paste/i }).click();
      await w.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\nBerlin. " + "Yoğun bakımda hasta takibi yaptım. ".repeat(12));
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await expect(w.getByText("Deneme Hastanesi").first()).toBeVisible();
      if (how.startsWith("control")) {
        await w.getByRole("button", { name: "Back", exact: true }).click();
        await w.getByRole("button", { name: "Start" }).click();
      } else {
        await w.getByRole("button", { name: "Close the wizard" }).click();
        await page.waitForTimeout(400);
        if (await page.getByRole("alertdialog").count()) return; // asked: fine too
        await wizard(page);
      }
      await expect(w.getByText("Deneme Hastanesi").first(), "the reading is gone").toBeVisible({ timeout: 2500 });
    });
  });

test("R80B control: closing an untouched wizard asks nothing", async ({ browser }) => {
  await own(browser, async (page) => {
    const w = await wizard(page);
    await w.getByRole("button", { name: "Close the wizard" }).click();
    await expect(w).toHaveCount(0);
    await expect(page.getByRole("alertdialog")).toHaveCount(0);
  });
});

function gen(s: any): any {
  if (!s) return {};
  if (s.enum) return s.enum[0];
  if (s.anyOf) return gen(s.anyOf[0]);
  const t = Array.isArray(s.type) ? s.type[0] : s.type;
  if (t === "object") return Object.fromEntries(Object.entries(s.properties ?? {}).map(([k, v]) => [k, gen(v)]));
  if (t === "array") return [];
  if (t === "integer" || t === "number") return s.minimum ?? 1;
  if (t === "boolean") return false;
  return t === "null" ? null : "text";
}

/** Two providers on one server: /a/ answers with code after a while, /b/ works. */
async function two(code: number) {
  const got: string[] = [];
  const s = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      const m = req.url!.split("/")[1];
      const sch = JSON.parse(raw || "{}").response_format?.json_schema;
      got.push(m);
      const status = m === "a" ? code : 200;
      setTimeout(() => {
        res.writeHead(status, { "content-type": "application/json" });
        res.end(JSON.stringify(status !== 200 ? { error: { message: "Incorrect API key provided" } } : { id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(gen(sch?.schema)) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, m === "a" ? 3000 : 50);
    });
  });
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", r));
  return { got, url: (m: string) => `http://127.0.0.1:${(s.address() as any).port}/${m}/v1`, close: () => (s.closeAllConnections(), s.close()) };
}

// The first provider refuses late. By then the user has stored another address (and key):
// what is still waiting was never tried with it.
for (const run of ["Extract list", "Match"])
  for (const c of [
    { name: "control: refused, nothing changed", code: 401, swap: false, goesOn: false },
    { name: "control: changed, the late answers are fine", code: 200, swap: true, goesOn: true },
    { name: "changed before the late refusal", code: 401, swap: true, goesOn: true },
  ])
    test(`R80B ${run}, provider ${c.name}`, async ({ browser }) => {
      const s = await two(c.code);
      try {
        await own(browser, async (page) => {
          await connect(page, s.url("a"));
          await nav(page, "Inbox");
          await page.getByRole("button", { name: "All", exact: true }).click();
          await page.getByRole("button", { name: run, exact: true }).click();
          await page.getByRole("button", { name: "Confirm", exact: true }).click();
          await expect.poll(() => s.got.length).toBeGreaterThan(2);
          if (c.swap) {
            await nav(page, "Settings");
            const f = page.locator("div.rounded-lg").filter({ hasText: "Base URL" }).filter({ visible: true });
            await page.waitForTimeout(400);
            if (!(await f.count())) await page.locator("section").filter({ has: page.getByRole("heading", { name: "Providers", exact: true }) }).getByRole("button", { name: /^Fake/ }).click();
            await f.getByLabel(/Base URL/).fill(s.url("b"));
            await f.getByRole("button", { name: "Save" }).click();
            await page.waitForTimeout(300);
          }
          await page.waitForTimeout(8000);
          expect(s.got.includes("b"), "the waiting jobs were tried with the new provider").toBe(c.goesOn);
        });
      } finally {
        s.close();
      }
    });
