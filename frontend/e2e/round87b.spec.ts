import type { Browser, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readdirSync } from "node:fs";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>, lang = "en") {
  const app = await startApp(["-lang", lang]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
const sql = (data: string, q: string) => execFileSync("python3", ["-c", "import sqlite3,sys;c=sqlite3.connect(sys.argv[1],timeout=20);r=c.executescript(sys.argv[2]) if ';' in sys.argv[2] else c.execute(sys.argv[2]).fetchall();c.commit();print(r)", data + "/" + readdirSync(data).find((f) => f.endsWith(".db")), q]).toString();


test("the tracker shows a next step without a date", async ({ browser }) => {
  await own(browser, async (page, data) => {
    sql(data, "UPDATE jobs SET user_state = 'new' WHERE id > 2; UPDATE jobs SET user_state = 'applied' WHERE id IN (1, 2);");
    await nav(page, "Tracker");
    await page.getByRole("tab", { name: "Table" }).click();
    const rows = page.locator("tbody tr:visible");
    await expect(rows).toHaveCount(2);
    const box = page.locator("aside:visible").filter({ has: page.getByPlaceholder("e.g. Jane D., HR") });
    const save = async (row: number, step: string, dated: boolean) => {
      await rows.nth(row).click();
      await box.getByPlaceholder("e.g. Interview, technical task").fill(step);
      if (dated) {
        const when = box.locator("select");
        await when.nth(1).selectOption("15");
        await when.nth(2).selectOption({ index: 6 });
        await when.nth(3).selectOption("2027");
      }
      await box.getByRole("button", { name: "Save", exact: true }).click();
      await expect(box.getByText("Saved", { exact: true }).last()).toBeVisible();
    };
    await save(0, "Technical task", true);
    await expect(page.locator("tbody").getByText("Technical task")).toBeVisible(); // control: with a date
    await save(1, "Call the recruiter", false);
    await expect.soft(page.locator("tbody").getByText("Call the recruiter")).toBeVisible();
    await page.getByRole("tab", { name: "Board" }).click();
    await expect(page.locator("main").getByText("Technical task")).toBeVisible();
    await expect.soft(page.locator("main").getByText("Call the recruiter")).toBeVisible();
  });
});

// SmartRecruiters answers with an empty list for a company that does not exist.
test("an empty SmartRecruiters board is not said to work", async ({ browser }) => {
  await own(browser, async (page) => {
    await page.route("**/wails/**", async (r) => {
      if (!(r.request().postData() ?? "").includes("1214548396")) return r.continue(); // SourceService.TestCompany
      await r.fulfill({ json: { jobs: 0, turkey: 0, remote: 0, internships: 0, sample: [] } });
    });
    await nav(page, "Sources");
    await page.getByRole("button", { name: "Add company" }).first().click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Board name (slug)").fill("Acmee");
    await dialog.getByRole("button", { name: "Test", exact: true }).click();
    await expect(dialog.getByText("The board works")).toBeVisible(); // control: Greenhouse refuses an unknown name
    await dialog.getByLabel("ATS").selectOption("smartrecruiters");
    await dialog.getByRole("button", { name: "Test", exact: true }).click();
    await expect(dialog.getByText("there is no company with this name")).toBeVisible();
    await expect(dialog.getByText("The board works")).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Add", exact: true })).toBeEnabled();
  });
});
