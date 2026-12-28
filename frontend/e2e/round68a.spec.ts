import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(150_000);

// Round 68, reviewer A.
async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}

const exportCalendar = "2149953326"; // TrackerService.ExportCalendar in the bindings
const comeBack = (page: Page) => page.evaluate(() => void window.dispatchEvent(new Event("focus")));

// The native "Save" dialog takes the focus from the window. When it closes the window has
// it again, and the file is written: that fails here.
for (const dialog of [false, true])
  test(`R68A a calendar that could not be saved is told${dialog ? ", the window comes back from the save dialog" : " (control: no focus change)"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Tracker");
      await page.waitForTimeout(500);
      await page.route("**/wails/**", async (r) => {
        if (!(r.request().postData() ?? "").includes(exportCalendar)) return r.continue();
        if (dialog) await comeBack(page);
        await r.fulfill({ status: 422, contentType: "text/plain", body: "no space left on device" });
      });
      await page.getByRole("button", { name: /calendar/i }).filter({ visible: true }).first().click();
      const told = page.locator("main, body").getByText(/no space left on device/).filter({ visible: true }).first();
      if (!dialog) await expect(told).toBeVisible();
      await page.waitForTimeout(1500);
      await expect(told).toBeVisible({ timeout: 1000 });
    });
  });

// The save of a moved card takes a second (a fetch is writing); the window comes back meanwhile.
for (const back of [false, true])
  test(`R68A a moved card stays where it was put${back ? ", the window comes back during the save" : " (control)"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Tracker");
      const card = page.locator("main [data-job-id]").first();
      await expect(card).toBeVisible();
      await page.waitForTimeout(500);
      const id = await card.getAttribute("data-job-id");
      const lane = () => page.evaluate((i) => {
        const l = document.querySelector(`main [data-job-id="${i}"]`)?.closest<HTMLElement>("div.border-r");
        return [...(l?.parentElement?.children ?? [])].indexOf(l as Element);
      }, id);
      const from = await lane();
      expect(from).toBeGreaterThanOrEqual(0);
      await page.route("**/wails/**", async (r) => {
        if ((r.request().postData() ?? "").includes("applied")) await new Promise((f) => setTimeout(f, 1500));
        await r.continue().catch(() => {});
      });
      await page.evaluate((i) => {
        const c = document.querySelector(`main [data-job-id="${i}"]`)!;
        const lanes = c.closest<HTMLElement>("div.border-r")!.parentElement!.children;
        const dataTransfer = new DataTransfer();
        c.dispatchEvent(new DragEvent("dragstart", { bubbles: true, dataTransfer }));
        lanes[2].dispatchEvent(new DragEvent("drop", { bubbles: true, cancelable: true, dataTransfer }));
      }, id);
      await expect.poll(lane).toBe(2); // control: at once
      if (back) await comeBack(page);
      await page.waitForTimeout(700);
      const during = await lane();
      await page.waitForTimeout(2000);
      expect(await lane()).toBe(2); // control: in the end
      expect(during).toBe(2);
    });
  });
