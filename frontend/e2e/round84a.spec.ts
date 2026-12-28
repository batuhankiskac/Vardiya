import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page) => Promise<void>, ai = false) {
  const app = await startApp(["-lang", "en"]);
  const p = ai ? await provider() : null;
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(7000);
  page.on("pageerror", (e) => console.log("PAGEERROR", e.message));
  try {
    await page.goto(app.url);
    if (p) await connect(page, p.url);
    await body(page);
  } finally {
    cfg.delay = 0;
    await page.close();
    p?.close();
    await app.stop();
  }
}
const SET_USER_FIELD = "704574728"; // JobService.SetUserField
const MERGE = 3441287665; // QualityService.Merge

/** Requests of a method: the nth (from 0) waits delay(n) ms, or is refused with fail(n). */
async function hold(page: Page, id: string, delay: (n: number) => number, fail = (_: number) => false) {
  let n = 0;
  const sent: string[] = [];
  await page.route("**/wails/**", async (r) => {
    const body = r.request().postData() ?? "";
    if (!body.includes(id)) return r.continue().catch(() => {});
    const i = n++;
    sent.push(JSON.parse(body).args?.args?.[2] ?? "");
    await new Promise((f) => setTimeout(f, delay(i)));
    if (fail(i)) return r.fulfill({ status: 422, body: "refused" });
    await r.continue().catch(() => {});
  });
  return sent;
}
const detail = (page: Page) => page.locator("[data-job-detail]");
const list = (page: Page, name: string) => detail(page).getByLabel(name, { exact: true }).last();
const edit = (page: Page) => detail(page).getByTitle("Correct the extracted fields by hand");
const shown = async (page: Page) => [await list(page, "Year").inputValue(), await list(page, "Month").inputValue(), await list(page, "Day").inputValue()].join("-");
async function deadline(page: Page, y: string, m: string, d: string) {
  await nav(page, "Inbox");
  await edit(page).click();
  await list(page, "Day").selectOption(d);
  await list(page, "Month").selectOption(m);
  await list(page, "Year").selectOption(y);
  await page.waitForTimeout(1200);
}
async function stored(page: Page) {
  await page.reload();
  await nav(page, "Inbox");
  await edit(page).click();
  await page.waitForTimeout(300);
  return shown(page);
}

