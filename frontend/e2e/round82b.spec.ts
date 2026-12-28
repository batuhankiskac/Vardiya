import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

// Round 82, reviewer B. The IDs are those of the bindings.
const setUserState = "3845829865"; // JobService.SetUserState
const saveConfig = "3767495422"; // RemindService.SaveConfig

/** A run in English with its own data. */
async function own(browser: Browser, body: (page: Page, data: string, url: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(7000);
  try {
    await page.goto(app.url);
    await body(page, app.data, app.url);
  } finally {
    await page.close();
    await app.stop();
  }
}
const lanes = ["saved", "preparing", "applied", "interview", "offer", "rejected"];
const lane = (page: Page, id: string) =>
  page.evaluate((i) => {
    const l = document.querySelector(`main [data-job-id="${i}"]`)?.closest<HTMLElement>("div.border-r");
    return [...(l?.parentElement?.children ?? [])].indexOf(l as Element);
  }, id);
const drag = (page: Page, id: string, to: number) =>
  page.evaluate(([i, n]) => {
    const c = document.querySelector(`main [data-job-id="${i}"]`)!;
    const all = c.closest<HTMLElement>("div.border-r")!.parentElement!.children;
    const dataTransfer = new DataTransfer();
    c.dispatchEvent(new DragEvent("dragstart", { bubbles: true, dataTransfer }));
    all[n as number].dispatchEvent(new DragEvent("drop", { bubbles: true, cancelable: true, dataTransfer }));
  }, [id, to] as const);
/** The first card of "Saved". */
async function savedCard(page: Page) {
  await nav(page, "Tracker");
  const card = page.locator("main [data-job-id]").first();
  await expect(card).toBeVisible();
  await page.waitForTimeout(500);
  const id = (await card.getAttribute("data-job-id"))!;
  if ((await lane(page, id)) !== 0) {
    await drag(page, id, 0);
    await page.waitForTimeout(800);
  }
  return id;
}

// While the database is busy (a backup, a fetch) the calls wait for its one connection,
// and Go gives it to one of them at random (see zz_bughunt_r82b_test.go): the first can be the last.
for (const c of [
  { name: "control: the saves arrive in order", delay: [0, 0] },
  { name: "control: both saves are slow", delay: [800, 1200] },
  { name: "the first save arrives last", delay: [1200, 0] },
])
  test(`R82B a card moved twice stays in the second place, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const id = await savedCard(page);
      let n = 0;
      await page.route("**/wails/**", async (r) => {
        if ((r.request().postData() ?? "").includes(setUserState)) await new Promise((f) => setTimeout(f, c.delay[n++] ?? 0));
        await r.continue().catch(() => {});
      });
      await drag(page, id, 2);
      await expect.poll(() => lane(page, id)).toBe(2);
      await page.waitForTimeout(200);
      await drag(page, id, 3);
      await expect.poll(() => lane(page, id)).toBe(3);
      await page.waitForTimeout(3000);
      await page.reload();
      await nav(page, "Tracker");
      await expect(page.locator(`main [data-job-id="${id}"]`)).toBeVisible();
      expect(lanes[await lane(page, id)]).toBe("interview");
    });
  });

// The panel of the job is open while its card is moved.
for (const slow of [false, true])
  test(`R82B the panel shows the state its card was moved to${slow ? ", the save takes half a second" : " (control: a fast save)"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const id = await savedCard(page);
      await page.locator(`main [data-job-id="${id}"]`).click();
      const state = page.locator("aside").getByLabel("Status", { exact: true });
      await expect(state).toBeVisible();
      await expect(state).toHaveValue("saved"); // control
      await page.route("**/wails/**", async (r) => {
        if (slow && (r.request().postData() ?? "").includes(setUserState)) await new Promise((f) => setTimeout(f, 500));
        await r.continue().catch(() => {});
      });
      await drag(page, id, 2);
      await page.waitForTimeout(3000);
      expect(await lane(page, id)).toBe(2); // control: the card is there
      await expect(state).toHaveValue("applied", { timeout: 1000 });
    });
  });

