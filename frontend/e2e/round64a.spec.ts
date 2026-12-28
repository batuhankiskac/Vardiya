import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, nav, provider } from "./provider";

async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}
let srv: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (srv = await provider()));
test.afterAll(() => srv.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));

// A local provider has no key. Tested and then renamed, "Continue" drops it without a word:
// the result belongs to the old values, and only a typed key counts as "typed".
for (const renamed of [false, true])
  test(`wizard: local provider tested${renamed ? ", then renamed" : " (control)"}, then Continue`, async ({ browser }) => {
    await own(browser, async (page) => {
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
      await page.keyboard.press("Control+k");
      await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
      await page.keyboard.press("Enter");
      const w = page.getByRole("dialog", { name: "Vardiya setup" });
      await w.getByRole("button", { name: "Start" }).click();
      await w.locator("select").filter({ hasText: "Choose a provider type" }).selectOption("ollama");
      const form = w.locator("div.rounded-lg").filter({ hasText: "Base URL" });
      await form.getByLabel(/^Name/).fill("Mine");
      await form.getByLabel(/^Model/).fill("good-model");
      await form.getByLabel(/Base URL/).fill(srv.url);
      await form.getByRole("button", { name: "Test connection" }).click();
      await expect(form.locator(".text-success").first()).toBeVisible();
      if (renamed) await form.getByLabel(/^Name/).fill("Mine at home");
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await page.waitForTimeout(700);
      if (await form.count()) return; // asked to save first: fine too
      await w.getByRole("button", { name: /close|exit/i }).first().click();
      await nav(page, "Settings");
      const row = page.locator("section").filter({ has: page.getByRole("heading", { name: "Providers", exact: true }) }).getByRole("button", { name: /^Mine/ });
      await expect(row, "the tested provider is gone").toHaveCount(1);
    });
  });
