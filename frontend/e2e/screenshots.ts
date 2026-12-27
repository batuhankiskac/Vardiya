// Writes the README screenshots (docs/screenshots) from the demo data:
//   npm run build && npm run e2e:build && npm run screenshots
import { chromium } from "@playwright/test";
import path from "node:path";
import { open, startApp } from "./app.ts";

const out = path.resolve(import.meta.dirname, "../../docs/screenshots");
const app = await startApp(["-lang", "tr"]);
const browser = await chromium.launch({ executablePath: process.env.PW_CHROMIUM });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2, locale: "tr-TR", timezoneId: "Europe/Istanbul" });
  const shot = async (name: string) => {
    await page.mouse.move(0, 0);
    await page.waitForTimeout(700); // bars fill once, toasts are gone by then
    await page.screenshot({ path: path.join(out, name + ".png") });
  };
  await page.goto(app.url);
  await page.getByText("yaklaşık uygun yeni ilan").waitFor();
  await shot("today");
  await open(page, "Gelen Kutusu");
  await page.getByRole("button", { name: "Eşleştir", exact: true }).click();
  await page.getByRole("button", { name: "Onayla" }).click();
  await page.getByText(/Bunlar yaklaşık uygunluk/).first().waitFor();
  await page.getByRole("option", { name: /Örnek Körfez Hastanesi/ }).click();
  await page.waitForTimeout(5000);
  await shot("inbox");
  await page.getByRole("button", { name: "Başvuru hazırla" }).first().click();
  await page.getByRole("button", { name: "Yapay zekâsız hazırla" }).click();
  await page.getByText(/12 yataklı/).first().waitFor();
  await page.waitForTimeout(3000);
  await shot("application");
} finally {
  await browser.close();
  await app.stop();
}
