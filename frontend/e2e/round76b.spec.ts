import { DatabaseSync } from "node:sqlite";
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, test } from "./app";
import { connect, nav } from "./provider";

test.setTimeout(180_000);

const root = path.resolve(import.meta.dirname, "../..");
const sql = (data: string, q: string) => {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout=5000");
  try { return db.prepare(q).all() as Record<string, any>[]; } finally { db.close(); }
};
type App = { page: Page; proc: ChildProcess; stop: (sig?: NodeJS.Signals) => Promise<void> };
/** One data folder; start() runs one more process of the app on it. */
async function home(browser: Browser, args: string[], body: (o: { data: string; start: (locale?: string) => Promise<App>; again: () => Promise<number | null> }) => Promise<void>) {
  const dir = mkdtempSync(path.join(tmpdir(), "vardiya-r76b-"));
  const dead = "http://127.0.0.1:9";
  const env = { ...process.env, HOME: dir, XDG_CONFIG_HOME: path.join(dir, "config"), HTTPS_PROXY: dead, HTTP_PROXY: dead, https_proxy: dead, http_proxy: dead, NO_PROXY: "", no_proxy: "" };
  const data = path.join(dir, "config", "Vardiya");
  if (args[0] !== "empty") execFileSync(path.join(root, "bin/e2e/demodata"), ["-dir", data, ...args], { cwd: root, env });
  const all: App[] = [];
  const start = async (locale = "en-GB") => {
    const port = 20000 + Math.floor(Math.random() * 20000);
    const proc = spawn(path.join(root, "bin/e2e/vardiya"), { cwd: dir, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: String(port) }, stdio: "ignore" });
    const gone = new Promise<void>((r) => proc.once("exit", () => r()));
    const url = `http://127.0.0.1:${port}/`;
    for (let i = 0; i < 100 && !(await fetch(url).then((r) => r.ok, () => false)); i++) await new Promise((r) => setTimeout(r, 100));
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale, timezoneId: "Europe/Istanbul" });
    page.setDefaultTimeout(6000);
    const a: App = { page, proc, stop: async (sig = "SIGTERM") => { await page.close().catch(() => {}); if (proc.exitCode === null && proc.signalCode === null) proc.kill(sig); await gone; } };
    all.push(a);
    await page.goto(url);
    return a;
  };
  // One more start on a folder in use: it ends by itself.
  const again = () =>
    new Promise<number | null>((r) => {
      const p = spawn(path.join(root, "bin/e2e/vardiya"), { cwd: dir, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: "0" }, stdio: "ignore", timeout: 10_000 });
      p.once("exit", (code) => r(code));
    });
  try {
    await body({ data, start, again });
  } finally {
    for (const a of all) await a.stop();
    rmSync(dir, { recursive: true, force: true });
  }
}

