import { DatabaseSync } from "node:sqlite";
import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav } from "./provider";

test.setTimeout(150_000);
let ai = "";
const st = { delay: 0, fail: 0, calls: [] as string[] };
test.beforeEach(() => void Object.assign(st, { delay: 0, fail: 0, calls: [] }));
test.beforeAll(async () => {
  const srv = createServer((q, r) => {
    let raw = "";
    q.on("data", (d) => (raw += d));
    q.on("end", () => {
      const name = JSON.parse(raw || "{}").response_format?.json_schema?.name ?? "";
      st.calls.push(name);
      const week = (n: number) => ({ goal_tr: `Goal ${n}`, tasks_tr: [`Task ${n}a`, `Task ${n}b`], resources: [{ title: "A book", url: "", kind: "book" }] });
      const out = { summary_tr: "Sum", weeks: [week(1), week(2)], project: { title_tr: "P", description_tr: "D", deliverables_tr: ["x"], fact_hint_tr: "h" } };
      setTimeout(() => {
        r.writeHead(st.fail || 200, { "content-type": "application/json" });
        r.end(JSON.stringify(st.fail ? { error: { message: "no" } } : { id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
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
const tab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).or(page.getByRole("button", { name, exact: true })).filter({ visible: true }).first().click();

/** Two missing skills on the Skills tab, and a saved plan for the first. */
async function savedPlan(page: Page, data: string) {
  await connect(page, ai);
  db(data, `UPDATE jobs SET skills_required='["Kubernetes","Welding"]', extraction_status='done'`);
  await nav(page, "Insights");
  await page.getByRole("combobox").filter({ visible: true }).first().selectOption({ label: "All open jobs" });
  await makePlan(page, "Kubernetes");
  await page.getByRole("button", { name: "Save plan" }).click();
  await expect.poll(() => db(data, "SELECT saved FROM learning_plans")[0]?.saved).toBe(1);
}
async function makePlan(page: Page, skill: string) {
  await page.getByRole("listitem").filter({ hasText: skill }).filter({ visible: true }).getByRole("button").first().click();
}

// A plan takes minutes to write; meanwhile the user opens a saved one and ticks a task.
for (const c of [
  { name: "while another plan is being made", busy: true },
  { name: "control: nothing is being made", busy: false },
])
  test(`R75B a ticked task is kept: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await savedPlan(page, data);
      if (c.busy) {
        st.delay = 12_000;
        await tab(page, "Skills");
        await makePlan(page, "Welding");
        await expect(page.getByText(/Preparing a plan for "Welding"/)).toBeVisible();
        await page.getByRole("complementary").getByRole("button", { name: /^Kubernetes/ }).click();
      }
      const box = page.getByRole("checkbox", { name: "Task 1a" });
      await expect(box).toBeEnabled();
      await box.click();
      await expect.poll(() => db(data, "SELECT progress FROM learning_plans WHERE saved = 1")[0].progress, { timeout: 4000 }).toContain("1");
      await expect(box).toBeChecked();
    });
  });

/** Opens Insights again; the plan stays on screen, all screens stay mounted. */
const back = (page: Page) => page.getByRole("complementary").first().getByRole("button", { name: /^(Insights|İçgörüler)/ }).click();
const warning = { en: /This plan is a suggestion/, tr: /Bu plan bir öneridir/ };

// The open plan after the user switched the app's language in the settings.
for (const c of [
  { name: "Turkish chosen", lang: "tr" as const, reopen: false },
  { name: "control: Turkish chosen, plan opened again", lang: "tr" as const, reopen: true },
  { name: "control: English kept", lang: "en" as const, reopen: false },
])
  test(`R75B the open plan follows the language: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await savedPlan(page, data);
      await nav(page, "Settings");
      await page.locator("main select").filter({ has: page.locator('option[value="tr"]') }).filter({ visible: true }).first().selectOption(c.lang);
      await page.waitForTimeout(800);
      await back(page);
      await page.waitForTimeout(500);
      if (c.reopen) await page.getByRole("complementary").getByRole("button", { name: /^Kubernetes/ }).click();
      await expect(page.getByText(c.lang === "tr" ? "1. hafta" : "Week 1").filter({ visible: true })).toBeVisible();
      await expect(page.getByText(warning[c.lang]).filter({ visible: true })).toBeVisible();
    });
  });

// The open plan after the profile it was made for was changed.
for (const c of [
  { name: "profile changed", change: true, reopen: false },
  { name: "control: profile changed, plan opened again", change: true, reopen: true },
  { name: "control: profile as it was", change: false, reopen: false },
])
  test(`R75B the open plan says that the profile changed: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await savedPlan(page, data);
      if (c.change) {
        const file = path.join(data, "profile.yaml");
        const before = readFileSync(file, "utf8");
        await nav(page, "Profile");
        await page.waitForTimeout(800);
        await page.getByRole("button", { name: /^Preferences/ }).filter({ visible: true }).first().click();
        await page.getByText("I am open to relocating").click();
        await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).click();
        await expect.poll(() => readFileSync(file, "utf8") !== before).toBe(true);
      }
      await back(page);
      await page.waitForTimeout(800);
      if (c.reopen) await page.getByRole("complementary").getByRole("button", { name: /^Kubernetes/ }).click();
      const badge = page.getByText("Profile changed", { exact: true }).filter({ visible: true });
      await expect(badge).toHaveCount(c.change ? 1 : 0);
    });
  });
