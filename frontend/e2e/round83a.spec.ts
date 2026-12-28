import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

// Round 83, reviewer A. The IDs are those of the bindings.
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


/** Holds back the calls to a method: the n-th one by delay[n] ms. */
async function hold(page: Page, id: string, delay: number[]) {
  let n = 0;
  await page.route("**/wails/**", async (r) => {
    if ((r.request().postData() ?? "").includes(id)) await new Promise((f) => setTimeout(f, delay[n++] ?? 0));
    await r.continue().catch(() => {});
  });
}

// The panel of the job is open: its card is moved, then the state is chosen in the panel, or
// the other way round. Both store the state of the same job.
for (const c of [
  { name: "control: card then panel, in order", panelFirst: false, delay: [0, 0] },
  { name: "card then panel, the first save arrives last", panelFirst: false, delay: [1200, 0] },
  { name: "control: panel then card, in order", panelFirst: true, delay: [0, 0] },
  { name: "panel then card, the first save arrives last", panelFirst: true, delay: [1200, 0] },
])
  test(`R83A the state set last is stored, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const id = await savedCard(page);
      await page.locator(`main [data-job-id="${id}"]`).click();
      const state = page.locator("aside").getByLabel("Status", { exact: true });
      await expect(state).toHaveValue("saved");
      await hold(page, setUserState, c.delay);
      const card = () => drag(page, id, c.panelFirst ? 3 : 2);
      const panel = () => state.selectOption(c.panelFirst ? "applied" : "interview");
      await (c.panelFirst ? panel : card)();
      await page.waitForTimeout(300);
      await (c.panelFirst ? card : panel)();
      await page.waitForTimeout(3000);
      await page.reload();
      await nav(page, "Tracker");
      await expect(page.locator(`main [data-job-id="${id}"]`)).toBeVisible();
      expect(lanes[await lane(page, id)]).toBe("interview");
    });
  });

// The reminder settings are read when the screen is opened; the quiet hours were changed before.
for (const mode of ["read", "late", "refused"])
  test(`R83A quiet hours stay when a switch is used, ${{ read: "control: after they are read", late: "before they are read", refused: "after the reading failed" }[mode]}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Settings");
      const s = page.locator("section").filter({ has: page.getByRole("heading", { name: "Reminders", exact: true }) });
      const from = s.locator("select").first();
      await page.waitForTimeout(500);
      await from.selectOption("20");
      await page.waitForTimeout(500);
      if (mode === "late") await hold(page, "2820961663", [2500]);
      if (mode === "refused") await refuse(page, "2820961663", [0]);
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(mode === "late" ? 300 : 1000);
      // Not read: the switches are locked, as they would store the defaults of all others.
      if (mode === "refused") await expect(s.locator("input[type=checkbox]").nth(1)).toBeDisabled();
      else await s.locator("input[type=checkbox]").nth(1).click();
      await page.waitForTimeout(3500);
      await page.unroute("**/wails/**");
      await page.reload();
      await nav(page, "Settings");
      await page.waitForTimeout(800);
      expect([await from.inputValue(), await s.locator("input[type=checkbox]").nth(1).isChecked()]).toEqual(["20", mode === "refused"]);
    });
  });

/** Refuses the n-th calls to a method. */
async function refuse(page: Page, id: string, which: number[], delay = 0) {
  let n = 0;
  await page.route("**/wails/**", async (r) => {
    if (!(r.request().postData() ?? "").includes(id)) return r.continue().catch(() => {});
    if (delay) await new Promise((f) => setTimeout(f, delay));
    if (which.includes(n++)) return r.fulfill({ status: 500, body: "database is locked" });
    await r.continue().catch(() => {});
  });
}
test("R83A-x of two cards moved the refused one goes back and says why, unsaved text stays", async ({ browser }) => {
  await own(browser, async (page) => {
    const id = await savedCard(page);
    const other = await page.evaluate((i) => [...document.querySelectorAll("main [data-job-id]")].map((e) => (e as HTMLElement).dataset.jobId!).find((x) => x !== i)!, id);
    await page.locator(`main [data-job-id="${id}"]`).click();
    const notes = page.locator("aside textarea");
    await refuse(page, setUserState, [0], 400);
    await notes.fill("typed ");
    await drag(page, id, 2);
    await drag(page, other, 3);
    await page.waitForTimeout(2500);
    expect([await lane(page, id), await lane(page, other)]).toEqual([0, 3]);
    await expect(page.getByText("database is locked").first()).toBeVisible();
    await expect(notes).toHaveValue("typed ");
    await expect(page.locator("aside").getByLabel("Status", { exact: true })).toHaveValue("saved");
  });
});

test("R83A-x refresh interval: refused goes back, by keyboard only the last is stored", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Sources");
    const sel = page.locator("select").filter({ hasText: "Every 12 hours" }).filter({ visible: true });
    await page.waitForTimeout(500);
    const was = await sel.inputValue();
    await refuse(page, "1675255674", [0]);
    await sel.selectOption(was === "24" ? "12" : "24");
    await expect(page.getByText("database is locked")).toBeVisible();
    await expect(sel).toHaveValue(was);
    await sel.selectOption(was === "24" ? "12" : "24");
    await page.waitForTimeout(500);
    await page.reload();
    await nav(page, "Sources");
    await expect(sel).toHaveValue(was === "24" ? "12" : "24");
  });
});

test("R83A-x autopilot: typing while a save waits stays; after a refused save the switch stores the old number", async ({ browser }) => {
  await own(browser, async (page) => {
    await nav(page, "Settings");
    const s = page.locator("section").filter({ has: page.getByRole("heading", { name: "Autopilot", exact: true }) });
    const on = s.locator("input[type=checkbox]").first();
    const cap = s.getByLabel("Daily extraction limit");
    await page.waitForTimeout(500);
    const was = await on.isChecked();
    await cap.fill("33");
    await hold(page, "2755398677", [800]);
    const save = s.getByRole("button", { name: "Save", exact: true });
    await save.click();
    await cap.fill("44");
    await page.waitForTimeout(1500);
    await expect(cap).toHaveValue("44");
    await expect(save).toBeEnabled();
    await cap.fill("5000");
    await save.click();
    await page.waitForTimeout(500);
    await on.click({ noWaitAfter: true });
    await page.waitForTimeout(800);
    await expect(cap).toHaveValue("5000");
    expect(await on.isChecked()).toBe(!was);
    await page.reload();
    await nav(page, "Settings");
    await page.waitForTimeout(800);
    expect([await on.isChecked(), await cap.inputValue()]).toEqual([!was, "33"]);
  });
});
