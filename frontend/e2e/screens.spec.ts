import { expect, open, startApp, test } from "./app";

const screens = { tr: ["Gelen Kutusu", "Başvurular", "Takip", "İçgörüler", "Profil", "Kaynaklar", "Ayarlar", "Bugün"], en: ["Inbox", "Applications", "Tracker", "Insights", "Profile", "Sources", "Settings", "Today"] };

for (const [lang, names] of Object.entries(screens)) {
  test.describe(lang, () => {
    test.use({ seed: ["-lang", lang] });
    test("every screen opens", async ({ page }) => {
      for (const name of names) await open(page, name);
    });
  });
}

test("the inbox searches, filters and remembers what is saved", async ({ page }) => {
  await open(page, "Gelen Kutusu");
  const rows = page.getByRole("listbox", { name: "İlanlar" }).getByRole("option");
  await expect(rows.first()).toBeVisible();
  await page.getByPlaceholder(/ara/i).first().fill("sorumlu");
  await expect(rows).toHaveCount(1);
  await rows.first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Sorumlu Hemşire" })).toBeVisible();
  await page.keyboard.press("s");
  await expect(rows.first().getByLabel("Kaydedildi")).toBeVisible();
});

test("the browser extension link is off at first", async ({ page }) => {
  await open(page, "Ayarlar");
  await expect(page.getByLabel(/Eklentiden ilan almaya izin ver/)).not.toBeChecked();
});

test("a new user meets the setup wizard", async ({ browser }) => {
  const app = await startApp(["empty"]);
  try {
    const page = await browser.newPage();
    await page.goto(app.url);
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.close();
  } finally {
    await app.stop();
  }
});
