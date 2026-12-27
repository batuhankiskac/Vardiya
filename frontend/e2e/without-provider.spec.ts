import { expect, open, test } from "./app";

// What a user who never connects an AI provider can do.

test("Today suggests jobs by their approximate fit", async ({ page }) => {
  await expect(page.getByRole("heading", { level: 1, name: "Bugün" })).toBeVisible();
  await expect(page.getByText("yaklaşık uygun yeni ilan")).toBeVisible();
  const best = page.getByRole("button", { name: /^Yoğun Bakım Hemşiresi/ });
  await expect(best).toContainText("HBYS");
  await expect(page.getByText("Muhasebe Uzmanı")).toHaveCount(0);
  // No paid scoring is offered without a provider.
  await expect(page.getByRole("button", { name: "En iyi adayları puanla" })).toHaveCount(0);
});

test("matching ends with approximate scores, not with an error", async ({ page }) => {
  await open(page, "Gelen Kutusu");
  await page.getByRole("button", { name: "Eşleştir", exact: true }).click();
  await expect(page.getByText(/yaklaşık uygunluğu bu bilgisayarda/)).toBeVisible();
  await page.getByRole("button", { name: "Onayla" }).click();
  await expect(page.getByText(/Bunlar yaklaşık uygunluk/).first()).toBeVisible();
  await expect(page.getByText(/sağlayıcı seçilmemiş/)).toHaveCount(0);
  const row = page.getByRole("option", { name: /Örnek Körfez Hastanesi/ });
  await expect(row).toContainText(/~\d\d/);
  await row.click();
  await expect(page.getByText("İlanda geçen becerilerin:")).toBeVisible();
});

test("a CV is prepared from the profile's own bullets", async ({ page }) => {
  await page.getByRole("button", { name: "Başvuru hazırla" }).first().click();
  await expect(page.getByText(/Yapay zekâ olmadan da CV hazırlayabilirsin/)).toBeVisible();
  await page.getByRole("button", { name: "Yapay zekâsız hazırla" }).click();
  await expect(page.getByText(/Bu CV yapay zekâ olmadan hazırlandı/)).toBeVisible();
  await expect(page.getByText(/12 yataklı dahiliye yoğun bakım/).first()).toBeVisible();
});
