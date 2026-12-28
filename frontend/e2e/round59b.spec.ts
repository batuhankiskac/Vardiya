// Inbox as daily work: two quick decisions about one job, the open job after a search.
import type { Page } from "@playwright/test";
import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import { expect, startApp, test } from "./app";

const rows = (page: Page) => page.getByRole("listbox").getByRole("option");
const title = (page: Page) => page.locator("[data-job-detail]").getByRole("heading", { level: 1 });
const database = (data: string) => new DatabaseSync(path.join(data, "vardiya.db"), { timeout: 5000 });
const job = "Fizyoterapist";

/** Every test changes jobs, so each has its own app. */
const inbox = (name: string, prepare: (data: string) => void, body: (page: Page, data: string) => Promise<void>) =>
  test(name, async ({ browser }) => {
    const app = await startApp(["-lang", "en"]);
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    try {
      prepare(app.data);
      await page.goto(app.url);
      await page.getByRole("complementary").first().getByRole("button", { name: /^Inbox/ }).click();
      await page.getByRole("button", { name: "All", exact: true }).click(); // not only "Fits me"
      await expect(rows(page).first()).toBeVisible();
      await body(page, app.data);
    } finally {
      await page.close();
      await app.stop();
    }
  });

for (const [name, keys, wait, end] of [
  ["1a save, then hide (control: one after the other)", ["s", "h"], 1200, "hidden"],
  ["1b save, then hide while the first is being stored", ["s", "h"], 150, "hidden"],
  ["1c save and take it back (control: one after the other)", ["s", "s"], 1200, "new"],
  ["1d save and take it back while the first is being stored", ["s", "s"], 150, "new"],
] as const) {
  inbox(name, () => {}, async (page, data) => {
    const row = rows(page).filter({ hasText: job });
    await row.click();
    await expect(title(page)).toHaveText(job);
    // A source is being stored: every call waits for the only connection.
    await page.route("**/wails/**", async (r) => {
      await new Promise((f) => setTimeout(f, 200));
      await r.fallback();
    });
    for (const k of keys) {
      await page.keyboard.press(k);
      await page.waitForTimeout(wait);
    }
    await page.waitForTimeout(1500);
    const db = database(data);
    const { state } = db.prepare("SELECT user_state state FROM jobs WHERE title = ?").get(job) as { state: string };
    db.close();
    const shown = await row.count();
    expect(state, `the list shows ${shown ? "the job" : "no such job any more"}`).toBe(end);
    expect(shown).toBe(end === "hidden" ? 0 : 1);
  });
}

/** Adds `n` newer jobs, so that the demo jobs are at the end of the list. */
function newer(data: string, n: number) {
  const db = database(data);
  const cols = (db.prepare("SELECT name FROM pragma_table_info('jobs')").all() as { name: string }[]).map((c) => c.name).filter((c) => c !== "id");
  const base = db.prepare("SELECT * FROM jobs WHERE title = 'Yoğun Bakım Hemşiresi'").get() as Record<string, never>;
  const put = db.prepare(`INSERT INTO jobs (${cols.join(",")}) VALUES (${cols.map(() => "?").join(",")})`);
  db.exec("BEGIN IMMEDIATE");
  for (let i = 0; i < n; i++) {
    const at = new Date(Date.now() - i * 1000).toISOString().replace(/\.\d+Z/, "Z");
    const row = { ...base, canonical_key: `new-${i}`, source_id: `new-${i}`, company_slug: `new-${i}`, title: `Uzman ${i}`, posted_at: at, first_seen_at: at, last_seen_at: at } as unknown as Record<string, never>;
    put.run(...cols.map((c) => row[c]));
  }
  db.exec("COMMIT");
  db.close();
}

for (const n of [100, 400]) {
  inbox(`2 the job found by a search stays open when the search is cleared (${n} newer jobs)`, (data) => newer(data, n), async (page) => {
    const search = page.getByPlaceholder(/^Search/);
    await search.fill("fizyoterapist");
    await expect(rows(page)).toHaveCount(1);
    await rows(page).first().click();
    await expect(title(page)).toHaveText(job); // control
    await search.fill("");
    await expect.poll(async () => Number(await rows(page).first().getAttribute("aria-setsize"))).toBe(n + 13); // control: the whole list is back
    await page.waitForTimeout(500);
    await expect(title(page), "another job was opened").toHaveText(job, { timeout: 1000 });
  });
}
