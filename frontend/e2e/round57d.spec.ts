import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, open, startApp, test } from "./app";

// Neighbours of the fixes of round 57.

test("a pause behind a space keeps the space, and later words are stored too", async ({ browser }) => {
  const app = await startApp(["-lang", "tr"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  try {
    await page.goto(app.url);
    await open(page, "Gelen Kutusu");
    await page.getByRole("option", { name: /Yoğun Bakım Hemşiresi/ }).first().click();
    const note = page.locator("[data-job-detail]").getByPlaceholder("Serbest notlar");
    await note.click();
    await page.keyboard.type("Pazartesi ");
    await page.waitForTimeout(1500); // saved meanwhile
    await page.keyboard.type("arayacaklar ");
    await page.waitForTimeout(1500);
    await expect(note).toHaveValue("Pazartesi arayacaklar ");
    await expect(note).toBeFocused();
    await page.reload();
    await open(page, "Gelen Kutusu");
    await page.getByRole("option", { name: /Yoğun Bakım Hemşiresi/ }).first().click();
    await expect(note).toHaveValue(/^Pazartesi arayacaklar ?$/);
  } finally {
    await page.close();
    await app.stop();
  }
});

test("saving the profile twice asks nothing when only the form changed it", async ({ browser }) => {
  const app = await startApp(["-lang", "tr"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  try {
    await page.goto(app.url);
    await open(page, "Profil");
    for (const n of ["11", "22", "33"]) {
      await page.getByLabel("Telefon", { exact: true }).fill(`+90 555 000 00 ${n}`);
      await page.getByRole("button", { name: "Kaydet", exact: true }).filter({ visible: true }).click();
      await expect.poll(() => readFileSync(path.join(app.data, "profile.yaml"), "utf8")).toContain(`+90 555 000 00 ${n}`);
      await expect(page.getByRole("alertdialog")).toHaveCount(0);
    }
  } finally {
    await page.close();
    await app.stop();
  }
});
