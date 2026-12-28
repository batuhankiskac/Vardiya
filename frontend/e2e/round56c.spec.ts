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

/** Runs `body` in an app of its own. */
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

/** The example profile as a student, so that the programmes screen is there. */
async function student(browser: Browser, body: (page: Page) => Promise<void>, size?: { width: number; height: number }) {
  const dir = mkdtempSync(path.join(tmpdir(), "vardiya-r56c-"));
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

const focused = (page: Page) => page.evaluate(() => document.activeElement?.tagName);
const programme = (page: Page) => page.locator("aside").filter({ visible: true }).last();

for (const n of [50, 250]) {
  test(`1 the open job stays open when ${n} newer jobs arrive`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, data) => {
      await open(page, "Gelen Kutusu");
      await page.getByRole("option", { name: /Sorumlu Hemşire/ }).click();
      const detail = page.locator("[data-job-detail]");
      await expect(detail.getByRole("heading", { name: "Sorumlu Hemşire" })).toBeVisible();
      seed(data, n, (i) => ({ title: `Yeni Hemşire ${i}`, company: `Kurum ${i}`, city: "İzmir", posted: new Date(Date.now() + 60_000 + i * 1000) }));
      await open(page, "Bugün");
      await page.getByRole("complementary").first().getByRole("button", { name: /^Gelen Kutusu/ }).click(); // reloads the list, as every finished source does
      await expect(page.getByRole("option", { name: new RegExp(`Yeni Hemşire ${n - 1}\\b`) })).toBeAttached(); // control: the new list is shown
      await page.waitForTimeout(500);
      await expect(detail.getByRole("heading", { name: "Sorumlu Hemşire" }), "another job was opened").toBeVisible({ timeout: 2000 });
    });
  });
}

test("2 the lira sign is not drawn as a pound sign", async ({ browser }) => {
  await own(browser, ["-lang", "tr"], async (page) => {
    const like = await page.evaluate(async () => {
      const family = getComputedStyle(document.body).fontFamily;
      const first = family.split(",")[0];
      await document.fonts.load(`100px ${first}`, "₺£€L");
      const draw = (ch: string, font = family) => {
        const c = document.createElement("canvas");
        c.width = c.height = 160;
        const g = c.getContext("2d", { willReadFrequently: true })!;
        g.font = `120px ${font}`;
        g.fillText(ch, 10, 130);
        const px = g.getImageData(0, 0, 160, 160).data;
        return Array.from({ length: 160 * 160 }, (_, i) => px[i * 4 + 3] > 127);
      };
      const same = (a: boolean[], b: boolean[]) => a.filter((v, i) => v && b[i]).length / a.filter((v, i) => v || b[i]).length;
      const pound = draw("£");
      return { loaded: document.fonts.check(`100px ${first}`, "₺"), own: same(draw("₺", `${first}, monospace`), draw("₺", `${first}, sans-serif`)), lira: same(draw("₺"), pound), euro: same(draw("€"), pound) };
    });
    expect(like.loaded).toBe(true); // control
    expect(like.own).toBe(1); // control: drawn by the font of the app, not by a fallback
    expect(like.euro).toBeLessThan(0.5); // control: another currency sign does not look like a pound
    expect(like.lira, "₺ has the shape of £").toBeLessThan(0.5);
  });
});

test("3 deleting a programme of one's own asks first", async ({ browser }) => {
  await student(browser, async (page) => {
    await page.getByRole("button", { name: "Program ekle" }).click();
    const d = page.getByRole("dialog");
    await d.getByRole("textbox").nth(1).fill("Deneme AŞ");
    await d.getByRole("textbox").nth(2).fill("Benim Programım");
    await d.getByRole("button", { name: "Kaydet" }).click();
    const row = page.getByRole("button", { name: /Benim Programım/ }).filter({ visible: true });
    await expect(row).toBeVisible();
    await programme(page).getByRole("button", { name: "Takip et", exact: true }).click();
    await expect(programme(page).getByRole("button", { name: "Güncelle" })).toBeVisible(); // control: tracked
    await programme(page).getByRole("button", { name: "Sil", exact: true }).click();
    await page.waitForTimeout(1000);
    expect.soft(await page.getByRole("alertdialog").count(), "no question").toBe(1);
    expect(await row.count(), "the programme and its reminder are gone").toBe(1);
  });
});

