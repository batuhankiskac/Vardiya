import { chromium, expect, test } from "@playwright/test";
import { request } from "node:http";
import { startApp } from "./app";

// The receiver listens on the port of the extension while it is switched on.
function clip(token: string, url: string, title: string): Promise<{ created: boolean; title: string }> {
  const html = `<title>${title}</title><main><h1>${title}</h1><p>${"Hastanemize gece vardiyasında çalışacak hemşire arıyoruz. ".repeat(6)}</p></main>`;
  return new Promise((ok, fail) => {
    const req = request(
      { host: "127.0.0.1", port: 47821, path: "/clip", method: "POST", headers: { Origin: "chrome-extension://test", "Content-Type": "application/json", "X-Vardiya-Token": token } },
      (res) => {
        let b = "";
        res.on("data", (d) => (b += d));
        res.on("end", () => (res.statusCode === 200 ? ok(JSON.parse(b)) : fail(new Error(res.statusCode + " " + b))));
      },
    );
    req.once("error", fail);
    req.end(JSON.stringify({ url, html }));
  });
}

test("the app does not say 'added' for a posting that was already there", async () => {
  const app = await startApp(["-lang", "tr"]);
  const browser = await chromium.launch({ executablePath: process.env.PW_CHROMIUM });
  try {
    const page = await browser.newPage();
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "clipboard", { value: { writeText: async (s: string) => void ((window as any).copied = s) } });
    });
    await page.goto(app.url);
    await page.getByRole("complementary").first().getByRole("button", { name: /^Ayarlar/ }).click();
    const box = page.locator("main").getByRole("checkbox", { name: /eklenti/i });
    await box.click();
    await page.getByRole("button", { name: "Eklenti anahtarını kopyala" }).click();
    await expect.poll(() => page.evaluate(() => (window as any).copied ?? "")).toMatch(/^[0-9a-f]{32}$/);
    const token = await page.evaluate(() => (window as any).copied as string);

    // Control: a new posting is announced as added.
    const added = page.getByText("Tarayıcıdan eklendi: Gece Hemşiresi");
    const first = await clip(token, "https://kariyer.ornek.com/ilan/1", "Gece Hemşiresi");
    expect(first.created).toBe(true);
    await expect(added).toBeVisible();
    await expect(added).toHaveCount(0, { timeout: 15_000 });

    const again = await clip(token, "https://kariyer.ornek.com/ilan/1", "Gece Hemşiresi");
    expect(again.created).toBe(false); // the extension itself says "already in the pool"
    // Some word about it arrives, but not that it was added.
    const word = page.getByText(/Gece Hemşiresi/).first();
    await expect(word).toBeVisible();
    await expect(added, "announced as added a second time").toHaveCount(0, { timeout: 1 });
  } finally {
    await browser.close();
    await app.stop();
  }
});