for (const c of [
  { name: "control: in order", delay: [0, 0] },
  { name: "the first save arrives last", delay: [1000, 0] },
])
  test(`R82B two reminder switches in a row are both stored, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const box = page.locator("section").filter({ has: page.getByRole("heading", { name: "Reminders", exact: true }) }).locator("input[type=checkbox]");
      await expect(box.nth(1)).toBeChecked();
      await page.waitForTimeout(500);
      let n = 0;
      await page.route("**/wails/**", async (r) => {
        if ((r.request().postData() ?? "").includes(saveConfig)) await new Promise((f) => setTimeout(f, c.delay[n++] ?? 0));
        await r.continue().catch(() => {});
      });
      await box.nth(0).click();
      await box.nth(1).click();
      await page.waitForTimeout(2000);
      expect(await box.nth(0).isChecked()).toBe(false); // control: the screen says both are off
      expect(await box.nth(1).isChecked()).toBe(false);
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(800);
      expect([await box.nth(0).isChecked(), await box.nth(1).isChecked()]).toEqual([false, false]);
    });
  });

/** Holds back the calls to a method: the n-th one by delay[n] ms. */
async function hold(page: Page, id: string, delay: number[]) {
  let n = 0;
  await page.route("**/wails/**", async (r) => {
    if ((r.request().postData() ?? "").includes(id)) await new Promise((f) => setTimeout(f, delay[n++] ?? 0));
    await r.continue().catch(() => {});
  });
}
const section = (page: Page, name: string) => page.locator("section").filter({ has: page.getByRole("heading", { name, exact: true }) });

for (const c of [
  { name: "control: at once", delay: 0 },
  { name: "the switch is still being stored", delay: 1200 },
])
  test(`R82B autopilot switched on, then a new limit saved, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const s = section(page, "Autopilot");
      const on = s.locator("input[type=checkbox]").first();
      await expect(on).toBeVisible();
      const was = await on.isChecked();
      await page.waitForTimeout(500);
      await s.getByLabel("Daily extraction limit").fill("33");
      await hold(page, "2755398677", [c.delay, 0]);
      await on.click({ noWaitAfter: true });
      await page.waitForTimeout(300);
      await s.getByRole("button", { name: "Save", exact: true }).click();
      await page.waitForTimeout(2500);
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(800);
      expect([await on.isChecked(), await s.getByLabel("Daily extraction limit").inputValue()]).toEqual([!was, "33"]);
    });
  });

for (const c of [
  { name: "control: in order", delay: [0, 0] },
  { name: "the first arrives last", delay: [1000, 0] },
])
  test(`R82B automatic extraction switched twice, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const box = page.getByLabel(/extract/i).and(page.locator("input[type=checkbox]")).first();
      await expect(box).toBeVisible();
      await page.waitForTimeout(500);
      const was = await box.isChecked();
      await hold(page, "499930254", c.delay);
      await box.click();
      await box.click();
      await page.waitForTimeout(2000);
      expect(await box.isChecked()).toBe(was); // control: the screen
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(800);
      expect(await box.isChecked()).toBe(was);
    });
  });

// The arrow keys on the closed list send one change per step.
for (const c of [
  { name: "control: in order", delay: [0, 0] },
  { name: "the first arrives last", delay: [1000, 0] },
])
  test(`R82B the refresh interval chosen last is stored, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Sources");
      const sel = page.locator("select").filter({ hasText: "Every 12 hours" }).filter({ visible: true });
      await expect(sel).toBeVisible();
      await page.waitForTimeout(500);
      await hold(page, "1675255674", c.delay);
      await sel.selectOption("12");
      await sel.selectOption("24");
      await page.waitForTimeout(2000);
      expect(await sel.inputValue()).toBe("24"); // control: the screen
      await page.reload();
      await nav(page, "Sources");
      await page.waitForTimeout(800);
      expect(await sel.inputValue()).toBe("24");
    });
  });

// A first move that is refused after a second one was stored.
test("R82B-x the card does not jump back between two moves", async ({ browser }) => {
  await own(browser, async (page) => {
    const id = await savedCard(page);
    await hold(page, setUserState, [300, 1500]);
    await drag(page, id, 2);
    await page.waitForTimeout(100);
    await drag(page, id, 3);
    const seen: number[] = [];
    for (let i = 0; i < 25; i++) {
      seen.push(await lane(page, id));
      await page.waitForTimeout(80);
    }
    expect(new Set(seen)).toEqual(new Set([3]));
  });
});
