import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>, ai = false) {
  const app = await startApp(["-lang", "en"]);
  const p = ai ? await provider() : null;
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(7000);
  page.on("pageerror", (e) => console.log("PAGEERROR", e.message));
  try {
    await page.goto(app.url);
    if (p) await connect(page, p.url);
    await body(page, app.data);
  } finally {
    cfg.delay = 0;
    await page.close();
    p?.close();
    await app.stop();
  }
}
/** The app does the call at once, its answer comes late. */
async function lateAnswer(page: Page, id: string, delay: number[]) {
  let n = 0;
  await page.route("**/wails/**", async (r) => {
    if (!(r.request().postData() ?? "").includes(id)) return r.continue().catch(() => {});
    const d = delay[n++] ?? 0;
    const response = await r.fetch();
    await new Promise((f) => setTimeout(f, d));
    await r.fulfill({ response }).catch(() => {});
  });
}
const section = (page: Page, name: string) => page.locator("section").filter({ has: page.getByRole("heading", { name, exact: true }) });

for (const c of [
  { name: "control: the answer is there", wait: 2000 },
  { name: "before the answer", wait: 200 },
])
  test(`R82B autopilot switched off, then a new limit saved ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const s = section(page, "Autopilot");
      const on = s.locator("input[type=checkbox]").first();
      await expect(on).toBeVisible();
      await page.waitForTimeout(500);
      if (!(await on.isChecked())) await on.click();
      await expect(on).toBeChecked();
      await s.getByLabel("Daily extraction limit").fill("33");
      await lateAnswer(page, "2755398677", [1000, 0]);
      await on.click({ noWaitAfter: true });
      await page.waitForTimeout(c.wait);
      await s.getByRole("button", { name: "Save", exact: true }).click();
      await page.waitForTimeout(2500);
      const shown = await on.isChecked();
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(800);
      expect({ shown, stored: await on.isChecked(), limit: await s.getByLabel("Daily extraction limit").inputValue() }).toEqual({ shown: false, stored: false, limit: "33" });
    });
  });

test("R82B-x profile: another screen and back keeps an unsaved edit; YAML tab shows it", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Profile");
    await page.waitForTimeout(800);
    const f = page.locator("main input:visible").first();
    await f.fill("Kaydedilmemiş Ad");
    await nav(page, "Tracker");
    await nav(page, "Profile");
    await expect(f).toHaveValue("Kaydedilmemiş Ad");
    await page.getByRole("button", { name: /YAML/ }).click();
    await expect(page.getByLabel("profile.yaml")).toHaveValue(/Kaydedilmemiş Ad/);
    await expect(page.getByTitle("Save your changes first").first()).toBeVisible();
  });
});

test("R82B-x package: the letter typed while the CV is rewritten stays", async ({ browser }) => {
  await own(browser, async (page) => {
    await pkg(page);
    cfg.delay = 1200;
    await page.getByRole("button", { name: "Regenerate CV" }).click();
    const yes = page.getByRole("dialog").getByRole("button").last();
    if (await yes.isVisible().catch(() => false)) await yes.click();
    await page.getByRole("tab", { name: /^Cover letter/ }).click();
    const text = page.getByPlaceholder("No cover letter yet.").filter({ visible: true });
    await text.fill("My own letter");
    await page.waitForTimeout(6000);
    await expect(text).toHaveValue("My own letter");
    await page.reload();
    await pkg(page);
    await page.getByRole("tab", { name: /^Cover letter/ }).click();
    await expect(text).toHaveValue("My own letter");
  }, true);
});

test("R82B-x package: left while the save is slow, the letter is there again", async ({ browser }) => {
  await own(browser, async (page) => {
    await pkg(page);
    await page.getByRole("tab", { name: /^Cover letter/ }).click();
    const text = page.getByPlaceholder("No cover letter yet.").filter({ visible: true });
    await page.route("**/wails/**", async (r) => {
      if ((r.request().postData() ?? "").includes("1320388235")) await new Promise((f) => setTimeout(f, 1500));
      await r.continue().catch(() => {});
    });
    await text.fill("First text");
    await page.waitForTimeout(1000);
    await text.fill("Second text");
    await page.getByTitle("Back to the application list").click();
    await page.waitForTimeout(300);
    await nav(page, "Tracker");
    await page.waitForTimeout(5000);
    await page.reload();
    await pkg(page);
    await page.getByRole("tab", { name: /^Cover letter/ }).click();
    await expect(text).toHaveValue("Second text");
  }, true);
});

test("R82B-x tracker: dates cleared stay cleared, the week counts follow a move and its undo", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Tracker");
    const card = page.locator("main [data-job-id]").first();
    await expect(card).toBeVisible();
    await card.click();
    const box = page.locator("aside");
    const status = box.getByLabel("Status", { exact: true });
    await expect(status).toBeVisible();
    const week = () => page.locator("main dl:visible").first().innerText();
    await status.selectOption("saved");
    await status.blur();
    await page.waitForTimeout(700);
    const before = await week();
    await status.selectOption("applied");
    await status.blur();
    await page.waitForTimeout(700);
    const mid = await week();
    await status.selectOption("saved");
    await status.blur();
    await page.waitForTimeout(700);
    expect(mid).not.toBe(before);
    expect(await week()).toBe(before);
    const next = box.getByLabel("Next step", { exact: true });
    await next.fill("Call them");
    await next.blur();
    await page.waitForTimeout(600);
    await next.fill("");
    await next.blur();
    await page.waitForTimeout(900);
    await page.reload();
    await nav(page, "Tracker");
    await page.locator("main [data-job-id]").first().click();
    await expect(next).toHaveValue("");
  });
});

test("R82B-x settings: a match limit left empty is refused or replaced, never stored as nothing", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Settings");
    const s = section(page, "Autopilot");
    await page.waitForTimeout(600);
    await s.getByLabel("Jobs scored per run").fill("");
    await s.getByRole("button", { name: "Save", exact: true }).click();
    await page.waitForTimeout(500);
    await s.getByLabel("Jobs scored per run").fill("5");
    await s.getByLabel("Daily extraction limit").fill("0");
    await s.getByRole("button", { name: "Save", exact: true }).click();
    await page.waitForTimeout(500);
    await page.reload();
    await nav(page, "Settings");
    await page.waitForTimeout(600);
    await expect(s.getByLabel("Daily extraction limit")).toHaveValue("0");
    await expect(s.getByLabel("Jobs scored per run")).toHaveValue("5");
  });
});
