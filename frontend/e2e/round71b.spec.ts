import { DatabaseSync } from "node:sqlite";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav } from "./provider";

test.setTimeout(90_000);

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
const sql = (data: string, q: string) => {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout=5000");
  try {
    return db.prepare(q).all() as Record<string, any>[];
  } finally {
    db.close();
  }
};

let srv: Server;
let url = "";
const st = { delay: 0, city: null as string | null };
test.beforeAll(async () => {
  srv = createServer((req, res) => {
    req.resume();
    req.on("end", () => setTimeout(() => {
      const out = { employment_type: "full_time", remote: "unknown", city: st.city, country: null, deadline: null, language: "tr", role_category: "healthcare", seniority: "unknown", skills_required: ["HBYS"], skills_nice: [], requirements: { class_years: null, gpa_min: null, graduation_window: null, languages: [], other: [] }, summary_tr: "Ozet", salary_text: null, evidence: [] };
      res.writeHead(200, { "content-type": "application/json" });
      res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
    }, st.delay));
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(srv.address() as AddressInfo).port}/v1`;
});
test.afterAll(() => void srv.close());

// The user corrects the city by hand while a reading by the AI (own click or the autopilot)
// is on its way. When it ends with a city, the field is made anew and the typed text is gone.
for (const c of [
  { name: "the reading finds a city", city: "Bursa", first: false },
  { name: "control: the reading finds no city", city: null, first: false },
  { name: "control: the typed city was stored before", city: "Bursa", first: true },
])
  test(`R71B a city typed while the job is read: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      Object.assign(st, { delay: 2500, city: c.city });
      const where = "WHERE company LIKE 'Örnek Körfez%'";
      const db = new DatabaseSync(path.join(data, "vardiya.db"));
      db.prepare(`UPDATE jobs SET city = '', location_text = '', field_src = '{}', extraction_status = '' ${where}`).run();
      db.close();
      await connect(page, url);
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "All", exact: true }).click(); // no place filter takes the job away
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      const d = page.locator("[data-job-detail]");
      await d.getByRole("button", { name: /^Extract/ }).click();
      await d.getByRole("button", { name: "Edit", exact: true }).click();
      const city = d.getByRole("group", { name: "City" }).getByRole("textbox");
      await city.click();
      await city.pressSequentially("Ankara");
      if (c.first) await city.press("Enter");
      await expect.poll(() => sql(data, `SELECT extraction_status s FROM jobs ${where}`)[0].s, { timeout: 10_000 }).toBe("done");
      await page.waitForTimeout(1200); // the refresh that follows
      await expect(city).toHaveValue("Ankara", { timeout: 1000 });
      if (!c.first) await city.press("Enter");
      await expect.poll(() => sql(data, `SELECT city FROM jobs ${where}`)[0].city).toBe("Ankara");
    });
  });
