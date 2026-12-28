import { DatabaseSync } from "node:sqlite";
import { appendFileSync, readFileSync } from "node:fs";
import { createServer } from "node:http";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav } from "./provider";

test.setTimeout(150_000);
let ai = "";
const st = { delay: 0, calls: [] as string[] };
test.beforeEach(() => void Object.assign(st, { delay: 0, calls: [] }));
test.beforeAll(async () => {
  const srv = createServer((q, r) => {
    let raw = "";
    q.on("data", (d) => (raw += d));
    q.on("end", () => {
      const b = JSON.parse(raw || "{}");
      const name = b.response_format?.json_schema?.name ?? "";
      st.calls.push(name);
      const f = [...new Set(JSON.stringify(b.messages ?? "").match(/exp\.\w+\.b\d+/g) ?? [])].slice(0, 1);
      const out = name === "job_match" ? { requirements: ["A", "B", "C"].map((x) => ({ text: "Need " + x, weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" })), verdict_tr: "Basvur", gaps: [] }
        : { employment_type: "full_time", remote: "unknown", city: null, country: null, deadline: null, language: "tr", role_category: "healthcare", seniority: "unknown", skills_required: ["HBYS"], skills_nice: [], requirements: { class_years: null, gpa_min: null, graduation_window: null, languages: [], other: [] }, summary_tr: "Ozet", salary_text: null, evidence: [] };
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
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
const db = (data: string, q: string) => {
  const d = new DatabaseSync(path.join(data, "vardiya.db"));
  d.exec("PRAGMA busy_timeout=5000");
  try { return d.prepare(q).all() as Record<string, any>[]; } finally { d.close(); }
};

// The autopilot has queued its readings; the user switches it off (it costs money).
for (const c of [
  { name: "switched off", off: true },
  { name: "control: left on", off: false },
])
  test(`R74B the autopilot while postings are read: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await connect(page, ai);
      const sec = page.locator("section").filter({ has: page.getByRole("heading", { name: "Autopilot", exact: true }) }).filter({ visible: true });
      await sec.getByRole("checkbox").or(sec.getByRole("switch")).first().click();
      await expect.poll(() => db(data, "SELECT COUNT(*) n FROM settings WHERE key LIKE 'autopilot%'")[0].n).toBeGreaterThan(0);
      const cols = (db(data, "PRAGMA table_info(jobs)").map((x) => x.name) as string[]).filter((x) => x !== "id");
      const own = ["canonical_key", "source_id", "url", "company", "company_slug", "description_text"];
      for (let i = 0; i < 12; i++) // more wards than the app reads at once
        db(data, `INSERT INTO jobs(${cols}) SELECT ${cols.map((x) => (own.includes(x) ? `${x} || '-${i}'` : x))} FROM jobs WHERE company LIKE 'Örnek Körfez%' LIMIT 1`);
      db(data, `UPDATE jobs SET first_seen_at = strftime('%Y-%m-%dT%H:%M:%SZ','now','+2 seconds')`);
      await page.waitForTimeout(2500);
      st.delay = 3000;
      await nav(page, "Today");
      await page.getByRole("button", { name: /^Run now/ }).filter({ visible: true }).first().click();
      await expect.poll(() => st.calls.length, { timeout: 20_000 }).toBeGreaterThan(0);
      const open = () => db(data, "SELECT COUNT(*) n FROM job_queue WHERE kind='extract' AND state IN ('pending','running')")[0].n as number;
      if (c.off) {
        await nav(page, "Settings");
        await sec.getByRole("checkbox").or(sec.getByRole("switch")).first().click();
        await expect(sec.getByText("Off.")).toBeVisible();
      }
      const before = st.calls.length;
      const waiting = open();
      await expect.poll(open, { timeout: 60_000 }).toBe(0);
      await page.waitForTimeout(1000);
      console.log(c.name, "calls when switched:", before, "queue:", waiting, "calls at the end:", st.calls.length);
      expect(waiting).toBeGreaterThan(2);
      if (c.off) expect(st.calls.length).toBeLessThanOrEqual(before + 1);
      else expect(st.calls.length).toBeGreaterThan(before + 1);
    });
  });

// A comment the user wrote in profile.yaml, then a save in the form.
for (const c of [
  { name: "a comment", line: "\n# keep: ask Ayse before naming her\n", find: "ask Ayse" },
  { name: "control: a value", line: "", find: "ornekhastane" },
])
  test(`R74B a save in the form keeps the file's text: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      const file = path.join(data, "profile.yaml");
      appendFileSync(file, c.line);
      await page.reload();
      await nav(page, "Profile");
      await page.waitForTimeout(800);
      const name = page.getByLabel(/^(Full name|Name)/).filter({ visible: true }).first();
      await name.fill("Yeni Ad");
      await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).click();
      const dialog = await page.getByRole("dialog").or(page.getByRole("alertdialog")).filter({ visible: true }).count();
      await expect.poll(() => readFileSync(file, "utf8")).toContain("Yeni Ad");
      expect(dialog > 0 || readFileSync(file, "utf8").includes(c.find)).toBe(true);
    });
  });