test("4a closing the programme panel gives the focus back", async ({ browser }) => {
  await student(browser, async (page) => {
    const row = page.getByRole("button", { name: /Turkcell/ }).filter({ visible: true }).first();
    await row.focus();
    await page.keyboard.press("Enter");
    const x = programme(page).getByRole("button", { name: "Kapat", exact: true });
    await x.focus();
    expect(await focused(page)).toBe("BUTTON"); // control
    await page.keyboard.press("Enter");
    await expect(x).toBeHidden();
    await expect.poll(() => focused(page), { timeout: 1500 }).toBe("BUTTON");
  });
});

test("4b tracking a programme keeps the focus in the panel", async ({ browser }) => {
  await student(browser, async (page) => {
    await page.getByRole("button", { name: /Turkcell/ }).filter({ visible: true }).first().click();
    const track = programme(page).getByRole("button", { name: "Takip et", exact: true });
    await track.focus();
    expect(await focused(page)).toBe("BUTTON"); // control
    await page.keyboard.press("Enter");
    await expect(programme(page).getByRole("button", { name: "Güncelle" })).toBeVisible();
    await expect.poll(() => focused(page), { timeout: 1500 }).toBe("BUTTON");
  });
});

test("5a the job chosen with j is told to screen readers", async ({ browser }) => {
  await own(browser, ["-lang", "tr"], async (page) => {
    await open(page, "Gelen Kutusu");
    const chosen = page.locator("[role=listbox] [role=option][aria-selected=true]");
    await expect(chosen).toHaveCount(1);
    const before = await chosen.innerText();
    await page.keyboard.press("j");
    await expect.poll(() => chosen.innerText()).not.toBe(before); // control: j moves the choice
    const told = await page.evaluate(() => {
      const a = document.activeElement!;
      const active = document.getElementById(a.getAttribute("aria-activedescendant") ?? "");
      const live = [...document.querySelectorAll("[aria-live], [role=status]")].map((e) => e.textContent).join("|");
      return a.matches("[role=option]") || active?.matches("[role=option]") || live.includes(document.querySelector("[role=listbox] [role=option][aria-selected=true] span.font-semibold")!.textContent!);
    });
    expect(told, "neither focus, aria-activedescendant nor a live region").toBe(true);
  });
});

test("5b the command chosen with an arrow key in the palette is told to screen readers", async ({ browser }) => {
  await own(browser, ["-lang", "tr"], async (page) => {
    await page.keyboard.press("Control+k");
    const palette = page.getByRole("dialog");
    await expect(palette.locator("input")).toBeFocused();
    const chosen = palette.locator("button.bg-selected");
    const before = await chosen.innerText();
    await page.keyboard.press("ArrowDown");
    await expect.poll(() => chosen.innerText()).not.toBe(before); // control: the arrow moves the choice
    const told = await page.evaluate(() => {
      const a = document.activeElement!;
      return a.matches("[data-index]") || !!a.getAttribute("aria-activedescendant") || !!document.querySelector("[role=dialog] [aria-live], [role=dialog] [role=status]")?.textContent;
    });
    expect(told, "neither focus, aria-activedescendant nor a live region").toBe(true);
  });
});

test("6 the number of employers is written like the other numbers", async ({ browser }) => {
  await own(browser, ["-lang", "tr"], async (page, data) => {
    seed(data, 1500, (i) => ({ title: `Hemşire ${i}`, company: `Kurum ${i}`, city: "İzmir", posted: new Date(Date.now() - i * 60_000) }));
    await open(page, "Gelen Kutusu");
    await page.getByRole("button", { name: "Tümü", exact: true }).click();
    await page.getByRole("button", { name: "Filtreler" }).click();
    await expect(page.getByText(/^1\.513$/).first()).toBeVisible(); // control: counts have the separator
    const all = page.getByRole("button", { name: /^Tümünü göster/ });
    expect((await all.allInnerTexts()).filter((s) => /\d{4}/.test(s))).toEqual([]);
  });
});

for (const [what, size] of [["1000x700", { width: 1000, height: 700 }], ["1000x700 at 200 %", { width: 500, height: 350 }]] as const) {
  test(`7 the header buttons of Kaynaklar can be reached with the mouse, ${what}`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page) => {
      await page.getByRole("complementary").first().getByRole("button", { name: /^Kaynaklar/ }).click();
      const h = page.getByRole("heading", { level: 1, name: "Kaynaklar" });
      await expect(h).toBeVisible();
      await h.hover();
      await page.mouse.wheel(600, 0); // a page that scrolls would bring them in
      await page.waitForTimeout(500);
      for (const name of ["Şirket ekle", "Tümünü çek"]) {
        const box = (await page.getByRole("button", { name }).first().boundingBox())!;
        expect.soft(box.x + box.width, `right edge of "${name}"`).toBeLessThanOrEqual(size.width);
      }
    }, size);
  });
}
