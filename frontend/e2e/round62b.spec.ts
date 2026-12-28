import { readFileSync } from "node:fs";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { Browser, Page } from "@playwright/test";
import { expect, open, startApp, test } from "./app";
import { cfg, provider } from "./provider";
import { createServer } from "node:http";

// Round 62, reviewer B: profile dialogs and programmes, in the Turkish UI.

const nurse = ["-lang", "tr"];
const student = ["-lang", "tr", "-profile", "docs/profile.example.yaml"];

async function own(browser: Browser, seed: string[], body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(seed);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "tr-TR", timezoneId: "Europe/Istanbul" });
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}

/** A provider with the answers of this file. */
const say: Record<string, (user: string) => any> = {
  cv_import: () => ({
    basics: { name: null, email: null, phone: null, city: null, summary: null, military_status: "Tamamlandı", links: [] }, education: [], projects: [], skills: [], languages: [], certifications: [], licences: [],
    experience: [{ company: "Deneme Hastanesi", role: "Hemşire", type: "full_time", location: null, start: "2010-01", end: "2012-01", quote: "Hemşire, Deneme Hastanesi 2010-01 2012-01", bullets: [] }],
  }),
  label_translations: (u) => ({ items: JSON.parse(/LABELS\n(\[.*\])/s.exec(u)![1]).map((l: any) => ({ key: l.key, text: "Model " + l.text })) }),
};
let url = "";
let close = () => {};
test.beforeAll(async () => {
  const server = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      const body = JSON.parse(raw || "{}");
      const name = body.response_format?.json_schema?.name ?? "";
      const user = body.messages?.at(-1)?.content ?? "";
      setTimeout(() => {
        res.writeHead(200, { "content-type": "application/json" });
        res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(say[name]?.(user) ?? {}) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, cfg.delay);
    });
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(server.address() as any).port}/v1`;
  close = () => void server.close();
});
test.afterAll(() => close());

const nav = (page: Page, s: string) => page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();
async function connect(page: Page) {
  await nav(page, "Ayarlar");
  await expect(page.getByRole("heading", { name: "Sağlayıcılar", exact: true })).toBeVisible();
  await page.locator("select").filter({ hasText: "Sağlayıcı türü seç" }).selectOption("custom");
  await page.getByRole("button", { name: "Ekle", exact: true }).click();
  const f = page.locator("div.rounded-lg").filter({ hasText: "Taban adres" }).filter({ visible: true });
  await f.getByLabel(/^Ad/).fill("Sahte");
  await f.getByLabel(/^Model/).fill("m");
  await f.getByLabel(/Taban adres/).fill(url);
  await f.getByRole("button", { name: "Kaydet", exact: true }).click();
  const rows = page.locator("section").filter({ has: page.getByRole("heading", { name: "Görev yönlendirme", exact: true }) }).locator("div.grid");
  for (let i = 0; i < 2; i++) {
    await rows.nth(i).locator("select").selectOption({ label: "Sahte" });
    await rows.nth(i).getByRole("button", { name: "Uygula" }).click();
    await expect(rows.nth(i).getByRole("button", { name: "Kaydedildi" })).toBeVisible();
  }
}
const save = async (page: Page) => {
  await page.getByRole("button", { name: "Kaydet", exact: true }).filter({ visible: true }).first().click();
  await expect(page.getByText(/^Kaydedildi\. Eşleşme/)).toBeVisible();
};
const yaml = (data: string) => readFileSync(path.join(data, "profile.yaml"), "utf8");

for (const typed of [false, true])
  test(`import: ${typed ? "a review left open does not overwrite what was typed since" : "control: the review fills the empty field"}`, async ({ browser }) => {
    await own(browser, nurse, async (page, data) => {
      await connect(page);
      await open(page, "Profil");
      await page.getByRole("button", { name: "CV metninden içe aktar" }).click();
      const dlg = page.getByRole("dialog");
      await dlg.locator("textarea").fill("Hemşire, Deneme Hastanesi 2010-01 2012-01. Askerlik: Tamamlandı. Yoğun bakım hemşireliği ve hasta takibi deneyimi olan aday.");
      await dlg.getByRole("button", { name: "Analiz et" }).click();
      await expect(dlg.getByRole("button", { name: "Seçilenleri uygula (2)" })).toBeVisible();
      if (typed) {
        await page.keyboard.press("Escape");
        await expect(dlg).toHaveCount(0);
        await page.getByLabel(/^Askerlik durumu/).fill("Tecilli, Aralık 2027'ye kadar");
        await save(page);
        await page.getByRole("button", { name: "CV metninden içe aktar" }).click();
        await expect(dlg.getByRole("button", { name: /Seçilenleri uygula/ })).toBeVisible();
      }
      const shown = await dlg.innerText();
      await dlg.getByRole("button", { name: /Seçilenleri uygula/ }).click();
      await expect(dlg).toHaveCount(0);
      expect(yaml(data)).toContain("Deneme Hastanesi"); // control: it was applied
      if (!typed) return expect(yaml(data)).toContain("military_status: Tamamlandı");
      expect(yaml(data).match(/military_status:.*/)?.[0] + "\nthe review said:\n" + shown.slice(0, 700)).toMatch(/^military_status:.*Tecilli/);
    });
  });

for (const typed of [false, true])
  test(`translate: ${typed ? "proposals left open do not overwrite a label written since" : "control: the proposal is stored"}`, async ({ browser }) => {
    await own(browser, nurse, async (page, data) => {
      await connect(page);
      await open(page, "Profil");
      await page.getByRole("button", { name: "Etiketleri çevir" }).click();
      const dlg = page.getByRole("dialog");
      await dlg.getByRole("button", { name: "Çeviri öner" }).click();
      const confirm = dlg.getByRole("button", { name: /Onayla ve kaydet/ });
      await expect(confirm).toBeVisible();
      if (typed) {
        await page.keyboard.press("Escape");
        await expect(dlg).toHaveCount(0);
        await page.getByRole("navigation", { name: "Profil bölümleri" }).getByRole("button", { name: "Ham YAML" }).click();
        const box = page.getByLabel("profile.yaml");
        await expect(box).toHaveValue(/school: Örnek Sağlık/);
        await box.fill((await box.inputValue()).replace(/( +)school: (Örnek Sağlık.*)/, "$1school: $2\n$1school_en: My Own Health University"));
        await page.waitForTimeout(500);
        await save(page);
        expect(yaml(data)).toContain("school_en: My Own Health University"); // control
        await page.getByRole("button", { name: "Etiketleri çevir" }).click();
        await expect(confirm).toBeVisible();
      }
      await confirm.click();
      await expect(dlg).toHaveCount(0);
      expect(yaml(data)).toContain("company_en: Model"); // control: the others are stored
      expect(yaml(data).match(/school_en:.*/)?.[0]).toBe(typed ? "school_en: My Own Health University" : "school_en: Model Örnek Sağlık Bilimleri Üniversitesi");
    });
  });

const panelOf = (page: Page) => page.locator("aside").filter({ has: page.getByRole("heading", { name: "Başvuru dönemi" }) });
const day = (n: number) => {
  const d = new Date(Date.now() + n * 86400000);
  return new Intl.DateTimeFormat("sv-SE", { timeZone: "Europe/Istanbul" }).format(d);
};
/** Adds a programme of the user, follows it, and puts a window and the result of a page check into the database. */
async function programme(page: Page, data: string, name: string, p: { open: string; close: string; status: string; seen: number }) {
  await nav(page, "Programlar");
  await page.getByRole("button", { name: "Program ekle" }).click();
  const dlg = page.getByRole("dialog");
  await dlg.getByPlaceholder("Şirket").fill("Deneme Holding");
  await dlg.getByPlaceholder("Program adı").fill(name);
  await dlg.getByRole("button", { name: "Kaydet" }).click();
  await expect(dlg).toHaveCount(0);
  await page.getByRole("button", { name: "Takip et", exact: true }).click();
  await expect(page.getByRole("button", { name: "Takibi bırak" })).toBeVisible();
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout = 5000");
  const id = (db.prepare("SELECT id FROM programs WHERE name = ?").get(name) as any).id;
  if (p.open || p.close) db.prepare("INSERT INTO program_windows(program_id, year, open_date, close_date, confidence, source) VALUES (?,?,?,?,'verified','user')").run(id, Number((p.open || p.close).slice(0, 4)), p.open, p.close);
  const at = new Date(Date.now() - p.seen * 86400000).toISOString().replace(/\.\d+Z/, "Z");
  db.prepare("UPDATE program_tracking SET status = ?, checked_at = ?, changed_at = ? WHERE program_id = ?").run(p.status, new Date().toISOString().replace(/\.\d+Z/, "Z"), at, id);
  db.close();
  await nav(page, "Bugün");
}

test("control: a programme whose page opened last week is open", async ({ browser }) => {
  await own(browser, student, async (page, data) => {
    await programme(page, data, "Deneme Programı", { open: day(-7), close: day(20), status: "open", seen: 7 });
    await nav(page, "Programlar");
    await expect(panelOf(page).getByText("Başvurular açık")).toBeVisible();
  });
});

test("a programme seen open last season is not open now", async ({ browser }) => {
  await own(browser, student, async (page, data) => {
    // Its page dropped the button after the season and says nothing since.
    await programme(page, data, "Deneme Programı", { open: day(-290), close: day(-260), status: "open", seen: 290 });
    await nav(page, "Programlar");
    const panel = panelOf(page);
    await expect(panel.getByText(/\(tahmini\)/)).toBeVisible(); // control: the next season is what is shown
    const text = (await panel.innerText()).replace(/\s+/g, " ");
    await expect(panel.getByText("Başvurular açık"), text).toHaveCount(0);
  });
});

test("Bugün: a programme whose page has opened early is not still to open", async ({ browser }) => {
  await own(browser, student, async (page, data) => {
    await programme(page, data, "Deneme Programı", { open: day(12), close: day(40), status: "open", seen: 2 });
    await nav(page, "Programlar");
    await expect(panelOf(page).getByText("Başvurular açık")).toBeVisible(); // control: the programme page knows
    await nav(page, "Bugün");
    const section = page.locator("section").filter({ has: page.getByRole("heading", { name: "Açılacak programlar" }) }).filter({ visible: true });
    await expect(section).toContainText("Mercedes-Benz"); // control: the list is loaded
    expect((await section.innerText()).replace(/\s+/g, " ")).not.toMatch(/gün sonra açılıyor Deneme Programı/);
  });
});

for (const [d, right] of [["Son", /tarihine kadar/], ["Açılış", /(['’](tan|ten|dan|den) itibaren|^Başlangıç|^Açılış)/]] as const)
  test(`programmes: the text of a window with only one date (${d})`, async ({ browser }) => {
    await own(browser, student, async (page, data) => {
      await programme(page, data, "Deneme Programı", { open: d === "Son" ? "" : day(12), close: d === "Son" ? day(12) : "", status: "", seen: 0 });
      await nav(page, "Programlar");
      const text = await panelOf(page).locator("section").first().locator("div").first().innerText();
      expect(text).toMatch(right);
    });
  });

for (const typed of ["30", ""])
  test(`autopilot: it can be switched off with ${typed ? "a valid unsaved number (control)" : "an emptied number field beside it"}`, async ({ browser }) => {
    await own(browser, nurse, async (page, data) => {
      const stored = () => {
        const db = new DatabaseSync(path.join(data, "vardiya.db"), { readOnly: true });
        const v = (db.prepare("SELECT value FROM settings WHERE key = 'autopilot.settings'").get() as any)?.value;
        db.close();
        return v ? JSON.parse(v).enabled : null;
      };
      await nav(page, "Ayarlar");
      const box = page.getByRole("checkbox", { name: /^Otomatik pilot/ });
      await box.click();
      await expect.poll(stored).toBe(true); // control: it is on
      await page.getByLabel("Tur başına puanlanacak ilan").fill(typed);
      await box.click();
      await page.waitForTimeout(800);
      const said = await page.locator(".text-risk").filter({ visible: true }).allInnerTexts();
      expect(stored(), "still running and spending; the screen says: " + said.join(" | ")).toBe(false);
    });
  });

for (const year of [0, -1])
  test(`programmes: dates saved ${year ? "with last year by mistake" : "for this season (control)"} can be deleted again`, async ({ browser }) => {
    await own(browser, student, async (page, data) => {
      const at = day(10); // open in ten days, or the same day a year before
      await programme(page, data, "Deneme Programı", { open: `${Number(at.slice(0, 4)) + year}${at.slice(4)}`, close: "", status: "", seen: 0 });
      await nav(page, "Programlar");
      await expect(panelOf(page)).toBeVisible();
      const text = (await panelOf(page).locator("section").first().locator("div").first().innerText()).trim();
      if (year) expect(text).toMatch(/tahmini/); // control: the wrong date still decides what is shown
      const group = panelOf(page).getByRole("group", { name: "Açılış" });
      await group.getByRole("combobox").last().selectOption("");
      const button = panelOf(page).getByRole("button", { name: /tarihini sil$/ });
      await expect(button, `shown: ${text}; the only button for it: ${await button.innerText()}`).toBeEnabled();
    });
  });

test("control: an analysis of the main profile that ends after a switch does not reach the variant", async ({ browser }) => {
  await own(browser, nurse, async (page, data) => {
    await connect(page);
    await open(page, "Profil");
    const before = yaml(data);
    await page.getByRole("button", { name: "Yeni varyant" }).click();
    await page.getByLabel(/^Varyant adı/).fill("yonetici");
    await page.getByRole("dialog").getByRole("button", { name: "Oluştur" }).click();
    await expect(page.getByText(/varyantı oluşturuldu/)).toBeVisible();
    cfg.delay = 2500;
    try {
      await page.getByRole("button", { name: "CV metninden içe aktar" }).click();
      const dlg = page.getByRole("dialog");
      await dlg.locator("textarea").fill("Hemşire, Deneme Hastanesi 2010-01 2012-01. Askerlik: Tamamlandı. Yoğun bakım hemşireliği ve hasta takibi deneyimi olan aday, dört.");
      await dlg.getByRole("button", { name: "Analiz et" }).click();
      await page.keyboard.press("Escape");
      await page.locator("select").filter({ hasText: "Ana profil" }).filter({ visible: true }).selectOption("main");
      await expect(page.getByText("Aktif profil: Ana profil")).toBeVisible();
      await page.waitForTimeout(3000);
      await page.getByRole("button", { name: "CV metninden içe aktar" }).click();
      await expect(dlg.locator("textarea")).toHaveValue("");
      await page.keyboard.press("Escape");
      // Unsaved edits lock the switch, and deleting the other variant leaves this one alone.
      await page.getByLabel("Telefon", { exact: true }).fill("+90 555 999 88 77");
      await expect(page.locator("select").filter({ hasText: "Ana profil" }).filter({ visible: true })).toBeDisabled();
      await page.getByRole("button", { name: "Geri al" }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Geri al" }).click();
      await expect(page.getByLabel("Telefon", { exact: true })).toHaveValue("+90 555 000 00 01");
      expect(yaml(data)).toBe(before);
    } finally {
      cfg.delay = 0;
    }
  });
});
