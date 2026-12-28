import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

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
const SET_USER_STATE = "3845829865"; // JobService.SetUserState

// "Strengthen bullets" is writing for one variant while the user looks at another, whose
// bullets read differently. The answers and the suggestion belong to the first.
for (const c of [
  { name: "control: dialog closed", go: false, other: false },
  { name: "control: another variant with the same bullets", go: true, other: false },
  { name: "another variant with other bullets", go: true, other: true },
])
  test(`R85A-strengthen ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await nav(page, "Profile");
      const main = page.locator("main");
      const dlg = page.getByRole("dialog");
      const btn = main.getByRole("button", { name: /Strengthen/ });
      const variant = page.locator("select:visible").first();
      await main.getByRole("button", { name: "New variant" }).click();
      await dlg.locator("input").fill("second");
      await dlg.getByRole("button", { name: "Create" }).click();
      await expect(dlg).toHaveCount(0);
      await page.waitForTimeout(500);
      await variant.selectOption("main");
      await page.waitForTimeout(700);
      if (c.other) {
        const f = path.join(data, "profiles", "second.yaml");
        const was = readFileSync(f, "utf8");
        const now = was.replace(/^(\s*(?:- )?text: )["']?(.*?)["']?$/gm, '$1"Another wording"');
        expect(now).not.toBe(was);
        writeFileSync(f, now);
      }
      await btn.click();
      await dlg.locator("input[type=checkbox]").first().check();
      await dlg.getByRole("button", { name: /question/i }).click();
      await dlg.locator("textarea").first().fill("About 20 patients on every shift");
      cfg.delay = 2500;
      await dlg.getByRole("button", { name: /Write|suggest/i }).click();
      await page.keyboard.press("Escape");
      await expect(dlg).toHaveCount(0);
      if (c.go) await variant.selectOption("second");
      await page.waitForTimeout(4500);
      if (c.go) await variant.selectOption("main");
      await page.waitForTimeout(1000);
      await btn.click();
      await page.waitForTimeout(700);
      const text = await dlg.innerText();
      const kept = await dlg.locator("textarea").first().inputValue({ timeout: 700 }).catch(() => "");
      console.log(c.name, "|", kept, "|", text.slice(0, 160).replace(/\n/g, " / "));
      expect(kept, "the suggestion that was paid for").toBe("Model bullet");
    }, true);
  });

// A state is being stored while the user searches: the counts beside the list.
for (const slow of [0, 1500])
  test(`R85A-counts ${slow ? "the state takes 1.5 s" : "control: stored at once"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "All", exact: true }).first().click();
      await page.waitForTimeout(600);
      const panel = page.locator("[data-filter-panel], aside, div").filter({ has: page.getByText("Company", { exact: true }) }).last().locator("xpath=..");
      const counts = async () => (await panel.innerText()).replace(/\s+/g, " ");
      await page.route("**/wails/**", async (r) => {
        if (slow && (r.request().postData() ?? "").includes(SET_USER_STATE)) await new Promise((f) => setTimeout(f, slow));
        await r.continue().catch(() => {});
      });
      const all = await counts();
      await page.locator("body").press("s");
      await page.waitForTimeout(200);
      await page.getByPlaceholder(/search/i).first().fill("Örnek Körfez");
      await page.waitForTimeout(800);
      const narrow = await counts();
      expect(narrow).not.toBe(all);
      await page.waitForTimeout(2500);
      console.log("ALL", all.slice(0, 300), "\nNARROW", narrow.slice(0, 200), "\nLATER", (await counts()).slice(0, 300));
      expect(await counts()).toBe(narrow);
    });
  });

// The list shows only saved jobs; the star of one is taken back and it leaves the list. Meanwhile the user goes back to all.
for (const slow of [0, 1500])
  test(`R85A-row ${slow ? "the state takes 1.5 s" : "control: stored at once"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "All", exact: true }).first().click();
      const state = page.locator("select:visible").filter({ has: page.locator("option[value=saved]") }).filter({ hasNot: page.locator("option[value=rejected]") }).first();
      await page.waitForTimeout(500);
      await page.locator("body").press("s");
      await page.waitForTimeout(500);
      await state.selectOption("saved");
      await page.waitForTimeout(700);
      const id = await page.locator("[role=option][aria-selected=true]").getAttribute("id");
      await page.route("**/wails/**", async (r) => {
        if (slow && (r.request().postData() ?? "").includes(SET_USER_STATE)) await new Promise((f) => setTimeout(f, slow));
        await r.continue().catch(() => {});
      });
      await page.locator("body").press("s");
      await page.waitForTimeout(slow ? 200 : 600);
      await state.selectOption("");
      await page.waitForTimeout(800);
      await expect(page.locator("#" + id)).toHaveCount(1);
      await page.waitForTimeout(2500);
      await expect(page.locator("#" + id), "the job is one of all").toHaveCount(1);
    });
  });

const SET_USER_FIELD = "704574728"; // JobService.SetUserField
const detail = (page: Page) => page.locator("[data-job-detail]");
const list = (page: Page, name: string) => detail(page).getByLabel(name, { exact: true }).last();
const shown = async (page: Page) => [await list(page, "Year").inputValue(), await list(page, "Month").inputValue(), await list(page, "Day").inputValue()].join("-");
for (const c of [
  { name: "refused after a good one", days: ["09", "11"], bad: 1, want: "2027-06-09" },
  { name: "there and back, then refused", days: ["09", "05", "11"], bad: 2, want: "2027-06-05" },
  { name: "good after a refused one", days: ["09", "11"], bad: 0, want: "2027-06-11" },
  { name: "half chosen after a save", days: ["09", ""], bad: 9, want: "2027-06-" },
])
  test(`R85A-date ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await detail(page).getByTitle("Correct the extracted fields by hand").click();
      await list(page, "Day").selectOption("05");
      await list(page, "Month").selectOption("06");
      await list(page, "Year").selectOption("2027");
      await page.waitForTimeout(1200);
      let n = 0;
      await page.route("**/wails/**", async (r) => {
        if ((r.request().postData() ?? "").includes(SET_USER_FIELD) && n++ === c.bad) return r.fulfill({ status: 422, body: "refused" });
        await r.continue().catch(() => {});
      });
      for (const d of c.days) await list(page, "Day").selectOption(d);
      await page.waitForTimeout(2000);
      expect(await shown(page)).toBe(c.want);
    });
  });
