import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(7000);
  try {
    await page.goto(app.url);
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}
const SET_USER_STATE = "3845829865"; // JobService.SetUserState

// A job is starred in the list of all; while that is stored the user opens the saved ones.
for (const slow of [0, 1500])
  test(`R86A-row ${slow ? "the state takes 1.5 s" : "control: stored at once"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "All", exact: true }).first().click();
      const state = page.locator("select:visible").filter({ has: page.locator("option[value=saved]") }).filter({ hasNot: page.locator("option[value=rejected]") }).first();
      await page.waitForTimeout(500);
      const id = await page.locator("[role=option][aria-selected=true]").getAttribute("id");
      await page.route("**/wails/**", async (r) => {
        if (slow && (r.request().postData() ?? "").includes(SET_USER_STATE)) await new Promise((f) => setTimeout(f, slow));
        await r.continue().catch(() => {});
      });
      await page.locator("body").press("s");
      await page.waitForTimeout(slow ? 200 : 600);
      await state.selectOption("saved");
      await page.waitForTimeout(3500);
      await expect(page.locator("#" + id), "the job is a saved one").toHaveCount(1);
    });
  });
