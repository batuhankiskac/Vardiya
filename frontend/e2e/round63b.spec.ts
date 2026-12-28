import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, open, startApp, test } from "./app";

// Round 63, reviewer B: "Maddeleri güçlendir".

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

/** A provider whose bullets come when the test lets them. */
let release: () => void = () => {};
let hold: Promise<void> = Promise.resolve();
let asked = 0;
let url = "";
let close = () => {};
test.beforeAll(async () => {
  const server = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", async () => {
      const body = JSON.parse(raw || "{}");
      const name = body.response_format?.json_schema?.name ?? "";
      let out: any = {};
      if (name === "strengthened_bullets") {
        asked++;
        await hold;
        const items = JSON.parse(/BULLETS\n(\[.*\])/s.exec(body.messages.at(-1).content)![1]);
        out = { bullets: items.map((b: any) => ({ id: b.id, text: "Güçlü madde: " + b.original, tech: [] })) };
      }
      res.writeHead(200, { "content-type": "application/json" });
      res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
    });
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(server.address() as any).port}/v1`;
  close = () => void server.close();
});
test.afterAll(() => close());

async function connect(page: Page) {
  await page.getByRole("complementary").first().getByRole("button", { name: /^Ayarlar/ }).click();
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
const yaml = (data: string) => readFileSync(path.join(data, "profile.yaml"), "utf8");
const weak = "Hasta kabulü yaptı.";
const mine = "Günde 30 hasta kabul etti.";

for (const late of [true, false])
  test(`strengthen: ${late ? "an answer that comes after the bullet was rewritten is not offered for it" : "control: an answer that came before is dropped on reopening"}`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, data) => {
      await connect(page);
      await open(page, "Profil");
      const raw = async (from: RegExp, to: string) => {
        await page.getByRole("navigation", { name: "Profil bölümleri" }).getByRole("button", { name: "Ham YAML" }).click();
        const box = page.getByLabel("profile.yaml");
        await expect(box).toHaveValue(/experience:/);
        const text = await box.inputValue();
        expect(text).toMatch(from);
        await box.fill(text.replace(from, to));
        await page.waitForTimeout(500);
        await page.getByRole("button", { name: "Kaydet", exact: true }).filter({ visible: true }).first().click();
        await expect.poll(() => yaml(data)).toContain(to.slice(7, -1));
        await page.waitForTimeout(500);
      };
      await raw(/text: .*/, `text: "${weak}"`);
      const start = page.getByRole("button", { name: "Maddeleri güçlendir" });
      await start.click();
      const dlg = page.getByRole("dialog");
      await dlg.locator("label").filter({ hasText: weak }).getByRole("checkbox").check();
      await dlg.getByRole("button", { name: /^Sorulara geç/ }).click();
      await dlg.locator("textarea").first().fill("Tek başıma");
      asked = 0;
      if (late) hold = new Promise((r) => (release = r));
      await dlg.getByRole("button", { name: /yaz/i }).last().click();
      if (late) await expect.poll(() => asked).toBe(1);
      else await expect(dlg.getByText(weak, { exact: true })).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(dlg).toHaveCount(0);
      await raw(new RegExp(`text: .*${weak}.*`), `text: "${mine}"`);
      expect(yaml(data)).toContain(mine); // control: the user's own rewrite is stored
      await start.click();
      await expect(dlg.getByText(mine)).toBeVisible(); // control: the list shows the new text
      release();
      hold = Promise.resolve();
      await page.waitForTimeout(1500);
      expect((await dlg.innerText()).includes(weak), "the dialog still works on the old text:\n" + (await dlg.innerText())).toBe(false);
    });
  });

// Texts the app ships with, not data of an employer or of the user.
for (const lang of ["en", "tr"])
  test(`sources: ${lang === "en" ? "the notes of the shipped sources are not Turkish in the English UI" : "control: the Turkish UI has Turkish notes"}`, async ({ browser }) => {
    await own(browser, ["-lang", lang], async (page) => {
      await open(page, lang === "en" ? "Sources" : "Kaynaklar");
      const rows = page.locator("tr").filter({ has: page.locator("div.truncate[title]") });
      await expect(rows.first()).toBeVisible();
      const notes = await rows.locator("div.truncate[title]").allInnerTexts();
      expect(notes.length).toBeGreaterThan(20); // control: the notes are shown
      const turkish = notes.filter((n) => /ilan|Doğrulama|Uzaktan/.test(n));
      if (lang === "tr") return expect(turkish.length).toBeGreaterThan(20);
      await expect(page.getByText("Individual company career boards")).toBeVisible(); // control: the group is translated
      expect(turkish.length + " of " + notes.length + " in Turkish, as: " + (turkish[3] ?? "")).toMatch(/^0 of/);
    });
  });
