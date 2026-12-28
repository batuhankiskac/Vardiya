// First start, profile editor, sources and settings: lost input, late answers, focus, reasons out of sight.
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

test.use({ seed: ["-lang", "en"], viewport: { width: 960, height: 640 } });
let ai: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (ai = await provider()));
test.afterAll(() => ai.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));

const main = (page: Page) => page.locator("main");
const section = (page: Page, name: string) => page.getByRole("navigation", { name: /sections/i }).getByRole("button", { name, exact: true }).click();
const save = (page: Page) => main(page).getByRole("button", { name: "Save", exact: true }).filter({ visible: true });
const uiLanguage = (page: Page) => main(page).locator("select").filter({ has: page.locator('option[value="tr"]') }).filter({ visible: true }).first();
/** Late answer (the app itself handles the call at once), or a canned one. */
const answer = (page: Page, id: string, ms: number, body?: unknown) =>
  page.route("**/wails/**", async (r) => {
    if (!(r.request().postData() ?? "").includes(id)) return r.fallback();
    const real = body === undefined ? await r.fetch() : null;
    await new Promise((f) => setTimeout(f, ms));
    await (real ? r.fulfill({ response: real }) : r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) })).catch(() => {});
  });

test("1 a profile section opens at its top", async ({ page }) => {
  await nav(page, "Profile");
  await section(page, "Preferences");
  const title = main(page).getByRole("heading", { name: "Preferences" });
  await expect(title).toBeInViewport(); // control: opened from an unscrolled section
  await section(page, "Experience");
  await main(page).getByRole("button", { name: "Add experience" }).scrollIntoViewIfNeeded();
  await section(page, "Preferences");
  await expect(title).toBeVisible();
  await expect(title).toBeInViewport({ timeout: 1000 });
});

test("2 the reason why Save is disabled can be seen", async ({ page }) => {
  await nav(page, "Profile");
  await section(page, "Experience");
  const end = main(page).getByLabel(/^End/).last();
  await end.scrollIntoViewIfNeeded();
  await end.fill("May 2020");
  await expect(save(page)).toBeDisabled(); // control: refused
  const why = main(page).getByText(/must be YYYY/).filter({ visible: true }).first();
  await expect(why).toHaveCount(1); // control: the reason exists in the page
  await expect(why).toBeInViewport({ timeout: 1000 });
});

test("3 the read CV survives Back in the wizard", async ({ page }) => {
  await connect(page, ai.url);
  await page.keyboard.press("Control+k");
  await page.keyboard.type("wizard");
  await page.keyboard.press("Enter");
  const d = page.getByRole("dialog", { name: /setup/i });
  await d.getByRole("button", { name: "Start", exact: false }).last().click();
  await d.getByRole("button", { name: /paste/i }).click();
  await d.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01 ".repeat(4));
  cfg.calls = [];
  await d.locator("textarea + button").click();
  const found = d.getByText("Hemşire @ Deneme Hastanesi");
  await expect(found).toBeVisible(); // control: the paid result is there
  expect(cfg.calls).toEqual(["cv_import"]);
  await d.getByRole("button", { name: "Back", exact: true }).last().click();
  await d.getByRole("button", { name: "Start", exact: false }).last().click();
  await expect(d.locator("textarea").or(found).first()).toBeVisible(); // control: the CV step again
  await expect(found).toBeVisible({ timeout: 1500 });
});

test("4 keywords typed for a source survive Escape", async ({ page }) => {
  await nav(page, "Sources");
  const settings = main(page).getByRole("button", { name: "Settings" }).filter({ visible: true }).first();
  await settings.click();
  const words = page.getByRole("dialog").locator("textarea").first();
  await words.fill("nurse\nintern");
  await expect(words).toHaveValue("nurse\nintern"); // control
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0); // control
  await settings.click();
  await expect(words).toHaveValue("nurse\nintern", { timeout: 1000 });
});

test("5 add company: a late answer does not close the reopened dialog; a test counts for its board only", async ({ page }) => {
  await nav(page, "Sources");
  await answer(page, "1214548396", 0, { jobs: 120, turkey: 2, remote: 3, internships: 0, sample: ["Nurse"] }); // TestCompany
  await answer(page, "2465307178", 0, null); // FetchCompany
  await answer(page, "2697270651", 1500); // AddCompany
  const add = page.getByRole("button", { name: "Add company" });
  const d = page.getByRole("dialog");
  await add.click();
  await d.locator("input").nth(1).fill("acme");
  await d.getByRole("button", { name: /Test/ }).click();
  await expect(d.getByText("120")).toBeVisible(); // control
  await d.locator("input").nth(1).fill("globex");
  await expect(d.getByRole("button", { name: "Add", exact: true })).toBeDisabled(); // control: globex was not tested
  await expect.soft(d.getByText("120")).toHaveCount(0, { timeout: 500 });
  await d.locator("input").nth(1).fill("acme");
  await d.getByRole("button", { name: "Add", exact: true }).click();
  await page.keyboard.press("Escape");
  await expect(d).toHaveCount(0); // control
  await add.click();
  await d.locator("input").nth(0).fill("Second firm");
  await d.locator("input").nth(1).fill("second");
  await expect(d.locator("input").nth(1)).toHaveValue("second"); // control
  await page.waitForTimeout(2200);
  await expect(d).toHaveCount(1, { timeout: 500 });
  await expect(d.locator("input").nth(1)).toHaveValue("second", { timeout: 500 });
});

