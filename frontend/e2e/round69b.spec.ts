import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";

test.setTimeout(90_000);

async function own(browser: Browser, lang: "tr" | "en", timezoneId: string, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", lang]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: lang === "tr" ? "tr-TR" : "en-GB", timezoneId });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
const nav = (page: Page, s: string) => page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();
const job = async (page: Page) => {
  await page.getByRole("option", { name: /Örnek Körfez/ }).click();
  return page.locator("[data-job-detail]");
};

// Without a provider the message names the task by its internal id ("bulk", "quality"),
// which no screen shows: Settings call them "Toplu işler" and "Kaliteli işler".
for (const c of [
  { lang: "tr", what: "extract", id: "bulk", said: /sağlayıcı seçilmemiş/ },
  { lang: "tr", what: "import", id: "quality", said: /sağlayıcı seçilmemiş/ },
  { lang: "en", what: "extract", id: "bulk", said: /no provider chosen/ },
] as const)
  test(`R69B no provider, ${c.lang}, ${c.what}: the message uses the words of the Settings screen`, async ({ browser }) => {
    const tr = c.lang === "tr";
    await own(browser, c.lang, "Europe/Istanbul", async (page) => {
      if (c.what === "extract") {
        await nav(page, tr ? "Gelen Kutusu" : "Inbox");
        await (await job(page)).getByRole("button", { name: tr ? "Ayrıştır" : /^(Extract|Parse|Analy[sz]e|Read)/ }).first().click();
      } else {
        await nav(page, "Profil");
        await page.getByRole("button", { name: "CV metninden içe aktar" }).click();
        const d = page.getByRole("dialog");
        await d.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\n" + "Servis ".repeat(60));
        await d.getByRole("button", { name: /Analiz|Çözümle|İncele/i }).first().click();
      }
      const msg = page.getByText(c.said).filter({ visible: true }).first();
      await expect(msg).toBeVisible(); // control: it is told
      const text = await msg.innerText();
      if (c.what === "import") await expect(page.getByRole("dialog").locator("textarea")).toHaveValue(/Deneme Hastanesi/); // control: the text is kept
      await page.keyboard.press("Escape");
      await nav(page, tr ? "Ayarlar" : "Settings");
      if (tr) await expect(page.getByText(c.id === "bulk" ? "Toplu işler" : "Kaliteli işler", { exact: true }).filter({ visible: true })).toBeVisible(); // control
      expect(text).not.toContain(`"${c.id}"`);
    });
  });

// The day of publication a board gives without a time is stored as 00:00 UTC. West of
// Greenwich the screen shows the day before (the same was fixed for deadlines, TR-6).
for (const c of [
  { tz: "America/New_York", at: "2026-12-10T00:00:00Z", day: "10 Dec 2026", name: "New York, a day without a time" },
  { tz: "Europe/Istanbul", at: "2026-12-10T00:00:00Z", day: "10 Dec 2026", name: "control: Istanbul" },
  { tz: "America/New_York", at: "2026-12-10T15:30:00Z", day: "10 Dec 2026", name: "control: New York, with a time" },
])
  test(`R69B posted on: ${c.name}`, async ({ browser }) => {
    await own(browser, "en", c.tz, async (page, data) => {
      const db = new DatabaseSync(path.join(data, "vardiya.db"));
      db.prepare("UPDATE jobs SET posted_at = ?").run(c.at);
      db.close();
      await page.reload();
      await nav(page, "Inbox");
      await expect((await job(page)).getByText(/\d+ Dec 2026/).first()).toContainText(c.day);
    });
  });
