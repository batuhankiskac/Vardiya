import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";

test.describe.configure({ mode: "default" });
test.setTimeout(90_000);
async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
async function prefs(page: Page) {
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  await w.getByRole("button", { name: "Skip this step" }).click();
  return w;
}
const cases: [string, boolean][] = [
  ["changed", true],
  ["changed, one step back", true],
  ["typed without Enter", true],
  ["saved, then back", false],
  ["ticked and unticked", true],
  ["skipped", false],
];
for (const [what, asks] of cases)
  test(`R87A-W close question: ${what}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const w = await prefs(page);
      const roles = w.locator("section").filter({ has: page.getByRole("heading", { level: 3 }) }).nth(1).locator("input").first();
      const box = w.getByRole("checkbox").first();
      await expect(roles).toBeVisible();
      if (what.startsWith("ticked")) {
        await box.click({ force: true });
        await box.click({ force: true });
      } else {
        await roles.fill("Ward Manager");
        if (!what.startsWith("typed")) await roles.press("Enter");
      }
      if (what.includes("step back")) await w.getByRole("button", { name: "Back", exact: true }).click();
      if (what === "skipped") await w.getByRole("button", { name: "Skip this step" }).click();
      if (what.startsWith("saved")) {
        await w.getByRole("button", { name: "Continue", exact: true }).click();
        await expect(roles).toBeHidden();
        await w.getByRole("button", { name: "Back", exact: true }).click();
        await expect(roles).toBeVisible();
      }
      await w.getByRole("button", { name: "Close the wizard" }).click();
      const asked = await page.getByRole("alertdialog").waitFor({ timeout: 1500 }).then(() => true, () => false);
      expect(asked).toBe(asks);
      if (asked) {
        await page.keyboard.press("Escape");
        await expect(page.getByRole("alertdialog")).toBeHidden();
        await expect(w).toBeVisible();
      } else await expect(w).toBeHidden();
    });
  });
