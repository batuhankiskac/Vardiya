// Tracker and Applications must agree on whether the user has applied.
import type { Page } from "@playwright/test";
import { expect, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

test.use({ seed: ["-lang", "en"], viewport: { width: 1280, height: 800 } });
let ai: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (ai = await provider()));
test.afterAll(() => ai.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));

const main = (page: Page) => page.locator("main");
const row = (page: Page) => main(page).getByRole("listitem").filter({ hasText: "Örnek Körfez" }).filter({ visible: true });
const card = (page: Page) => main(page).locator("[data-job-id]").filter({ hasText: "Örnek Körfez" }).filter({ visible: true });

test("a job marked as applied in the tracker is no draft in the applications list", async ({ page }) => {
  await connect(page, ai.url);
  await pkg(page);
  await main(page).getByTitle("Back to the application list").click();
  await expect(row(page)).toContainText("Draft"); // control: not applied yet
  await nav(page, "Tracker");
  await card(page).click();
  await page.locator("aside select").filter({ has: page.locator("option[value=rejected]") }).filter({ visible: true }).selectOption("applied");
  await expect(page.locator("aside li").filter({ hasText: "Applied" }).filter({ visible: true })).toHaveCount(1); // control: stored, it is in the history
  await nav(page, "Applications");
  await expect(row(page)).toBeVisible(); // control
  await expect(row(page)).not.toContainText("Draft", { timeout: 2000 });
  // The buttons of the package follow the badge.
  await row(page).getByRole("button").first().click();
  const undo = main(page).getByRole("button", { name: "Undo" }).filter({ visible: true });
  const done = main(page).getByTitle(/^Mark this after you have applied/).filter({ visible: true });
  await expect(undo).toBeVisible();
  await expect(done).toHaveCount(0);
  await undo.click();
  await expect(done).toBeVisible();
});
