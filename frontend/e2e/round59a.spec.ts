import type { Browser, Page } from "@playwright/test";
import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

async function own(browser: Browser, body: (page: Page, sql: (q: string) => Record<string, unknown>[]) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await body(page, (q) => {
      const db = new DatabaseSync(path.join(app.data, "vardiya.db"), { timeout: 5000 });
      try {
        return db.prepare(q).all() as Record<string, unknown>[];
      } finally {
        db.close();
      }
    });
  } finally {
    await page.close();
    await app.stop();
  }
}

// store.upsertJob empties match_profile when the employer rewrites a posting
// (TestR59ARewrittenIsMarkedAsProfileChange); that is written here directly.
for (const [how, set, says] of [
  ["control: nothing changed", null, false],
  ["control: the profile changed", "other", true],
  ["the employer rewrote the posting", "", false],
] as const) {
  test(`8 the profile is said to have changed only when it has (${how})`, async ({ browser }) => {
    await own(browser, async (page, sql) => {
      // The version of the profile the app itself stores when it reads the profile.
      await nav(page, "Profile");
      const version = () => String(sql("SELECT value FROM settings WHERE key = 'profile.version'")[0]?.value ?? "");
      await expect.poll(version).not.toBe("");
      const now = version();
      const [job] = sql(`UPDATE jobs SET match_status = 'ranked', match_score = 80, match_reasons = '{}', match_profile = '${set ?? now}' WHERE title = 'Sorumlu Hemşire' RETURNING id, title`);
      expect(job, "the demo data has the job").toBeTruthy();
      await nav(page, "Inbox");
      const row = page.getByRole("option", { name: new RegExp(String(job.title).replace(/[()/+]/g, ".")) }).first();
      await row.click();
      await expect(page.locator("[data-job-detail]").getByRole("heading", { name: String(job.title) }).first()).toBeVisible(); // control
      await page.waitForTimeout(500);
      const said = await page.getByText(/Profile changed/).filter({ visible: true }).allInnerTexts();
      expect(said.length > 0, `on the screen: ${JSON.stringify(said)}`).toBe(says);
    });
  });
}
