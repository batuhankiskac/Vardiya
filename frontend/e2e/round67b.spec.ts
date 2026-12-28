import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(150_000);

async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.clock.install({ time: new Date() });
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}

const iso = (days: number) => new Date(Date.now() + days * 86400_000).toISOString().replace(/\.\d{3}Z$/, "Z");

// The night is simulated: every next step moves back by one and a half days in the
// database (what the clock of the backend would do), and the clock of the page
// goes on by ten hours. `applied` is the first number of the weekly line.
function setSteps(data: string, days: number) {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout = 5000");
  db.exec("UPDATE job_tracking SET next_action_at = '', deadline_at = ''");
  db.exec("UPDATE jobs SET deadline_at = ''");
  const { id } = db.prepare("SELECT id FROM jobs WHERE user_state = 'saved' AND closed = 0 LIMIT 1").get() as { id: number };
  db.prepare("INSERT INTO job_tracking(job_id, next_action, next_action_at, updated_at) VALUES (?, 'Call Ayla', ?, ?) ON CONFLICT(job_id) DO UPDATE SET next_action = excluded.next_action, next_action_at = excluded.next_action_at").run(id, iso(days), iso(0));
  db.close();
}

for (const c of [
  { name: "left open on the deadlines of the tracker", again: false },
  { name: "control: left and opened again", again: true },
])
  test(`R67B a night over: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      setSteps(data, 0.0001);
      await nav(page, "Tracker");
      await page.getByRole("tab", { name: "Deadlines" }).click();
      const main = page.locator("main");
      await expect(main.getByRole("heading", { name: /^Today/ }).last()).toBeVisible();
      setSteps(data, -1.5);
      if (c.again) {
        await nav(page, "Inbox");
        await nav(page, "Tracker");
      }
      await page.clock.runFor(10 * 3600_000);
      await page.evaluate(() => {
        window.dispatchEvent(new Event("focus"));
        document.dispatchEvent(new Event("visibilitychange"));
      });
      await page.waitForTimeout(500).catch(() => {});
      await expect(main.getByRole("heading", { name: /^Overdue/ })).toBeVisible();
    });
  });

test("R67B a night over: control, the Today screen follows by itself", async ({ browser }) => {
  await own(browser, async (page, data) => {
    setSteps(data, 0.0001);
    await nav(page, "Today");
    await expect(page.locator("main").getByText("Call Ayla").first()).toBeVisible({ timeout: 6000 }).catch(() => {});
    let asked = 0;
    page.on("request", (r) => void (r.method() === "POST" && asked++));
    setSteps(data, -1.5);
    await page.clock.runFor(60_000);
    expect(asked).toBeGreaterThan(0);
  });
});
