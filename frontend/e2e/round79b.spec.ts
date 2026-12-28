import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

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

/** A posting as a scheduled fetch stores it: a copy of an open one under a new id. */
function addJob(data: string) {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  try {
    db.exec("PRAGMA busy_timeout = 5000");
    const cols = (db.prepare("SELECT name FROM pragma_table_info('jobs')").all() as { name: string }[]).map((c) => c.name).filter((c) => c !== "id");
    const from = cols.map((c) => (c === "canonical_key" ? "canonical_key || '|r79b'" : c === "first_seen_at" ? "strftime('%Y-%m-%dT%H:%M:%SZ','now')" : c));
    const r = db.prepare(`INSERT INTO jobs(${cols.join(",")}) SELECT ${from.join(",")} FROM jobs WHERE company LIKE 'Örnek Körfez%' AND closed = 0 LIMIT 1`).run();
    expect(Number(r.changes)).toBe(1);
  } finally {
    db.close();
  }
}

// "+N new since you last looked" on a saved view. The view last opened is marked as looked at
// every minute, whether or not anybody can see it.
for (const c of [
  { name: "control: the view is on the screen", leave: async () => {}, want: 0 },
  { name: "control: another screen is open", leave: (p: Page) => nav(p, "Today"), want: 1 },
  { name: "control: the plain inbox is open", leave: (p: Page) => nav(p, "Inbox"), want: 1 },
  {
    name: "the window is hidden in the tray",
    leave: (p: Page) =>
      p.evaluate(() => {
        Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
        Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
        document.dispatchEvent(new Event("visibilitychange"));
      }),
    want: 1,
  },
  { name: "the list shows another search", leave: (p: Page) => p.getByPlaceholder(/^Search:/).fill("zzzz"), want: 1 },
])
  test(`R79B a new job in a saved view stays new until it is seen: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "Save view" }).click();
      await page.getByRole("dialog").getByRole("textbox").fill("My view");
      await page.getByRole("dialog").getByRole("button", { name: "Save" }).click();
      await expect(page.getByRole("dialog")).toHaveCount(0);
      const row = page.locator("div.group").filter({ has: page.getByRole("button", { name: "My view" }) });
      await row.getByRole("button", { name: "My view" }).click();
      await expect(row.locator("span.text-subtle").last()).toHaveText(/^\d+$/);
      const before = Number(await row.locator("span.text-subtle").last().textContent());
      await c.leave(page);
      await page.clock.runFor(1000);
      addJob(data);
      for (let i = 0; i < 2; i++) {
        await page.clock.runFor(61_000);
        await page.waitForTimeout(500);
      }
      await expect(row.locator("span.text-subtle").last()).toHaveText(String(before + 1)); // it is in the view
      await expect(row.getByText(/^\+\d+$/)).toHaveCount(c.want);
    });
  });