// The arrow keys pass day 1 (year: last year) on the way to "–". The date is half chosen
// then: what was passed was never meant.
for (const c of [
  { name: "control: day, one key down", day: "02", list: "Day", keys: ["ArrowDown"], want: "2027-06-03" },
  { name: "control: day straight to none", day: "02", list: "Day", keys: ["Home"], want: "2027-06-02" },
  { name: "day up to none", day: "02", list: "Day", keys: ["ArrowUp", "ArrowUp"], want: "2027-06-02" },
  { name: "month up to none", day: "02", list: "Month", month: "02", keys: ["ArrowUp", "ArrowUp"], want: "2027-02-02" },
])
  test(`R84A-date ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await deadline(page, "2027", c.month ?? "06", c.day);
      const sent = await hold(page, SET_USER_FIELD, () => 0);
      await list(page, c.list).focus();
      for (const k of c.keys) {
        await page.keyboard.press(k);
        await page.waitForTimeout(100);
      }
      await page.waitForTimeout(1500);
      console.log(c.name, "shown", await shown(page), "sent", sent);
      expect(await stored(page)).toBe(c.want);
    });
  });

// Refused saves, a clear, one job left for another while a save waits or runs.
test("R84A-date refused save goes back to the stored day", async ({ browser }) => {
  await own(browser, async (page) => {
    await deadline(page, "2027", "06", "05");
    await hold(page, SET_USER_FIELD, () => 300, () => true);
    await list(page, "Day").selectOption("09");
    await page.waitForTimeout(1000);
    expect(await shown(page)).toBe("2027-06-05");
  });
});
for (const slow of [0, 1200])
  test(`R84A-date another job opened at once, save takes ${slow} ms`, async ({ browser }) => {
    await own(browser, async (page) => {
      await deadline(page, "2027", "06", "05");
      await hold(page, SET_USER_FIELD, () => slow);
      const first = await detail(page).locator("h1,h2").first().textContent();
      await list(page, "Day").focus();
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("ArrowDown");
      await page.locator("[id^=job-option-]").nth(2).click();
      await page.waitForTimeout(2500);
      expect(await detail(page).locator("h1,h2").first().textContent()).not.toBe(first);
      if (!(await list(page, "Day").isVisible().catch(() => false))) await edit(page).click();
      expect(await shown(page)).not.toBe("2027-06-07");
      await page.locator("[id^=job-option-]").filter({ hasText: first! }).first().click();
      await page.waitForTimeout(500);
      if (!(await list(page, "Day").isVisible().catch(() => false))) await edit(page).click();
      expect(await shown(page)).toBe("2027-06-07");
    });
  });
test("R84A-date cleared", async ({ browser }) => {
  await own(browser, async (page) => {
    await deadline(page, "2027", "06", "05");
    for (const l of ["Day", "Month", "Year"]) await list(page, l).selectOption("");
    await page.waitForTimeout(1000);
    expect(await shown(page)).toBe("--");
    expect(await stored(page)).toBe("--");
  });
});

// The user corrects a field and narrows the list while the save is still on its way.
for (const slow of [0, 1200])
  for (const field of ["deadline", "seniority"])
    test(`R84A-filter ${field}, ${slow ? "the save takes 1.2 s" : "control: saved at once"}`, async ({ browser }) => {
      await own(browser, async (page) => {
        await nav(page, "Inbox");
        await page.getByRole("button", { name: "All", exact: true }).first().click();
        await deadline(page, "2027", "06", "05");
        const rows = page.locator("[id^=job-option-]");
        const ids = () => rows.evaluateAll((l) => l.map((x) => x.id).join());
        await page.waitForTimeout(500);
        const all = await ids();
        await hold(page, SET_USER_FIELD, () => slow);
        if (field === "deadline") await list(page, "Day").selectOption("09");
        else await detail(page).getByLabel("Seniority", { exact: true }).last().selectOption({ index: 3 });
        await page.waitForTimeout(200);
        await page.getByPlaceholder(/search/i).first().fill("Örnek Körfez");
        await page.waitForTimeout(700);
        const narrow = await ids();
        expect(narrow).not.toBe(all);
        await page.waitForTimeout(2500);
        expect(await ids(), "the list still answers the search").toBe(narrow);
      });
    });

// A package is being written; its job is merged into another copy and the user opens the
// package screen of the kept job.
for (const merge of [false, true])
  test(`R84A-package ${merge ? "merged meanwhile, the kept job is open" : "control: screen left and opened again"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      const open = async (row: ReturnType<Page["locator"]>) => {
        await row.click();
        return Number((await page.locator("[role=option][aria-selected=true]").getAttribute("id"))!.replace("job-option-", ""));
      };
      const rows = page.locator("[id^=job-option-]");
      const keep = await open(rows.filter({ hasNotText: "Örnek Körfez" }).first());
      const dup = await open(rows.filter({ hasText: "Örnek Körfez" }).first());
      await detail(page).getByRole("button", { name: "Prepare application" }).click();
      cfg.delay = 900;
      cfg.calls.length = 0;
      await page.getByRole("button", { name: "Create package" }).click();
      await page.waitForTimeout(300);
      if (merge)
        await page.evaluate(
          async ([methodID, a, b]) => void (await fetch("/wails/runtime", { method: "POST", headers: { "content-type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": "r84a", methodID, args: [a, b] } }) })),
          [MERGE, dup, keep] as const,
        );
      await nav(page, "Inbox");
      await page.locator(`#job-option-${merge ? keep : dup}`).click();
      await page.waitForTimeout(300);
      await detail(page).getByRole("button", { name: "Prepare application" }).click();
      await page.waitForTimeout(8000);
      console.log("calls", cfg.calls.join());
      await expect(page.getByRole("button", { name: "Regenerate CV" }), "the package that was written is shown").toBeEnabled();
    }, true);
  });
