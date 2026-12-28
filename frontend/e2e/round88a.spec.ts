import type { Browser, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readdirSync } from "node:fs";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>, lang = "en") {
  const app = await startApp(["-lang", lang]);
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 800 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
const sql = (data: string, q: string) => execFileSync("python3", ["-c", "import sqlite3,sys;c=sqlite3.connect(sys.argv[1],timeout=20);r=c.executescript(sys.argv[2]) if ';' in sys.argv[2] else c.execute(sys.argv[2]).fetchall();c.commit();print(r)", data + "/" + readdirSync(data).find((f) => f.endsWith(".db")), q]).toString();

// Sorted by "Next step", a step without a date stands before the rows that have none.
test("sorting by next step keeps the steps without a date together", async ({ browser }) => {
  await own(browser, async (page, data) => {
    sql(data, `UPDATE jobs SET user_state = 'new'; UPDATE jobs SET user_state = 'applied' WHERE id IN (SELECT id FROM jobs WHERE id NOT IN (SELECT job_id FROM job_merges) ORDER BY id LIMIT 6);
      INSERT INTO job_tracking(job_id, next_action, next_action_at, contact, deadline_at, updated_at)
      SELECT id, CASE n WHEN 2 THEN 'Dated later' WHEN 5 THEN 'Dated soon' ELSE 'Undated ' || n END, CASE n WHEN 2 THEN '2027-03-01T09:00:00Z' WHEN 5 THEN '2027-02-01T09:00:00Z' ELSE '' END, '', '', '2026-12-28T00:00:00Z'
      FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS n FROM jobs WHERE user_state = 'applied') WHERE n IN (2, 4, 5, 6);`);
    await nav(page, "Tracker");
    await page.getByRole("tab", { name: "Table" }).click();
    const rows = page.locator("tbody tr:visible");
    await expect(rows).toHaveCount(6);
    await page.getByRole("button", { name: "Next step" }).click();
    const steps = async () => (await rows.locator("td:nth-child(5)").allInnerTexts()).map((s) => s.replace(/\s+/g, " ").trim());
    const asc = await steps();
    console.log("asc", JSON.stringify(asc));
    expect(asc[0]).toContain("Dated soon"); // control
    expect(asc[1]).toContain("Dated later"); // control
    expect.soft(asc.slice(4)).toEqual(["", ""]);
    await page.getByRole("button", { name: "Next step" }).click();
    const desc = await steps();
    console.log("desc", JSON.stringify(desc));
    expect(desc[0]).toContain("Dated later"); // control
    expect.soft(desc.slice(4)).toEqual(["", ""]);
    // narrow: nothing leaves its card
    sql(data, `UPDATE job_tracking SET next_action = 'Send the signed form and the certificates to the recruiter in Ankara by post';`);
    await page.getByRole("tab", { name: "Board" }).click();
    await page.reload();
    await nav(page, "Tracker");
    const wide = await page.locator("[data-job-id]:visible").evaluateAll((els) => els.filter((e) => e.scrollWidth > e.clientWidth + 1).length);
    expect(wide).toBe(0);
  });
});
