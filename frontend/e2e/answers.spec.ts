import { expect, open, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";
let srv: any;
test.setTimeout(25_000);
test.beforeAll(async () => { srv = await provider(); });
test.afterAll(() => srv.close());
test.beforeEach(() => Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));
const tab = (page: any, name: string) => page.getByRole("tab", { name: new RegExp("^" + name) }).or(page.getByRole("button", { name: new RegExp("^" + name) })).first().click();

test.describe("wizard", () => {
  test.use({ seed: ["empty"], locale: "en-US" });
  test("F1 Enter adds a city, as the field says", async ({ page }) => {
    const d = page.getByRole("dialog", { name: "Vardiya setup" });
    await d.getByRole("button", { name: "Start" }).click();
    await d.getByRole("button", { name: "Continue" }).click();
    const city = d.getByPlaceholder(/Ankara.*Enter to add/); // control: the field promises Enter
    for (const c of ["Ankara", "Bursa"]) { await city.pressSequentially(c); await city.press("Enter"); }
    await d.getByRole("button", { name: "Continue" }).click();
    await expect(d.locator("[aria-current=step]")).toHaveText("First jobs"); // control: saved
    await d.getByRole("button", { name: "Close the wizard" }).click();
    await open(page, "Profile");
    await page.getByRole("button", { name: "Preferences", exact: true }).click();
    await expect(page.getByLabel(/cities/i).first()).toHaveValue("Ankara, Bursa"); // is "AnkaraBursa"
  });
});

test.describe("with a provider", () => {
  test.use({ seed: ["-lang", "en"], locale: "en-US" });
  test.beforeEach(({ page }) => connect(page, srv.url));

  test("F2 text typed while the letter is rewritten is kept or refused", async ({ page }) => {
    await pkg(page);
    await tab(page, "Cover letter");
    const letter = page.locator("main textarea").filter({ visible: true });
    await expect(letter).toHaveValue(/^Model letter/);
    cfg.delay = 2500;
    await page.getByRole("button", { name: "Rewrite", exact: true }).filter({ visible: true }).click();
    await expect(letter).toBeDisabled(); // the result would replace the text
    await expect(letter).toBeEnabled();
    await letter.fill("My own words");
    await expect(letter).toHaveValue("My own words");
  });

  test("F3 what was unticked in a CV import stays unticked after Escape", async ({ page }) => {
    await open(page, "Profile");
    const start = page.getByRole("button", { name: "Import from CV text" });
    await start.click();
    const d = page.getByRole("dialog");
    await d.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\nBerlin\n" + "Servis ".repeat(60));
    await d.getByRole("button", { name: /Analy/ }).click();
    const city = d.getByRole("checkbox", { name: /City/ });
    await city.uncheck();
    await expect(d.getByRole("button", { name: "Apply selected (1)" })).toBeVisible(); // control
    await page.keyboard.press("Escape");
    await start.click();
    await expect(d.getByText("Deneme Hastanesi").first()).toBeVisible(); // control: the proposal is kept
    await expect(city).not.toBeChecked();
  });

  test("F4 the CV shows what the bullet field shows", async ({ page }) => {
    await pkg(page);
    const field = page.locator("main textarea").filter({ visible: true }).first();
    await field.fill("Edited by me");
    const plain = async () => {
      await page.waitForTimeout(1500); // autosave
      await tab(page, "Export");
      await page.getByRole("button", { name: /^(Create|Refresh)$/ }).filter({ visible: true }).click();
      const text = await page.locator("main textarea[readonly]").inputValue();
      await tab(page, "CV");
      return text;
    };
    expect(await plain()).toContain("Edited by me"); // control
    await field.fill("");
    const cv = await plain();
    const shown = await field.inputValue();
    const master = "12 yataklı dahiliye yoğun bakım ünitesinde";
    // is { field: false, cv: true }
    expect({ field: shown.includes(master), cv: cv.includes(master) }).toEqual({ field: cv.includes(master), cv: cv.includes(master) });
  });

  test("F5 a wording edited in 'Strengthen bullets' survives Back", async ({ page }) => {
    await open(page, "Profile");
    await page.getByRole("button", { name: "Strengthen bullets" }).click();
    const d = page.getByRole("dialog");
    await d.getByRole("checkbox").first().check();
    await d.getByRole("button", { name: /question/i }).click();
    const text = d.locator("textarea").first();
    await text.fill("30 patients");
    await d.getByRole("button", { name: "Write bullets" }).click();
    await expect(text).toHaveValue("Model bullet");
    await text.fill("My better wording");
    await d.getByRole("button", { name: "Back" }).click();
    await expect(text).toHaveValue("30 patients"); // control: the answers are kept
    await d.getByRole("button", { name: "Write bullets" }).click();
    await expect(d.getByRole("button", { name: /Add as new/ })).toBeVisible();
    await expect(text).toHaveValue("My better wording"); // is "Model bullet"
  });

  test("F6 a running interview feedback is still known after Escape, and its failure is told", async ({ page }) => {
    await pkg(page);
    const prep = page.getByRole("button", { name: "Interview prep" });
    await prep.click();
    const d = page.getByRole("dialog");
    await d.getByRole("button", { name: /Prepare questions|Generate|questions/i }).first().click();
    const card = d.locator("li").filter({ hasText: "about ward 0?" }).first();
    await card.locator("textarea").fill("My practice answer");
    await card.getByRole("button", { name: "Save" }).click();
    const fb = card.getByRole("button", { name: "Get feedback" });
    await expect(fb).toBeEnabled();
    Object.assign(cfg, { delay: 1500, fail: 401, calls: [] });
    await fb.click();
    await expect(fb).toBeDisabled(); // control: running
    await page.keyboard.press("Escape");
    await prep.click();
    await expect(card).toBeVisible();
    await expect.soft(fb, "a second paid call can be started").toBeDisabled({ timeout: 500 });
    await page.waitForTimeout(2500);
    expect(cfg.calls).toEqual(["interview_feedback"]); // control: it did run
    await expect(page.getByText(/401/).first()).toBeVisible({ timeout: 1000 });
  });

  test("F7 the progress of an earlier run is not shown for a rewrite", async ({ page }) => {
    await pkg(page);
    await page.getByRole("button", { name: "Regenerate CV" }).click();
    const sure = page.getByRole("button", { name: "Yes, regenerate" });
    if (await sure.isVisible()) await sure.click();
    await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
    await tab(page, "Cover letter");
    cfg.delay = 1500; cfg.calls = [];
    await page.getByRole("button", { name: "Rewrite", exact: true }).filter({ visible: true }).click();
    await expect.poll(() => cfg.calls).toEqual(["cover_letter"]); // control: only the letter is written
    await expect(page.getByText(/\(\d\/5\)/)).toHaveCount(0, { timeout: 500 });
  });

  test("F8 fields have a name for screen readers", async ({ page }) => {
    await pkg(page);
    const bullets = page.locator("main textarea").filter({ visible: true });
    await expect(bullets.first()).toHaveValue(/./); // control
    await expect.soft(bullets.first()).toHaveAccessibleName(/./);
    await nav(page, "Sources");
    await page.getByRole("button", { name: "Add company" }).click();
    const d = page.getByRole("dialog");
    await expect(d.getByText("ATS", { exact: true })).toBeVisible(); // control: a visible label is there
    await expect.soft(d.locator("select").first()).toHaveAccessibleName(/./);
  });
});
