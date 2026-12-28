import { DatabaseSync } from "node:sqlite";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav } from "./provider";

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
  const dir = mkdtempSync(path.join(tmpdir(), "vardiya-r66b-"));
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
    const port = 20000 + Math.floor(Math.random() * 12000);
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
const footer = (page: Page) => page.locator("footer");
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

// ---- R66B-1: a running "Extract list" cannot be stopped ----
test("R66B-1 a running extraction of the list can be stopped", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, ai);
    st.delay = 4000;
    await openAll(page);
    await page.getByRole("button", { name: "Extract list" }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(footer(page)).toContainText(/Extracting \d+\/\d+/);
    await expect(page.getByRole("button", { name: /stop|cancel/i }).filter({ visible: true })).not.toHaveCount(0, { timeout: 3000 });
    await page.getByRole("button", { name: "Stop extraction" }).click();
    await expect(footer(page)).not.toContainText("Extracting");
    const n = st.calls.length;
    await page.waitForTimeout(5000);
    expect(st.calls.length).toBe(n);
    await page.getByRole("listbox").getByRole("option").first().click();
    await expect(detail(page).getByRole("button", { name: /^(Extract|Extract again|Re-extract)$/ })).toBeEnabled();
  });
});
test("R66B-1 control: a running scoring of the list can be stopped", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, ai);
    st.delay = 4000;
    await openAll(page);
    await page.getByRole("button", { name: "Match", exact: true }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(footer(page)).toContainText(/Scoring/);
    await page.getByRole("button", { name: /stop|cancel/i }).filter({ visible: true }).first().click();
    await expect(footer(page)).not.toContainText(/Scoring/, { timeout: 8000 });
    const n = st.calls.length;
    await page.waitForTimeout(5000);
    expect(st.calls.length).toBe(n);
  });
});
test("R66B-1 trace: the extraction goes on after a restart", async ({ browser }) => {
  await home(browser, ["-lang", "en"], async ({ start, stop }) => {
    let page = await start();
    await connect(page, ai);
    st.delay = 3000;
    await openAll(page);
    await page.getByRole("button", { name: "Extract list" }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect.poll(() => st.calls.length).toBeGreaterThan(0);
    await stop();
    const n = st.calls.length;
    page = await start();
    await expect.poll(() => st.calls.length, { timeout: 15_000 }).toBeGreaterThan(n + 4);
  });
});

// ---- R66B-2: the reason of a failing provider is hidden during the retry pause ----
async function extractOne(page: Page, fail: number) {
  await connect(page, ai);
  st.fail = fail;
  await nav(page, "Inbox");
  await page.getByRole("listbox").getByRole("option").first().click();
  await detail(page).getByRole("button", { name: "Extract", exact: true }).click();
}
test("R66B-2 the reason is shown while the app waits to try again", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await extractOne(page, 503);
    await expect.poll(() => String(sql(data, "select last_error e from job_queue")[0]?.e ?? ""), { timeout: 15_000 }).toContain("503");
    await expect(footer(page)).toContainText("Extracting 0/1");
    await expect(page.locator("body")).toContainText(/503|overloaded/, { timeout: 5000 });
  });
});
test("R66B-2 control: a refused key ends at once with its reason", async ({ browser }) => {
  await own(browser, async (page) => {
    await extractOne(page, 401);
    await expect(footer(page)).toContainText(/1 error[\s\S]*401/, { timeout: 8000 });
    await expect(detail(page)).toContainText("401");
    await expect(detail(page).getByRole("button", { name: "Extract", exact: true })).toBeEnabled();
  });
});
test("R66B-2 control: a working provider shows no error", async ({ browser }) => {
  await own(browser, async (page) => {
    await extractOne(page, 0);
    await expect(footer(page)).toContainText("Extraction finished: 1 done");
    await expect(footer(page)).not.toContainText(/error|HTTP/);
  });
});

