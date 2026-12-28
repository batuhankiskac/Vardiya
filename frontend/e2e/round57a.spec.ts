import type { Browser, Page } from "@playwright/test";
import { DatabaseSync } from "node:sqlite";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { expect, open, startApp, test } from "./app";

const fold = (s: string) => s.replace(/İ/g, "i").replace(/I/g, "i").toLowerCase().replace(/ı/g, "i").normalize("NFD").replace(/[\u0300-\u036f]/g, "");
/** Copies demo job rows into the database of the running app. */
function seed(data: string, n: number, make: (i: number) => { title: string; company: string; city: string; posted: Date }) {
  const db = new DatabaseSync(path.join(data, "vardiya.db"), { timeout: 5000 });
  const cols = (db.prepare("SELECT name FROM pragma_table_info('jobs')").all() as { name: string }[]).map((c) => c.name).filter((c) => c !== "id");
  const base = db.prepare("SELECT * FROM jobs WHERE title = 'Yoğun Bakım Hemşiresi'").get() as Record<string, never>;
  const put = db.prepare(`INSERT INTO jobs (${cols.join(",")}) VALUES (${cols.map(() => "?").join(",")})`);
  const idx = db.prepare("INSERT INTO jobs_fts(rowid, title, company, location_text, description_text) VALUES (?,?,?,?,?)");
  const start = (db.prepare("SELECT COALESCE(MAX(id),0) m FROM jobs").get() as { m: number }).m;
  db.exec("BEGIN IMMEDIATE");
  for (let i = 0; i < n; i++) {
    const j = make(i);
    const at = j.posted.toISOString().replace(/\.\d+Z/, "Z");
    const k = `seed-${start + i + 1}`;
    const row = { ...base, canonical_key: k, source_id: k, url: `https://ilan.example.com/${k}`, apply_url: "", title: j.title, company: j.company, company_slug: k, city: j.city, location_text: j.city, posted_at: at, first_seen_at: at, last_seen_at: at } as unknown as Record<string, never>;
    const r = put.run(...cols.map((c) => row[c]));
    idx.run(r.lastInsertRowid, fold(j.title), fold(j.company), fold(j.city), "");
  }
  db.exec("COMMIT");
  db.close();
}

async function own(browser: Browser, args: string[], body: (page: Page, data: string) => Promise<void>, size = { width: 1000, height: 700 }) {
  const app = await startApp(args);
  const page = await browser.newPage({ viewport: size });
  try {
    await page.goto(app.url);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}

async function student(browser: Browser, body: (page: Page) => Promise<void>, size?: { width: number; height: number }) {
  const dir = mkdtempSync(path.join(tmpdir(), "vardiya-r57a-"));
  const file = path.join(dir, "student.yaml");
  const text = readFileSync(path.resolve(import.meta.dirname, "../../docs/examples/profile.nurse.yaml"), "utf8");
  writeFileSync(file, /career_stage:/.test(text) ? text.replace(/career_stage:.*/, "career_stage: student") : text.replace(/^preferences:.*$/m, "$&\n  career_stage: student"));
  try {
    await own(browser, ["-lang", "tr", "-profile", file], async (page) => {
      await open(page, "Programlar");
      await body(page);
    }, size);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
const programme = (page: Page) => page.locator("aside").filter({ visible: true }).last();
const where = (page: Page) => page.evaluate(() => `${document.activeElement?.tagName} ${(document.activeElement?.textContent ?? "").slice(0, 40)}`);

/** Every call of the page takes `ms` longer. */
const slowCalls = (page: Page, ms: number) =>
  page.route("**/wails/runtime**", async (r) => {
    await new Promise((f) => setTimeout(f, ms));
    await r.continue().catch(() => {});
  });

for (const slow of [false, true]) {
  // Not slowed it fails in some runs only: the row leaves before or after the focus.
  test(`1 deleting a programme keeps the focus on the screen${slow ? ", list read again in 150 ms" : ""}`, async ({ browser }) => {
    await student(browser, async (page) => {
      await page.getByRole("button", { name: "Program ekle" }).click();
      const d = page.getByRole("dialog");
      await d.getByRole("textbox").nth(1).fill("Deneme AŞ");
      await d.getByRole("textbox").nth(2).fill("Benim Programım");
      await d.getByRole("button", { name: "Kaydet" }).click();
      const row = page.getByRole("button", { name: /Benim Programım/ }).filter({ visible: true });
      await expect(row).toBeVisible();
      await row.focus();
      await page.keyboard.press("Enter");
      const x = programme(page).getByRole("button", { name: "Kapat", exact: true });
      await x.focus();
      await page.keyboard.press("Enter");
      await expect(x).toBeHidden();
      await page.waitForTimeout(300);
      expect(await where(page)).toMatch(/^BUTTON/); // control: closing gives it back
      await page.keyboard.press("Enter");
      const del = programme(page).getByRole("button", { name: "Sil", exact: true });
      await del.focus();
      await page.keyboard.press("Enter");
      await expect(page.getByRole("alertdialog")).toBeVisible();
      if (slow) await slowCalls(page, 150);
      await page.keyboard.press("Enter");
      await expect(row).toHaveCount(0);
      await page.waitForTimeout(500);
      expect(await where(page)).toMatch(/^BUTTON/);
    });
  });
}


for (const moved of [false, true]) {
  test(`2 the open job stays open when 197 newer jobs arrive${moved ? " and it was chosen while the list was read again" : ""}`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, data) => {
      await open(page, "Gelen Kutusu");
      const rows = page.locator("[id^=job-option-]");
      const chosen = page.locator("[id^=job-option-][aria-selected=true] span.font-semibold").first();
      const detail = page.locator("[data-job-detail]");
      await rows.nth(1).click();
      await page.waitForTimeout(300);
      seed(data, 197, (i) => ({ title: `Yeni Hemşire ${i}`, company: `Kurum ${i}`, city: "İzmir", posted: new Date(Date.now() + 60_000 + i * 1000) }));
      await open(page, "Bugün");
      await slowCalls(page, 1000);
      await page.getByRole("complementary").first().getByRole("button", { name: /^Gelen Kutusu/ }).click(); // reloads the list
      if (moved) {
        await page.waitForTimeout(150); // the list is on its way
        await rows.nth(5).click();
      }
      const title = await chosen.innerText();
      expect(await rows.count(), "rows").toBeLessThan(20); // control: still the old list
      await expect(page.getByRole("option", { name: /Yeni Hemşire 196\b/ })).toBeAttached({ timeout: 10_000 }); // control: the new list is shown
      await page.waitForTimeout(4000);
      await expect(detail.getByRole("heading", { name: title }).first(), "another job was opened").toBeVisible({ timeout: 2000 });
    });
  });
}
