// One test per bug found in the running app; round 41 of .bughunt/ledger.md.
import { expect, open, test } from "./app";

test.use({ viewport: { width: 960, height: 600 } });

const prepare = async (page: import("@playwright/test").Page) => {
  await page.getByRole("button", { name: "Başvuru hazırla" }).first().click();
  const local = page.getByRole("button", { name: "Yapay zekâsız hazırla" });
  const tab = page.getByRole("tab", { name: "Ön yazı" });
  await expect(local.or(tab).first()).toBeVisible();
  if (await local.isVisible()) await local.click();
  await expect(tab).toBeVisible();
};

// These two first: the others prepare jobs, which then leave "Bugün".
test("an approximate score stays when the job is opened", async ({ page }) => {
  await page.getByRole("button", { name: /^Hemşire \(Cerrahi/ }).click();
  await expect(page.getByRole("button", { name: "Puanla", exact: true }).first()).toBeVisible();
  await expect(page.locator("[data-job-detail]").getByText(/~\d\d/)).toBeVisible({ timeout: 3000 });
});

test("the deadline on Today is not cut off", async ({ page }) => {
  const d = page.getByRole("button", { name: /^Yoğun Bakım Hemşiresi/ }).getByText(/Son tarih/);
  await expect(d).toBeVisible();
  const cut = await d.evaluate((el) => el.getBoundingClientRect().right - el.parentElement!.getBoundingClientRect().right);
  expect(cut).toBeLessThanOrEqual(0);
});

test("a wrong typst path says why", async ({ page }) => {
  await open(page, "Ayarlar");
  await page.getByPlaceholder(/typst/i).fill("/yanlis/yol/typst");
  await page.getByPlaceholder(/typst/i).locator("xpath=following::button[1]").click();
  await page.waitForTimeout(800);
  await expect(page.getByText("/yanlis/yol/typst").first()).toBeVisible({ timeout: 3000 });
});

test("a package without typst offers the install button", async ({ page }) => {
  await prepare(page);
  await page.getByRole("button", { name: "PDF'i kaydet" }).click();
  await expect(page.getByRole("button", { name: /PDF aracını kur/ })).toBeVisible({ timeout: 3000 });
});

test("without a provider the letter button does not end in a routing error", async ({ page }) => {
  await prepare(page);
  await page.getByRole("tab", { name: "Ön yazı" }).click();
  await expect(page.getByRole("button", { name: "Ön yazı oluştur" })).toBeDisabled();
});

test.describe("first run", () => {
  test.use({ seed: ["empty"] });
  test("pasted CV text survives Back", async ({ page }) => {
    const dlg = page.getByRole("dialog");
    await dlg.getByRole("button", { name: /Başla/ }).click();
    await dlg.getByRole("button", { name: /yapıştır/i }).click();
    await dlg.locator("textarea").fill("Ayşe Örnek, hemşire.");
    await dlg.getByRole("button", { name: "Geri" }).click();
    await dlg.getByRole("button", { name: /Başla/ }).click();
    await expect(dlg.locator("textarea")).toHaveValue("Ayşe Örnek, hemşire.", { timeout: 3000 });
  });
});
