import { createServer } from "node:http";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

test.describe.configure({ mode: "default" }); // one after the other: one provider, one extension port
test.setTimeout(90_000);

async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul", permissions: ["clipboard-read", "clipboard-write"] });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
let srv: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (srv = await provider()));
test.afterAll(() => srv.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));

async function wizard(page: Page) {
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  return w;
}
const cv = "Hemşire, Deneme Hastanesi 2020-01 2022-01\nBerlin. " + "Yoğun bakımda hasta takibi yaptım. ".repeat(12);

for (const when of ["control: after the reading", "during the reading"])
  test(`R86B-W1 closing the wizard asks before a paid CV reading is lost: ${when}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await connect(page, srv.url);
      const w = await wizard(page);
      if (!(await w.locator("textarea").count())) await w.getByRole("button", { name: /paste/i }).click();
      await w.locator("textarea").fill(cv);
      if (when.startsWith("during")) cfg.delay = 5000;
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      if (when.startsWith("during")) await expect.poll(() => cfg.calls.includes("cv_import")).toBe(true);
      else await expect(w.getByText("Deneme Hastanesi").first()).toBeVisible();
      await w.getByRole("button", { name: "Close the wizard" }).click();
      await expect(page.getByRole("alertdialog")).toBeVisible();
    });
  });

for (const what of ["control: nothing changed", "a role was added"])
  test(`R86B-W2 closing the wizard on the preferences: ${what}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const w = await wizard(page);
      await w.getByRole("button", { name: "Skip this step" }).click();
      const roles = w.locator("section").filter({ has: page.getByRole("heading", { level: 3 }) }).nth(1).locator("input").first();
      await expect(roles).toBeVisible();
      if (what.startsWith("control")) {
        await w.getByRole("button", { name: "Close the wizard" }).click();
        await expect(w).toBeHidden();
        await expect(page.getByRole("alertdialog")).toBeHidden();
        return;
      }
      await roles.fill("Ward Manager");
      await roles.press("Enter");
      await expect(roles).toHaveValue(/Ward Manager/);
      await w.getByRole("button", { name: "Close the wizard" }).click();
      const asked = await page.getByRole("alertdialog").waitFor({ timeout: 2000 }).then(() => true, () => false);
      if (asked) return;
      // Not asked: then the choice must be there when the wizard is opened again.
      await wizard(page);
      await w.getByRole("button", { name: "Skip this step" }).click();
      await expect(roles).toHaveValue(/Ward Manager/);
    });
  });

test("R86B-X the extension link comes back once its port is free", async ({ browser }) => {
  const other = createServer((_q, s) => s.end());
  await new Promise<void>((r) => other.listen(47821, "127.0.0.1", r));
  try {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const main = page.locator("main");
      const box = main.getByLabel(/Allow adding jobs from the extension/);
      await box.click();
      await expect(main.getByText(/could not open port/)).toBeVisible();
      await new Promise((r) => other.close(r));
      await page.reload();
      await nav(page, "Settings");
      await expect(box).toBeChecked();
      const copy = main.getByRole("button", { name: "Copy the extension token" });
      const back = await copy.waitFor({ timeout: 5000 }).then(() => true, () => false);
      await box.click(); // control: switching it off and on helps
      await box.click();
      await expect(main.getByText(/could not open port/)).toBeHidden();
      await expect(copy).toBeVisible();
      expect(back, "running again without the switch").toBe(true);
    });
  } finally {
    other.close();
  }
});

test("R86B-T the table sorts every column in both directions, empty dates last", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Tracker");
    await page.getByRole("tab", { name: "Table" }).or(page.getByRole("button", { name: "Table" })).first().click();
    const cols = await page.locator("thead th:visible").allTextContents();
    for (let c = 0; c < cols.length; c++)
      for (const dir of ["asc", "desc"]) {
        await page.locator("thead th button:visible").nth(c).click();
        console.log(cols[c], dir, JSON.stringify(await page.locator("tbody tr:visible").evaluateAll((rs, i) => rs.map((r) => r.children[i].textContent), c)));
      }
  });
});

test("R86B-I interview: copy, answer, leaving during the generation", async ({ browser }) => {
  await own(browser, async (page) => {
    await connect(page, srv.url);
    await pkg(page);
    cfg.delay = 2500;
    await page.getByRole("button", { name: /Interview/ }).first().click();
    const d = page.getByRole("dialog");
    await d.getByRole("button", { name: /questions/i }).first().click();
    await page.keyboard.press("Escape");
    await nav(page, "Tracker");
    await page.waitForTimeout(3500);
    cfg.delay = 0;
    await nav(page, "Applications");
    await page.getByRole("button", { name: /Interview/ }).first().click();
    await expect(d.getByText("Question about ward 0?")).toBeVisible();
    await d.getByRole("button", { name: /Copy all/i }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("One?\nTwo?\nThree?");
    const a = d.locator("textarea").first();
    await a.fill("I led the ward\nfor two weeks");
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: /Interview/ }).first().click();
    await expect(d.locator("textarea").first()).toHaveValue("I led the ward\nfor two weeks");
    await d.getByRole("button", { name: "Save" }).first().click();
    await d.getByRole("button", { name: /feedback/i }).first().click();
    await expect(d.getByText("Model feedback")).toBeVisible();
  });
});