// A provider that remembers what it was asked.
let ai = "";
const st = { delay: 0, calls: [] as { name: string; user: string }[] };
test.beforeEach(() => void Object.assign(st, { delay: 0, calls: [] }));
test.beforeAll(async () => {
  const srv = createServer((q, r) => {
    let raw = "";
    q.on("data", (d) => (raw += d));
    q.on("end", () => {
      const b = JSON.parse(raw || "{}");
      const user = JSON.stringify(b.messages ?? "");
      st.calls.push({ name: b.response_format?.json_schema?.name ?? "", user });
      const f = [...new Set(user.match(/exp\.\w+\.b\d+/g) ?? [])].slice(0, 1);
      const out = { requirements: [
        { text: "Need A", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need B", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need C", weight: "nice", weight_source: "stated", status: "unknown", fact_ids: [], note: "n" }], verdict_tr: "Basvur", gaps: [] };
      setTimeout(() => {
        r.writeHead(200, { "content-type": "application/json" });
        r.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, st.delay);
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  srv.unref();
  ai = `http://127.0.0.1:${(srv.address() as any).port}/v1`;
});
const openAll = async (page: Page) => {
  await nav(page, "Inbox");
  await page.getByRole("button", { name: "All", exact: true }).click();
  await page.waitForTimeout(500);
};

// Linux: the app is started once more (it runs in the tray) while it scores.
for (const c of [
  { name: "a second start while postings are scored", second: true },
  { name: "control: one app", second: false },
])
  test(`R76B paid once: ${c.name}`, async ({ browser }) => {
    await home(browser, ["-lang", "en"], async ({ data, start, again }) => {
      const a = await start();
      await connect(a.page, ai);
      st.delay = 4000;
      st.calls = [];
      await openAll(a.page);
      await a.page.getByRole("button", { name: "Match", exact: true }).click();
      await a.page.getByRole("button", { name: "Confirm" }).click();
      await expect.poll(() => st.calls.length).toBeGreaterThan(0);
      if (c.second) expect(await again()).toBe(0);
      await expect.poll(() => sql(data, "SELECT COUNT(*) n FROM job_queue WHERE kind='rerank' AND state IN ('pending','running')")[0].n, { timeout: 90_000 }).toBe(0);
      await a.page.waitForTimeout(5000);
      const per = new Map<string, number>();
      for (const x of st.calls.filter((x) => x.name === "job_match")) per.set(x.user, (per.get(x.user) ?? 0) + 1);
      expect(per.size).toBeGreaterThan(1);
      expect([...per.values()].filter((n) => n > 1)).toEqual([]);
    });
  });

// Settings staged a reset or a restore; the app is started again while the first one still runs in the tray.
for (const c of [
  { name: "reset, first app still runs", kind: "reset", closed: false, staged: true },
  { name: "restore, first app still runs", kind: "restore", closed: false, staged: true },
  { name: "control: reset, first app closed before", kind: "reset", closed: true, staged: true },
  { name: "control: restore, first app closed before", kind: "restore", closed: true, staged: true },
  { name: "control: nothing staged, first app still runs", kind: "reset", closed: false, staged: false },
])
  test(`R76B what is saved after a staged change: ${c.name}`, async ({ browser }) => {
    await home(browser, ["-lang", "en"], async ({ data, start, again }) => {
      const a = await start();
      // What backup.StageReset and backup.StageImport leave for the next start.
      if (c.staged && c.kind === "reset") writeFileSync(path.join(data, "pending-reset"), "");
      if (c.staged && c.kind === "restore") {
        mkdirSync(path.join(data, "pending"));
        const db = new DatabaseSync(path.join(data, "vardiya.db"));
        db.exec(`VACUUM INTO '${path.join(data, "pending", "vardiya.db")}'`);
        db.close();
      }
      if (c.closed) await a.stop();
      const b = c.closed ? await start() : a;
      if (!c.closed) expect(await again()).toBe(0);
      // It waits for the first app to end.
      expect(existsSync(path.join(data, "pending-reset")) || existsSync(path.join(data, "pending", "vardiya.db"))).toBe(c.staged && !c.closed);
      await connect(b.page, ai); // the window says "Saved"
      expect(sql(data, "SELECT COUNT(*) n FROM providers WHERE name='Fake'")[0].n).toBe(1);
    });
  });

test("R76B control: the app starts after it was killed", async ({ browser }) => {
  await home(browser, ["-lang", "en"], async ({ start }) => {
    const a = await start();
    await a.stop("SIGKILL");
    const b = await start();
    await nav(b.page, "Inbox");
    await b.stop("SIGTERM");
    await nav((await start()).page, "Inbox");
  });
});

// The wizard proposes what the profile says. What the user took out stays out.
for (const c of [
  { name: "removed, Continue, Back, Continue", remove: true, again: true, want: false },
  { name: "control: removed, Continue", remove: true, again: false, want: false },
  { name: "control: removed, Back and forth before Continue", remove: true, again: false, detour: true, want: false },
  { name: "control: kept, Continue, Back, Continue", remove: false, again: true, want: true },
])
  test(`R76B suggested city and titles in the wizard: ${c.name}`, async ({ browser }) => {
    await home(browser, ["empty"], async ({ data, start }) => {
      const { page } = await start();
      const w = page.getByRole("dialog", { name: "Vardiya setup" });
      const click = (n: string) => w.getByRole("button", { name: n, exact: true }).click();
      const saved = () => {
        const y = readFileSync(path.join(data, "profile.yaml"), "utf8");
        const p = y.slice(y.indexOf("\npreferences:"));
        return /\n  (cities|target_roles):(?! \[\])/.test(p);
      };
      await click("Start");
      await w.getByRole("button", { name: "Load the fictional example profile" }).click();
      const cities = w.getByPlaceholder(/^Ankara, İzmir/);
      const roles = w.getByPlaceholder(/^Nurse, Accountant/);
      await expect(cities.or(w.getByText("Example profile saved")).first()).toBeVisible();
      await page.waitForTimeout(300);
      if (!(await cities.isVisible())) await click("Continue"); // the example was stored on the CV step
      await expect(cities).not.toHaveValue("");
      await cities.fill(c.remove ? "" : await cities.inputValue());
      await roles.fill(c.remove ? "" : await roles.inputValue());
      if (c.detour) {
        await click("Back");
        await click("Continue");
        await expect(cities).toHaveValue("");
      }
      await click("Continue");
      await expect(cities).toBeHidden();
      expect(saved()).toBe(c.want);
      if (c.again) {
        await click("Back");
        await expect(cities).toBeVisible();
        await click("Continue");
        await expect(cities).toBeHidden();
      }
      expect(saved()).toBe(c.want);
    });
  });

// First launch: the language comes from the computer. Settings has Go's texts from before it was stored.
for (const c of [
  { name: "English computer, first launch", locale: "en-GB", again: false, want: "OpenCode Go (subscription key)" },
  { name: "control: English computer, second launch", locale: "en-GB", again: true, want: "OpenCode Go (subscription key)" },
  { name: "control: Turkish computer, first launch", locale: "tr-TR", again: false, want: "OpenCode Go (abonelik anahtarı)" },
])
  test(`R76B language of the provider list: ${c.name}`, async ({ browser }) => {
    await home(browser, ["empty"], async ({ start }) => {
      let { page, stop } = await start(c.locale);
      const close = () => page.getByRole("dialog").getByRole("button", { name: /Close the wizard|Sihirbazı kapat/ }).click();
      await close();
      await page.waitForTimeout(500);
      if (c.again) {
        await stop();
        ({ page, stop } = await start(c.locale));
      }
      await page.getByRole("complementary").first().getByRole("button", { name: /^(Settings|Ayarlar)/ }).click();
      await page.waitForTimeout(2000);
      const names = await page.locator("select").filter({ hasText: "OpenCode Go" }).filter({ visible: true }).locator("option").allInnerTexts();
      expect(names.filter((n) => n.startsWith("OpenCode Go"))).toEqual([c.want]);
    });
  });
