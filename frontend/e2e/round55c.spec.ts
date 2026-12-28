// file: frontend/e2e/round55c.spec.ts
// Settings → Data tells when the last automatic backup was made.
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.use({ viewport: { width: 1280, height: 800 } });

const row = (page: Page) => page.getByText(/Last automatic backup:/).filter({ visible: true });

test("the last automatic backup is shown once it was made", async ({ browser }) => {
  test.setTimeout(90_000);
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage();
  try {
    await page.goto(app.url);
    await nav(page, "Settings");
    await expect(row(page)).toContainText("none yet"); // control: no backup so far
    await page.getByRole("combobox", { name: "Automatic backup" }).selectOption("24");
    await expect(page.getByText("Automatic backup set to daily.")).toBeVisible(); // control: stored
    await nav(page, "Inbox");
    const dir = path.join(app.data, "backups");
    const made = () => (existsSync(dir) ? readdirSync(dir).filter((f) => /^auto-.*\.zip$/.test(f)).length : 0);
    await expect.poll(made, { timeout: 30_000 }).toBe(1); // control: the app made it, 10 s after its start
    await page.waitForTimeout(1500);
    await nav(page, "Settings");
    await expect(row(page)).toBeVisible();
    const shown = await row(page).textContent();
    await page.reload();
    await nav(page, "Settings");
    await expect(row(page)).not.toContainText("none yet"); // control: the service knows it
    expect(shown, "Settings opened again after the backup").not.toContain("none yet");
  } finally {
    await page.close();
    await app.stop();
  }
});
