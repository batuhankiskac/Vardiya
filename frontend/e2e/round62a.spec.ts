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
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0 }));

// "Test connection" used to store and route the provider in the wizard. Now the form
// says that it works, "Continue" goes on, and nothing is connected, without a word.
for (const button of ["Save", "Test connection"])
  test(`wizard: ${button}, then Continue`, async ({ browser }) => {
    await own(browser, async (page) => {
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
      await page.keyboard.press("Control+k");
      await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
      await page.keyboard.press("Enter");
      const w = page.getByRole("dialog", { name: "Vardiya setup" });
      await w.getByRole("button", { name: "Start" }).click();
      await w.locator("select").filter({ hasText: "Choose a provider type" }).selectOption("openrouter");
      const form = w.locator("div.rounded-lg").filter({ hasText: "Base URL" });
      await form.getByLabel(/^Name/).fill("Mine");
      await form.getByLabel(/^Model/).fill("good-model");
      await form.getByLabel(/Base URL/).fill(srv.url);
      await form.getByLabel(/API key/).first().fill("a-key-123456");
      await form.getByRole("button", { name: button, exact: true }).click();
      if (button === "Save") await expect(w.getByText("Mine", { exact: true })).toBeVisible();
      else await expect(form.locator(".text-success")).toBeVisible();
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await page.waitForTimeout(700);
      const stayed = await form.count(); // asked to save first: fine too
      if (stayed) return;
      await w.getByRole("button", { name: /close|exit/i }).first().click();
      await nav(page, "Settings");
      const row = page.locator("section").filter({ has: page.getByRole("heading", { name: "Providers", exact: true }) }).getByRole("button", { name: /^Mine/ });
      await expect(row, "the provider that was tested and works is gone").toHaveCount(1);
    });
  });
