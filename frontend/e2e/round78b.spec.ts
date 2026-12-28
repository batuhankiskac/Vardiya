import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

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

// A next step a year ago or a year and a week ahead must not read like one of these days: on
// 28 December "3 Jan" of the year that ends stood in red as "Overdue", like next week's.
const near = new Date(Date.now() + 6 * 86400000);
const shifted = (years: number) => new Date(near.getFullYear() + years, near.getMonth(), Math.min(near.getDate(), 28));
const dayMonth = (d: Date) => `${d.getDate()} ${d.toLocaleDateString("en-GB", { month: "short" }).slice(0, 3)}`;
for (const c of [
  { name: "control: in six days", at: near, year: false, where: "Tracker" },
  { name: "the same day a year ago", at: shifted(-1), year: true, where: "Tracker" },
  { name: "the same day a year later", at: shifted(1), year: true, where: "Tracker" },
  { name: "the same day a year ago, on Today", at: shifted(-1), year: true, where: "Today" },
])
  test(`R78B the date of a next step names its year: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      const d = page.locator("[data-job-detail]");
      await d.getByLabel("Status").selectOption({ label: "Saved" });
      await d.getByLabel(/^Next step/).first().fill("Interview talk");
      await d.getByLabel("When: Year").selectOption(String(c.at.getFullYear()));
      await d.getByLabel("When: Month").selectOption({ index: c.at.getMonth() + 1 });
      await d.getByLabel("When: Day").selectOption(String(c.at.getDate()));
      await page.waitForTimeout(1500); // saves by itself
      await nav(page, c.where);
      if (c.where === "Tracker") await page.getByRole("button", { name: "Deadlines" }).or(page.getByRole("tab", { name: "Deadlines" })).click();
      const row = page.getByRole("button", { name: /Interview talk/ }).or(page.locator("li, tr").filter({ hasText: "Interview talk" })).filter({ visible: true }).first();
      await expect(row).toContainText(dayMonth(c.at));
      if (c.year) await expect(row).toContainText(String(c.at.getFullYear()));
    });
  });
