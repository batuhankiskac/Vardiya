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

/** The nth request of a method (from 0) waits this long before it reaches the app. */
async function hold(page: Page, id: number, delay: (n: number) => number) {
  let n = 0;
  await page.route("**/wails/**", async (r) => {
    if ((r.request().postData() ?? "").includes(String(id))) await new Promise((f) => setTimeout(f, delay(n++)));
    await r.continue().catch(() => {});
  });
}
const SET_USER_FIELD = 704574728; // JobService.SetUserField
const MERGE = 3441287665; // QualityService.Merge

// The deadline in the inbox is stored at every change of its three lists, without a queue,
// and an answer to an older save puts the older day back into the list.
for (const c of [
  { name: "control: saved at once", delay: () => 0, gap: 150 },
  { name: "control: slow saves, one key after each", delay: () => 400, gap: 1500 },
  { name: "every save takes 0.4 s", delay: () => 400, gap: 150 },
  { name: "the first save is stored last", delay: (n: number) => (n === 0 ? 1500 : 0), gap: 150 },
])
  test(`deadline picked with the arrow keys, ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      const d = page.locator("[data-job-detail]");
      const edit = d.getByTitle("Correct the extracted fields by hand");
      await edit.click();
      const list = (name: string) => d.getByLabel(name, { exact: true }).last();
      await list("Day").selectOption("05");
      await list("Month").selectOption("06");
      await list("Year").selectOption("2027");
      await page.waitForTimeout(1500);
      await hold(page, SET_USER_FIELD, c.delay);
      await list("Day").focus();
      for (let i = 0; i < 5; i++) {
        await page.keyboard.press("ArrowDown");
        await page.waitForTimeout(c.gap);
      }
      await page.waitForTimeout(3000);
      await page.reload();
      await nav(page, "Inbox");
      await edit.click();
      expect(await list("Day").inputValue(), "5 June and five times down").toBe("10");
    });
  });

// While the package of a job is being written, the user merges that job into another copy in
// the inbox (Merge is called directly here, as its button does). The package goes to the
// kept job, but the screen keeps saving under the old id.
for (const merge of [false, true])
  test(`letter edited after the package was written${merge ? ", job merged meanwhile" : ": control"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      const open = async (row: ReturnType<Page["locator"]>) => {
        await row.click();
        return Number((await page.locator("[role=option][aria-selected=true]").getAttribute("id"))!.replace("job-option-", ""));
      };
      const rows = page.locator("[id^=job-option-]");
      const keep = await open(rows.filter({ hasNotText: "Örnek Körfez" }).first());
      const dup = await open(rows.filter({ hasText: "Örnek Körfez" }).first());
      await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
      cfg.delay = 700;
      await page.getByRole("button", { name: "Create package" }).click();
      await page.waitForTimeout(300);
      if (merge) {
        const status = await page.evaluate(
          async ([methodID, a, b]) => (await fetch("/wails/runtime", { method: "POST", headers: { "content-type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": "r83b", methodID, args: [a, b] } }) })).status,
          [MERGE, dup, keep] as const,
        );
        expect(status).toBe(200);
      }
      cfg.delay = 0;
      await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled({ timeout: 20000 });
      const letter = async () => {
        await page.getByRole("tab", { name: "Cover letter" }).or(page.getByRole("button", { name: "Cover letter" })).first().click();
        return page.locator("main textarea:visible").first();
      };
      const mine = "My own words for this hospital";
      await (await letter()).fill(mine);
      await page.waitForTimeout(2000);
      await expect.soft(page.getByText("not found", { exact: true })).toHaveCount(0);
      await page.reload();
      await nav(page, "Applications");
      await page.locator("main").getByText("Draft").first().click();
      await expect(await letter()).toHaveValue(mine);
    }, true);
  });

// A CV is read by the model (paid), the dialog closed meanwhile. It is kept for the next
// opening, but not when the variant was switched in between and back again.
for (const change of [false, true])
  test(`CV proposal after the dialog was closed${change ? ", variant switched and back" : ": control"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profile");
      const main = page.locator("main");
      const dlg = page.getByRole("dialog");
      const imp = main.getByRole("button", { name: "Import from CV text" });
      await imp.click();
      cfg.delay = 1500;
      await dlg.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01. Berlin. ".repeat(4));
      await dlg.getByRole("button", { name: "Analyse" }).click();
      await page.waitForTimeout(300);
      await page.keyboard.press("Escape");
      await expect(dlg).toHaveCount(0);
      if (change) {
        await main.getByRole("button", { name: "New variant" }).click();
        await dlg.locator("input").fill("second");
        await dlg.getByRole("button", { name: "Create" }).click();
        await expect(dlg).toHaveCount(0);
        await page.waitForTimeout(500);
        await page.locator("select:visible").first().selectOption("main");
      }
      await page.waitForTimeout(3000);
      await imp.click();
      await page.waitForTimeout(500);
      const text = await dlg.locator("textarea").inputValue({ timeout: 500 }).catch(() => "");
      expect(text !== "" || (await dlg.getByRole("button", { name: "Back" }).count()) > 0, "the proposal or at least the pasted CV").toBe(true);
    }, true);
  });
