import type { Browser, Locator, Page } from "@playwright/test";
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

/** The CV step of the wizard with the form of a new provider filled in. */
async function cvStep(page: Page): Promise<{ w: Locator; form: Locator }> {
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
  return { w, form };
}

// A failed test stays on screen while the key is corrected, and "Continue" then drops
// the corrected key without a word.
for (const failed of [false, true])
  test(`wizard: ${failed ? "key corrected after a failed test" : "control: key typed, no test"}, then Continue`, async ({ browser }) => {
    await own(browser, async (page) => {
      const { w, form } = await cvStep(page);
      if (failed) {
        cfg.fail = 401;
        await form.getByRole("button", { name: "Test connection" }).click();
        await expect(form.locator(".text-danger").first()).toBeVisible();
        cfg.fail = 0;
        await form.getByLabel(/API key/).first().fill("the-right-key-1");
      }
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await page.waitForTimeout(700);
      if (await form.count()) return; // asked to save first: fine too
      await w.getByRole("button", { name: /close|exit/i }).first().click();
      await nav(page, "Settings");
      const row = page.locator("section").filter({ has: page.getByRole("heading", { name: "Providers", exact: true }) }).getByRole("button", { name: /^Mine/ });
      await expect(row, "the corrected key is gone").toHaveCount(1);
    });
  });

// "Continue" stores the typed provider and used to read a pasted CV. With both in one go
// the provider is stored and the CV is passed over.
for (const saved of [true, false])
  test(`wizard: ${saved ? "control: provider saved first" : "provider typed"}, CV pasted, then Continue`, async ({ browser }) => {
    await own(browser, async (page) => {
      const { w, form } = await cvStep(page);
      if (saved) {
        await form.getByRole("button", { name: "Save", exact: true }).click();
        await expect(w.getByText("Mine", { exact: true })).toBeVisible();
      }
      if (!(await w.locator("textarea").count())) await w.getByRole("button", { name: /paste/i }).click();
      await w.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\nBerlin. " + "Yoğun bakımda hasta takibi yaptım. ".repeat(12));
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await page.waitForTimeout(1500);
      expect(cfg.calls, "the pasted CV was not read").toContain("cv_import");
    });
  });
