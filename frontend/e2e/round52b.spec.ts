// Inbox: a double click on Hide, a corrected city, the filter ticks and names, the count.
import type { Page } from "@playwright/test";
import { expect, startApp, test } from "./app";

test.use({ viewport: { width: 1440, height: 1000 } });

/** Every test changes jobs, so each has its own app. */
const inbox = (name: string, body: (page: Page) => Promise<void>) =>
  test(name, async ({ browser }) => {
    const app = await startApp(["-lang", "en"]);
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
    try {
      const page = await ctx.newPage();
      await page.goto(app.url);
      await page.getByRole("complementary").first().getByRole("button", { name: /^Inbox/ }).click();
      await expect(rows(page).first()).toBeVisible();
      await page.getByRole("button", { name: "All", exact: true }).click(); // not only "Fits me"
      await expect(rows(page)).toHaveCount(13); // control: the demo jobs
      await body(page);
    } finally {
      await ctx.close();
      await app.stop();
    }
  });
const rows = (page: Page) => page.getByRole("listbox").getByRole("option");
const detail = (page: Page) => page.locator("[data-job-detail]");
const box = (page: Page, name: RegExp) => page.locator("main label").filter({ hasText: name }).filter({ visible: true });
/** The count above the list. */
const count = async (page: Page) => Number(/(\d+)\s*jobs?\b/.exec(await page.locator("main").innerText())?.[1]);

inbox("1 a double click on Hide hides one job", async (page) => {
  await rows(page).nth(1).click();
  const hide = detail(page).getByRole("button", { name: "Hide", exact: true });
  await hide.click();
  await expect(rows(page)).toHaveCount(12); // control: one click, one job
  await rows(page).filter({ hasText: "Fizyoterapist" }).click();
  await expect(detail(page).getByRole("heading", { level: 1 })).toHaveText("Fizyoterapist");
  const b = (await hide.boundingBox())!;
  await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
  await page.mouse.down({ clickCount: 1 });
  await page.mouse.up({ clickCount: 1 });
  await page.waitForTimeout(150); // a usual double click
  await page.mouse.down({ clickCount: 2 });
  await page.mouse.up({ clickCount: 2 });
  await page.waitForTimeout(800);
  await expect(rows(page)).toHaveCount(11);
});

inbox("2 a corrected city is shown", async (page) => {
  await rows(page).filter({ hasText: "Fizyoterapist" }).click();
  await expect(detail(page).getByRole("heading", { level: 1 })).toHaveText("Fizyoterapist");
  const place = detail(page).locator("h1 + div");
  await expect(place).toHaveText("Ankara"); // control: the posting's own
  await detail(page).getByRole("button", { name: "Edit", exact: true }).click();
  const city = detail(page).getByRole("group", { name: "City" }).locator("input");
  await city.fill("Bursa");
  await city.press("Enter");
  await expect(box(page, /^Bursa/)).toHaveText(/2$/); // control: stored, the filter counts it
  await expect.soft(place).toContainText("Bursa", { timeout: 1500 });
  await expect.soft(rows(page).filter({ hasText: "Fizyoterapist" })).toContainText("Bursa", { timeout: 1500 });
});

inbox("3 no role ticked means no role filter", async (page) => {
  await box(page, /^Healthcare/).click();
  await expect(rows(page)).not.toHaveCount(13); // control: a tick narrows the list
  await box(page, /^Healthcare/).click();
  await expect(rows(page)).toHaveCount(13); // control: without the tick everything is back
  await page.getByRole("button", { name: "Fits me", exact: true }).click();
  const role = box(page, /^Healthcare/);
  await expect(role.locator("input")).toBeChecked(); // control: the preset ticks the role
  await expect(rows(page)).not.toHaveCount(13); // the list of the preset has arrived
  const fit = await rows(page).count();
  expect(fit).toBeGreaterThan(0);
  await role.click();
  const other = box(page, /^Other/).first();
  await expect(other.locator("input")).toBeChecked(); // control
  await other.click();
  await page.waitForTimeout(500);
  await expect(page.locator("main section").filter({ has: page.getByRole("heading", { name: "Field", exact: true }) }).locator("input:checked")).toHaveCount(0); // control: nothing is ticked
  expect(await rows(page).count()).toBeGreaterThanOrEqual(fit);
});

inbox("4 a ticked company keeps its name", async (page) => {
  const company = box(page, /^Örnek Denge Merkezi/);
  const more = page.getByRole("button", { name: /^Show all/ });
  while (await more.count()) await more.first().click();
  await company.click();
  await expect(rows(page)).toHaveCount(1); // control
  await expect(company.locator("input")).toBeChecked(); // control: named while it has jobs
  await box(page, /^Internship/).click(); // this company has none
  await expect(rows(page)).toHaveCount(0); // control
  await expect(page.locator("main label:visible").filter({ hasText: "ornekdengemerkezi" })).toHaveCount(0, { timeout: 1000 });
  await expect(company).toHaveCount(1);
});

inbox("5 a hidden job is counted off once", async (page) => {
  await rows(page).nth(2).click();
  await page.locator("body").press("h");
  await expect(rows(page)).toHaveCount(12);
  await expect.poll(() => count(page)).toBe(12); // control
  await page.waitForTimeout(400);
  await page.route("**/wails/**", async (r) => {
    if ((r.request().postData() ?? "").includes("hidden")) await new Promise((f) => setTimeout(f, 700)); // a fetch is writing
    await r.fallback();
  });
  await page.keyboard.press("h");
  await page.waitForTimeout(200);
  await page.keyboard.press("h");
  await expect(rows(page)).toHaveCount(11);
  await page.waitForTimeout(1200);
  expect(await count(page)).toBe(await rows(page).count());
});

inbox("6 a tick set back does not change the view", async (page) => {
  await box(page, /^Full.time/).click();
  await box(page, /^Internship/).click();
  await page.getByRole("button", { name: "Save view", exact: true }).click();
  await page.getByRole("dialog").locator("input").fill("Mine");
  await page.getByRole("dialog").locator("input").press("Enter");
  const update = page.getByRole("button", { name: "Update", exact: true });
  await expect(page.getByRole("button", { name: "Mine" })).toBeVisible();
  await expect(update).toHaveCount(0); // control
  await box(page, /^Full.time/).click();
  await expect(update).toHaveCount(1); // control: now it differs
  await box(page, /^Full.time/).click();
  await expect(update).toHaveCount(0, { timeout: 1500 });
});