test("6 moving or deleting an entry keeps the keyboard focus", async ({ page }) => {
  await nav(page, "Profile");
  await section(page, "Experience");
  const focus = () => page.evaluate(() => document.activeElement?.tagName);
  const heads = main(page).locator("section div.border-t > div > span.truncate").filter({ visible: true });
  const before = await heads.allInnerTexts();
  expect(before.length).toBeGreaterThan(1); // control
  await main(page).getByTitle("Move down").filter({ visible: true }).first().focus();
  expect(await focus()).toBe("BUTTON"); // control
  await page.keyboard.press("Enter");
  await expect(heads.first()).toHaveText(before[1]); // control: moved
  // The focus follows one frame after the change.
  await expect.poll(focus, { message: "after a move", timeout: 1_000 }).not.toBe("BODY");
  await main(page).getByTitle("Delete", { exact: true }).filter({ visible: true }).first().focus();
  await page.keyboard.press("Enter");
  await expect(heads).toHaveCount(before.length - 1); // control: deleted
  await expect.poll(focus, { message: "after a deletion", timeout: 1_000 }).not.toBe("BODY");
});

test("7 a profile file repaired outside the app is read again", async ({ browser }) => {
  const app = await startApp(["-lang", "en"]);
  try {
    const file = path.join(app.data, "profile.yaml");
    const good = readFileSync(file, "utf8");
    const page = await browser.newPage();
    const back = () => page.evaluate(() => window.dispatchEvent(new Event("focus")));
    const city = main(page).getByLabel("City");
    await page.goto(app.url);
    await nav(page, "Profile");
    await expect(city).toHaveValue("İzmir");
    writeFileSync(file, good.replace(/city: İzmir/, "city: Bursa"));
    await back();
    await expect(city).toHaveValue("Bursa"); // control: an outside edit is picked up
    writeFileSync(file, good + "\nbroken: [\n");
    await page.reload(); // as after a start of the app
    await nav(page, "Profile");
    const err = main(page).getByText(/could not be read/).filter({ visible: true }); // other screens say it as well
    await expect(err).toBeVisible(); // control
    writeFileSync(file, good);
    await back();
    await expect(err).toHaveCount(0, { timeout: 2000 });
  } finally {
    await app.stop();
  }
});

test("8b an open 'Strengthen bullets' dialog follows the language", async ({ page }) => {
  await nav(page, "Profile");
  await main(page).getByRole("button", { name: "Strengthen bullets" }).click();
  const d = page.getByRole("dialog");
  await expect(d.getByText("Too short").first()).toBeVisible(); // control
  await page.keyboard.press("Control+8"); // the settings
  await uiLanguage(page).selectOption("tr");
  await nav(page, "Profil");
  await expect(d.getByRole("heading", { name: "Maddeleri güçlendir" })).toBeVisible(); // control
  await expect(d.getByText("Too short")).toHaveCount(0, { timeout: 2000 });
});

test("9 a deadline left at 00:00 is that day in every time zone", async ({ browser }) => {
  const app = await startApp(["-lang", "en"]);
  const day = async (timezoneId: string, set: boolean) => {
    const ctx = await browser.newContext({ timezoneId });
    try {
      const page = await ctx.newPage();
      await page.goto(app.url);
      await nav(page, "Tracker");
      await page.locator("[data-job-id]").first().click();
      const g = page.getByRole("group", { name: "Deadline" }).first();
      if (set) {
        await g.getByLabel("Deadline: Day").selectOption("10");
        await g.getByLabel("Deadline: Month").selectOption("3");
        await g.getByLabel("Deadline: Year").selectOption("2027");
        await g.getByLabel("Deadline (hh)").selectOption("00");
        await g.getByLabel("Deadline (mm)").selectOption("00");
        await page.getByRole("complementary").last().getByRole("button", { name: "Save", exact: true }).click();
        await expect(page.getByText("Saved", { exact: true }).last()).toBeVisible();
      }
      await expect(g.getByLabel("Deadline: Year")).toHaveValue("2027");
      return [await g.getByLabel("Deadline: Day").inputValue(), await g.getByLabel("Deadline (hh)").inputValue()];
    } finally {
      await ctx.close();
    }
  };
  try {
    expect(await day("Europe/Istanbul", true)).toEqual(["10", "00"]);
    expect(await day("America/Los_Angeles", false)).toEqual(["10", "00"]);
    expect(await day("Asia/Tokyo", false)).toEqual(["10", "00"]);
  } finally {
    await app.stop();
  }
});
