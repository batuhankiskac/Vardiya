import { DatabaseSync } from "node:sqlite";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav, pkg, provider } from "./provider";

test.setTimeout(150_000);
test.beforeEach(() => void Object.assign(st, { fail: 0, delay: 0, calls: [] }));
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>, seed = ["-lang", "en"]) {
  const app = await startApp(seed);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  page.on("pageerror", (e) => console.log("PAGEERROR", e.message));
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}


let ai = "";
const st = { fail: 0, delay: 0, calls: [] as string[] };
const ids = (s: string) => [...new Set(s.match(/exp\.\w+\.b\d+/g) ?? [])];
test.beforeAll(async () => {
  const srv = createServer((q, r) => {
    let raw = "";
    q.on("data", (d) => (raw += d));
    q.on("end", () => {
      const b = JSON.parse(raw || "{}");
      const name = b.response_format?.json_schema?.name ?? "";
      const user = JSON.stringify(b.messages ?? "");
      st.calls.push(name);
      const f = ids(user).slice(0, 1);
      const out = name === "job_match" ? { requirements: [
        { text: "Need A", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need B", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need C", weight: "nice", weight_source: "stated", status: "unknown", fact_ids: [], note: "n" }], verdict_tr: "Basvur", gaps: [] }
        : { employment_type: "full_time", remote: "unknown", city: null, country: null, deadline: null, language: "tr", role_category: "healthcare", seniority: "unknown", skills_required: ["HBYS"], skills_nice: [], requirements: { class_years: null, gpa_min: null, graduation_window: null, languages: [], other: [] }, summary_tr: "Ozet", salary_text: null, evidence: [] };
      setTimeout(() => {
        r.writeHead(st.fail || 200, { "content-type": "application/json" });
        r.end(JSON.stringify(st.fail ? { error: { message: "The service is overloaded" } } : { id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, st.delay);
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  srv.unref();
  ai = `http://127.0.0.1:${(srv.address() as any).port}/v1`;
});
async function home(browser: Browser, args: string[], body: (o: { data: string; start: () => Promise<Page>; stop: () => Promise<void> }) => Promise<void>) {
  const root = path.resolve(import.meta.dirname, "../..");
  const dir = mkdtempSync(path.join(tmpdir(), "vardiya-r73b-"));
  const dead = "http://127.0.0.1:9";
  const env = { ...process.env, HOME: dir, XDG_CONFIG_HOME: path.join(dir, "config"), HTTPS_PROXY: dead, HTTP_PROXY: dead, https_proxy: dead, http_proxy: dead, NO_PROXY: "", no_proxy: "" };
  const data = path.join(dir, "config", "Vardiya");
  execFileSync(path.join(root, "bin/e2e/demodata"), ["-dir", data, ...args], { cwd: root, env });
  let app: ReturnType<typeof spawn> | null = null;
  let page: Page | null = null;
  const stop = async () => {
    await page?.close();
    page = null;
    if (app && app.exitCode === null) {
      const gone = new Promise((r) => app!.once("exit", r));
      app.kill();
      await gone;
    }
    app = null;
  };
  const start = async () => {
    const port = 20000 + Math.floor(Math.random() * 20000);
    app = spawn(path.join(root, "bin/e2e/vardiya"), { cwd: dir, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: String(port) }, stdio: "ignore" });
    const url = `http://127.0.0.1:${port}/`;
    for (let i = 0; i < 100 && !(await fetch(url).then((r) => r.ok, () => false)); i++) await new Promise((r) => setTimeout(r, 100));
    page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
    page.setDefaultTimeout(6000);
    page.on("pageerror", (e) => console.log("PAGEERROR", e.message));
    await page.goto(url);
    return page;
  };
  try {
    await body({ data, start, stop });
  } finally {
    await stop();
    rmSync(dir, { recursive: true, force: true });
  }
}

const detail = (page: Page) => page.locator("[data-job-detail]");
const sql = (data: string, q: string) => {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout=5000");
  try { return db.prepare(q).all() as Record<string, any>[]; } finally { db.close(); }
};
const openAll = async (page: Page) => {
  await nav(page, "Inbox");
  await page.getByRole("button", { name: "All", exact: true }).click();
  await page.waitForTimeout(500);
};
const korfez = "WHERE company LIKE 'Örnek Körfez%'";

// Escape takes a half-typed value back everywhere else; here it stores and pins it.
for (const c of [
  { name: "Escape", key: "Escape", want: false },
  { name: "control: Enter stores", key: "Enter", want: true },
  { name: "control: Tab stores", key: "Tab", want: true },
])
  test(`R73B a half-typed city: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await openAll(page);
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      await detail(page).getByRole("button", { name: "Edit", exact: true }).click();
      const city = detail(page).getByRole("group", { name: "City" }).getByRole("textbox");
      const before = sql(data, `SELECT city c FROM jobs ${korfez}`)[0].c;
      await city.fill("Anka");
      await city.press(c.key);
      await page.waitForTimeout(1200);
      const row = sql(data, `SELECT city c FROM jobs ${korfez}`)[0];
      expect(row.c).toBe(c.want ? "Anka" : before);
    });
  });

// While a list is scored the user hides postings that still wait for their turn; also over a restart.
for (const c of [
  { name: "hidden while they wait", hide: true, restart: false },
  { name: "hidden while they wait, app closed and started", hide: true, restart: true },
  { name: "control: nothing hidden, app closed and started", hide: false, restart: true },
])
  test(`R73B a score run: ${c.name}`, async ({ browser }) => {
    await home(browser, ["-lang", "en"], async ({ data, start, stop }) => {
      let page = await start();
      await connect(page, ai);
      st.delay = 2500;
      await openAll(page);
      await page.getByRole("button", { name: "Match", exact: true }).click();
      await page.getByRole("button", { name: "Confirm" }).click();
      await expect.poll(() => st.calls.length).toBeGreaterThan(0);
      const waiting = () => sql(data, "SELECT payload p FROM job_queue WHERE kind = 'rerank' AND state = 'pending'").map((r) => JSON.parse(r.p).jobId as number);
      const w = waiting();
      let hidden: number[] = [];
      if (c.hide)
        for (const o of await page.getByRole("listbox").getByRole("option").all()) {
          if (hidden.length === 1) break;
          await o.click();
          const id = Number((await o.getAttribute("id"))?.replace(/\D/g, ""));
          if (!w.includes(id) || !waiting().includes(id)) continue;
          await page.keyboard.press("h");
          await expect.poll(() => sql(data, `SELECT user_state u FROM jobs WHERE id = ${id}`)[0].u).toBe("hidden");
          if (waiting().includes(id)) hidden.push(id);
        }
      if (c.restart) {
        await stop();
        page = await start();
      }
      await expect.poll(() => waiting().length, { timeout: 90_000 }).toBe(0);
      await expect.poll(() => sql(data, "SELECT COUNT(*) n FROM job_queue WHERE kind='rerank' AND state IN ('pending','running')")[0].n, { timeout: 30_000 }).toBe(0);
      const ranked = sql(data, "SELECT id FROM jobs WHERE match_status='ranked'").map((r) => r.id);
      if (c.hide) expect(hidden.length).toBe(1);
      for (const id of hidden) expect(ranked).not.toContain(id);
      if (!c.hide) for (const id of w) expect(ranked).toContain(id);
    });
  });

// A package made with the main profile, opened while a variant without its experience is active.
for (const c of [
  { name: "the variant lacks an experience", drop: true },
  { name: "control: the variant is a plain copy", drop: false },
])
  test(`R73B the CV of a package under another variant: ${c.name}`, async ({ browser }) => {
    const srv = await provider();
    try {
      await own(browser, async (page) => {
        await connect(page, srv.url);
        await pkg(page);
        await nav(page, "Profile");
        await page.getByRole("button", { name: "New variant" }).click();
        await page.getByLabel(/^Variant name/).fill("other");
        await page.getByRole("dialog").getByRole("button", { name: "Create" }).click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
        if (c.drop) {
          await page.getByRole("navigation", { name: /sections/i }).getByRole("button", { name: /experience/i }).click();
          const bin = page.locator("section").filter({ has: page.getByRole("heading", { name: /experience/i }) }).locator("[data-toolbar]").filter({ visible: true });
          for (let n = 0; n < 40 && (await bin.count()); n++) await bin.last().getByRole("button").last().click();
          await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).click();
          await expect(page.getByText("Not saved")).toHaveCount(0);
        }
        await nav(page, "Applications");
        await page.waitForTimeout(800);
        const regen = page.getByRole("button", { name: "Regenerate CV" });
        if (!(await regen.isVisible())) await page.getByText(/Örnek Körfez/).filter({ visible: true }).first().click();
        await expect(regen).toBeVisible();
        await expect(page.getByText(/Model bullet exp/).filter({ visible: true }).first()).toBeVisible(); // the editor lists it
        await page.getByRole("button", { name: /^Export/ }).or(page.getByRole("tab", { name: /^Export/ })).filter({ visible: true }).click();
        await page.getByRole("button", { name: "Create", exact: true }).filter({ visible: true }).first().click();
        const plain = page.locator("textarea[readonly]").filter({ visible: true }).first();
        await expect(plain).not.toHaveValue("");
        expect(await plain.inputValue()).toContain("Model bullet exp");
      });
    } finally {
      srv.close();
    }
  });

// The same for "Extract list": what is hidden while it waits is still read by the provider.
for (const c of [
  { name: "hidden while it waits", hide: true },
  { name: "control: not hidden", hide: false },
])
  test(`R73B an extraction of the list: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await connect(page, ai);
      st.delay = 2500;
      await openAll(page);
      await page.getByRole("button", { name: "Extract list" }).click();
      await page.getByRole("button", { name: "Confirm" }).click();
      await expect.poll(() => st.calls.length).toBeGreaterThan(0);
      const waiting = () => sql(data, "SELECT payload p FROM job_queue WHERE kind = 'extract' AND state = 'pending' ORDER BY priority, id DESC").map((r) => JSON.parse(r.p).jobId as number);
      const id = waiting()[0];
      await page.locator(`#job-option-${id}`).click();
      if (c.hide) {
        await page.keyboard.press("h");
        await expect.poll(() => sql(data, `SELECT user_state u FROM jobs WHERE id = ${id}`)[0].u).toBe("hidden");
      }
      expect(waiting()).toContain(id);
      await expect.poll(() => waiting().length, { timeout: 60_000 }).toBe(0);
      await page.waitForTimeout(3500);
      const s = sql(data, `SELECT extraction_status s FROM jobs WHERE id = ${id}`)[0].s;
      expect(s === "done").toBe(!c.hide);
    });
  });
