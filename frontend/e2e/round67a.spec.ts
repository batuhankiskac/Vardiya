import { DatabaseSync } from "node:sqlite";
import { createServer } from "node:http";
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


const toasts = (page: Page) => page.locator("body");
const extractList = async (page: Page) => {
  await page.getByRole("button", { name: "Extract list" }).click();
  await page.getByRole("button", { name: "Confirm" }).click();
};

// ---- R67A: what is said after a stop ----
test("R67A a stopped extraction is not called finished", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, ai);
    st.delay = 1200;
    await openAll(page);
    await extractList(page);
    await expect(footer(page)).toContainText(/Extracting [1-9]\d*\/\d+/, { timeout: 15_000 });
    console.log("footer before", await footer(page).innerText());
    await page.getByRole("button", { name: "Stop extraction" }).click();
    await expect(footer(page)).not.toContainText("Extracting");
    await page.waitForTimeout(400);
    console.log("footer after", await footer(page).innerText());
    await expect(toasts(page)).not.toContainText("Extraction finished", { timeout: 1000 });
  });
});
test("R67A control: an extraction that ends by itself is called finished", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, ai);
    await openAll(page);
    await extractList(page);
    await expect(toasts(page)).toContainText("Extraction finished", { timeout: 30_000 });
  });
});
test("R67A control: a stopped scoring says so", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, ai);
    st.delay = 1200;
    await openAll(page);
    await page.getByRole("button", { name: "Match", exact: true }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(footer(page)).toContainText(/Scoring [1-9]/, { timeout: 15_000 });
    await page.getByRole("button", { name: /stop|cancel/i }).filter({ visible: true }).first().click();
    await expect(toasts(page)).toContainText(/stopped/i, { timeout: 5000 });
  });
});

// ---- R67A: the open job after a stop, with or without work of the autopilot ----
for (const autopilot of [false, true])
  test(`R67A ${autopilot ? "" : "control: "}a stopped job can be extracted again${autopilot ? " while the autopilot reads another" : ""}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await connect(page, ai);
      st.delay = 20_000;
      await openAll(page);
      if (autopilot) {
        const id = sql(data, "select max(id) id from jobs where extraction_status = '' and closed = 0")[0].id;
        sql(data, `insert into job_queue(kind, key, payload, state, priority, next_run_at, created_at, updated_at) values ('extract', 'extract:${id}', '{"jobId":${id}}', 'pending', 3, '', '2026-12-28T00:00:00Z', '2026-12-28T00:00:00Z')`);
        await expect.poll(() => st.calls.length, { timeout: 15_000 }).toBe(1);
      }
      const job = page.getByRole("listbox").getByRole("option").first();
      await job.click();
      const button = detail(page).getByRole("button", { name: "Extract", exact: true });
      await button.click();
      await expect(button).toBeDisabled();
      await expect(footer(page)).toContainText("Extracting 0/");
      await page.getByRole("button", { name: "Stop extraction" }).click();
      await expect.poll(() => sql(data, "select count(*) n from job_queue where priority <> 3")[0].n).toBe(0);
      await expect(button).toBeEnabled({ timeout: 6000 });
    });
  });
