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

function sql<T>(data: string, f: (db: DatabaseSync) => T): T {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  try {
    db.exec("PRAGMA busy_timeout = 5000");
    return f(db);
  } finally {
    db.close();
  }
}

function copyRow(db: DatabaseSync, table: string, where: string, set: Record<string, string>) {
  const cols = (db.prepare(`SELECT name FROM pragma_table_info('${table}')`).all() as { name: string }[]).map((c) => c.name).filter((c) => c !== "id");
  const r = db.prepare(`INSERT INTO ${table}(${cols.join(",")}) SELECT ${cols.map((c) => set[c] ?? c).join(",")} FROM ${table} WHERE ${where} LIMIT 1`).run();
  expect(Number(r.changes)).toBe(1);
}

// From R79A-5: the total leaves out a listed source as soon as the user has its board too,
// also when the user's own source has not brought those jobs.
for (const c of [
  { name: "the user's source has no jobs yet (just added, failing, or a narrow keyword filter)", board: "board", shared: false },
  { name: "control: another board", board: "'other-board'", shared: false },
  { name: "control: the user's source has the same jobs", board: "board", shared: true },
])
  test(`R80A total of open jobs: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      const want = sql(data, (db) => {
        const l = db.prepare("SELECT slug, ats FROM companies WHERE enabled = 1 AND user_added = 0 AND countries <> '' AND ats = 'greenhouse' LIMIT 1").get() as { slug: string; ats: string };
        for (let i = 0; i < 5; i++) {
          copyRow(db, "jobs", "closed = 0", { canonical_key: `'r80a|${i}|x'`, company_slug: `'${l.slug}'`, source: `'${l.ats}'` });
          const id = (db.prepare("SELECT MAX(id) id FROM jobs").get() as { id: number }).id;
          for (const slug of c.shared ? [l.slug, "u-r80a"] : [l.slug])
            db.prepare("INSERT INTO job_sources(source, company_slug, source_id, job_id, url, apply_url, first_seen_at, last_seen_at, active) SELECT ?, ?, ?, id, url, apply_url, first_seen_at, last_seen_at, 1 FROM jobs WHERE id = ?").run(l.ats, slug, `r80a-${i}`, id);
        }
        copyRow(db, "companies", `slug = '${l.slug}'`, { slug: "'u-r80a'", name: "'R80A own'", board: c.board, countries: "''", user_added: "1" });
        return (db.prepare("SELECT COUNT(*) n FROM jobs WHERE closed = 0 AND company_slug IN (SELECT slug FROM companies WHERE enabled = 1)").get() as { n: number }).n;
      });
      await nav(page, "Sources");
      await expect(page.getByText("R80A own")).toBeVisible();
      await expect(page.getByText(/^[\d,.]+ open jobs?$/).first()).toHaveText(new RegExp(`^${want} open`));
    });
  });

// From R79B-2: another order of the same jobs counts as "the list shows something else".
for (const c of [
  { name: "the list is only sorted another way", sort: true, want: 0 },
  { name: "control: the view as it is", sort: false, want: 0 },
])
  test(`R80A no "new" badge under the eyes: ${c.name}`, async ({ browser }) => {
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
      if (c.sort) {
        await page.getByLabel("Sort by").selectOption("first_seen");
      }
      await page.clock.runFor(1000);
      sql(data, (db) => copyRow(db, "jobs", "company LIKE 'Örnek Körfez%' AND closed = 0", { canonical_key: "canonical_key || '|r80a'", first_seen_at: "strftime('%Y-%m-%dT%H:%M:%SZ','now')" }));
      for (let i = 0; i < 2; i++) {
        await page.clock.runFor(61_000);
        await page.waitForTimeout(500);
      }
      await expect(row.locator("span.text-subtle").last()).toHaveText(String(before + 1));
      await expect(row.getByText(/^\+\d+$/)).toHaveCount(c.want);
    });
  });
