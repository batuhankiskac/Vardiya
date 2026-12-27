// file: frontend/e2e/round53c.spec.ts
import type { Page } from "@playwright/test";
import { expect, open, test } from "./app";

test.setTimeout(120_000);
test.use({ seed: ["-lang", "en"], locale: "en-US" });

const TEST_COMPANY = "1214548396"; // SourceService.TestCompany: the board answers, although the tests are offline

/** Adds a Lever board through the dialog. */
async function add(page: Page, name: string, board: string) {
  await page.getByRole("button", { name: "Add company", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Add company" });
  await dialog.getByRole("textbox", { name: "Company name" }).fill(name);
  await dialog.getByRole("textbox", { name: "Board name (slug)" }).fill(board);
  await dialog.getByRole("button", { name: "Test", exact: true }).click();
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("row", { name: new RegExp(name) })).toBeVisible();
}

test("a company added while a fetch runs is fetched when its turn comes", async ({ page }) => {
  await page.route("**/wails/**", (r) =>
    (r.request().postData() ?? "").includes(TEST_COMPANY)
      ? r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ jobs: 3, turkey: 0, remote: 0, internships: 0, sample: [] }) })
      : r.fallback(),
  );
  await open(page, "Sources");
  const all = page.getByRole("button", { name: "Fetch all" });
  const row = (name: string) => page.getByRole("row", { name: new RegExp(name) });

  // Control: added while nothing runs, it is fetched at once (and fails: no network).
  await add(page, "Idle Bakery", "idlebakery");
  await expect(row("Idle Bakery")).toContainText("just now", { timeout: 20_000 });
  await expect(all).toBeEnabled({ timeout: 20_000 });

  await all.click();
  await expect(all).toBeDisabled(); // control: a run is active (about 13 s offline, minutes online)
  await add(page, "Busy Bakery", "busybakery");
  await expect(all).toBeDisabled(); // control: it still is
  await expect(all).toBeEnabled({ timeout: 60_000 });
  await page.waitForTimeout(5_000); // time for a fetch that waited for the run
  await expect(row("Busy Bakery"), "the added company was never fetched").toContainText("just now", { timeout: 5_000 });
});