// ---- R66B-3: "Revert" drops every unsaved profile edit without a question ----
const section = (page: Page, n: RegExp) => page.getByRole("navigation", { name: /sections/i }).getByRole("button", { name: n }).click();
const revert = (page: Page) => page.getByRole("button", { name: "Revert" }).click();
test("R66B-3 Revert asks before it drops unsaved edits", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Profile");
    await section(page, /experience/i);
    const role = page.getByLabel("Position", { exact: true }).filter({ visible: true }).first();
    await role.fill("Typed for an hour");
    await expect(page.getByText("Not saved")).toBeVisible();
    await revert(page);
    await page.waitForTimeout(800);
    const asked = await page.getByRole("alertdialog").or(page.getByRole("dialog")).count();
    const kept = asked ? "asked" : await role.inputValue();
    expect(["asked", "Typed for an hour"]).toContain(kept);
  });
});
test("R66B-3 control: loading the example over unsaved edits asks", async ({ browser }) => {
  await own(browser, async (page, data) => {
    rmSync(path.join(data, "profile.yaml"));
    await page.reload();
    await nav(page, "Profile");
    await page.getByLabel("City", { exact: true }).filter({ visible: true }).first().fill("Typed");
    await page.getByRole("button", { name: "Load example profile" }).click();
    await expect(page.getByRole("alertdialog").or(page.getByRole("dialog"))).toContainText("You have unsaved changes");
  });
});
test("R66B-3 control: Revert with nothing typed is off, and restores the saved text", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Profile");
    await expect(page.getByRole("button", { name: "Revert" })).toBeDisabled();
    await section(page, /experience/i);
    const role = page.getByLabel("Position", { exact: true }).filter({ visible: true }).first();
    const was = await role.inputValue();
    await role.fill("Other");
    await revert(page);
    const d = page.getByRole("alertdialog").or(page.getByRole("dialog"));
    if (await d.count()) await d.getByRole("button").last().click();
    await expect(role).toHaveValue(was);
  });
});

// ---- R66B-4: a source switched off still counts as failing ----
const slugSql = "(select slug from companies where enabled = 1 order by slug limit 1)";
test("R66B-4 a source that is off is not counted as failing", async ({ browser }) => {
  await own(browser, async (page, data) => {
    sql(data, `update companies set last_error = ''`);
    sql(data, `update companies set last_error = 'HTTP 404', last_fetch_at = '2026-12-27T10:00:00Z' where slug = ${slugSql}`);
    await nav(page, "Sources");
    await expect(page.getByText("1 failing")).toBeVisible(); // control: it is on
    await page.getByRole("row").filter({ hasText: "HTTP 404" }).getByRole("checkbox").click();
    await expect.poll(() => sql(data, `select disabled d from companies where slug = ${slugSql}`)[0].d).toBe(1);
    await expect(page.getByText(/\d+ failing/)).toHaveCount(0, { timeout: 3000 });
  });
});
test("R66B-4 control: the error goes away after the source works again", async ({ browser }) => {
  await own(browser, async (page, data) => {
    sql(data, `update companies set last_error = 'HTTP 404' where slug = ${slugSql}`);
    await nav(page, "Sources");
    await expect(page.getByText(/\d+ failing/)).toBeVisible();
    sql(data, `update companies set last_error = '', last_success_at = '2026-12-28T01:00:00Z'`);
    await nav(page, "Inbox");
    await nav(page, "Sources");
    await expect(page.getByText(/\d+ failing/)).toHaveCount(0);
  });
});

// ---- areas checked without a finding ----
test("checked: rename and reopen a saved view, reorder the profile", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await openAll(page);
    await page.getByPlaceholder(/Search/i).first().fill("Hemşire");
    await page.waitForTimeout(600);
    await page.getByRole("button", { name: /Save.*view|Save view/i }).filter({ visible: true }).first().click();
    await page.getByRole("dialog").getByRole("textbox").fill("Nurses");
    await page.getByRole("dialog").getByRole("button", { name: "Save" }).click();
    const v = page.getByRole("button", { name: /^Nurses/ });
    await v.hover();
    await page.getByRole("button", { name: "Rename" }).filter({ visible: true }).first().click();
    await page.getByRole("dialog").getByRole("textbox").fill("Ward");
    await page.getByRole("dialog").getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("button", { name: /^Ward/ })).toBeVisible();
    await page.reload();
    await page.getByRole("button", { name: /^Ward/ }).click();
    await expect(page.getByPlaceholder(/Search/i).first()).toHaveValue("Hemşire");
    await nav(page, "Profile");
    await section(page, /experience/i);
    const roles = page.getByLabel("Position", { exact: true }).filter({ visible: true });
    const before = await roles.evaluateAll((l) => l.map((e) => (e as HTMLInputElement).value));
    console.log("roles", before);
    if (before.length > 1) {
      await page.getByRole("button", { name: "Move down" }).filter({ visible: true }).first().click();
      await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).first().click();
      await page.waitForTimeout(600);
      const y = readFileSync(path.join(data, "profile.yaml"), "utf8");
      expect(y.indexOf(before[1])).toBeLessThan(y.indexOf(before[0]));
    }
  });
});
