import type { Browser, Locator, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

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

// Three switches show the stored value only, without a queue: until the answer to the first
// click is there the box is back at the old value, so a second click stores the same again.
const switches: { name: string; screen: string; box: (page: Page) => Locator }[] = [
  { name: "source", screen: "Sources", box: (p) => p.locator("main table:visible input[type=checkbox]").first() },
  { name: "extension", screen: "Settings", box: (p) => p.getByLabel(/Allow adding jobs from the extension/) },
  { name: "faithfulness check", screen: "Settings", box: (p) => p.getByLabel(/Also verify rewritten CV bullets/) },
  { name: "control: update check (useStoredValue)", screen: "Settings", box: (p) => p.getByLabel(/Check for a new version once a day/) },
];
for (const s of switches)
  for (const c of [
    { name: "control: one click", clicks: 1, gap: 0 },
    { name: "control: two clicks, 1 s between", clicks: 2, gap: 1000 },
    { name: "double click", clicks: 2, gap: 0 },
    { name: "two clicks, 120 ms between", clicks: 2, gap: 120 },
  ])
    test(`switch ${s.name}, ${c.name}`, async ({ browser }) => {
      await own(browser, async (page) => {
        await nav(page, s.screen);
        const box = s.box(page);
        await expect(box).toBeEnabled();
        await page.waitForTimeout(1200);
        const before = await box.isChecked();
        if (c.clicks === 2 && c.gap === 0) await box.dblclick();
        else
          for (let i = 0; i < c.clicks; i++) {
            if (i) await page.waitForTimeout(c.gap);
            await box.click();
          }
        await page.waitForTimeout(1500);
        await page.reload();
        await nav(page, s.screen);
        await page.waitForTimeout(1200);
        expect(await s.box(page).isChecked()).toBe(c.clicks === 1 ? !before : before);
      });
    });

// "Strengthen bullets": answers are kept when the dialog is closed, but not when another
// variant was looked at in between.
for (const change of [false, true])
  test(`strengthen answers after the dialog was closed${change ? ", variant switched and back" : ": control"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profile");
      const main = page.locator("main");
      const dlg = page.getByRole("dialog");
      const btn = main.getByRole("button", { name: /Strengthen/ });
      await btn.click();
      await dlg.locator("input[type=checkbox]").first().check();
      await dlg.getByRole("button", { name: /question/i }).click();
      await dlg.locator("textarea").first().fill("About 20 patients on every shift");
      await page.keyboard.press("Escape");
      await expect(dlg).toHaveCount(0);
      if (change) {
        await main.getByRole("button", { name: "New variant" }).click();
        await dlg.locator("input").fill("second");
        await dlg.getByRole("button", { name: "Create" }).click();
        await expect(dlg).toHaveCount(0);
        await page.waitForTimeout(500);
        await page.locator("select:visible").first().selectOption("main");
        await page.waitForTimeout(1000);
      }
      await btn.click();
      await page.waitForTimeout(700);
      expect(await dlg.locator("textarea").first().inputValue({ timeout: 700 }).catch(() => "")).toBe("About 20 patients on every shift");
    }, true);
  });

/** Calls a bound method as the page does. */
const call = (page: Page, methodID: number, args: unknown[]) =>
  page.evaluate(
    async ([methodID, args]) => (await fetch("/wails/runtime", { method: "POST", headers: { "content-type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": "r84b" + Math.random(), methodID, args } }) })).status,
    [methodID, args] as const,
  );
const SET_USER_STATE = 3845829865; // JobService.SetUserState
const UNHIDE = 636123286; // JobService.Unhide

// The confirmation names how many postings are sent (paid). The run then takes whatever the
// filter finds at that moment. A job that comes back stands for one a fetch brings.
for (const more of [false, true])
  test(`extract the list${more ? ", one more job since the question" : ": control"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      cfg.delay = 3000;
      await nav(page, "Inbox");
      await page.waitForTimeout(500);
      const ids = await page.locator("[id^=job-option-]").evaluateAll((l) => l.map((e) => Number(e.id.replace("job-option-", ""))));
      const yes = page.getByText(/will be sent to the selected provider/);
      const ask = async () => {
        await page.getByRole("button", { name: "Extract list" }).click();
        await expect(yes).toBeVisible();
        return Number((await yes.innerText()).match(/\d+/)![0]);
      };
      const all = await ask();
      let asked = all;
      let away = 0; // a job without a reading that is out of the list when the question is asked
      for (const id of more ? ids : []) {
        await call(page, SET_USER_STATE, [id, "hidden"]);
        await yes.locator("xpath=..").getByRole("button", { name: "Cancel" }).click();
        asked = await ask();
        if (asked < all) {
          away = id;
          break;
        }
        await call(page, UNHIDE, [id]);
      }
      expect(away > 0).toBe(more);
      if (more) await call(page, UNHIDE, [away]);
      await page.waitForTimeout(300);
      await yes.locator("xpath=..").getByRole("button").first().click();
      const msg = page.getByText(/queued/i).first();
      await expect(msg).toBeVisible();
      console.log("asked", asked, "|", await msg.innerText());
      expect(Number((await msg.innerText()).match(/\d+/)![0])).toBeLessThanOrEqual(asked);
    }, true);
  });

// The entries of the CV are switched with the same kind of box.
for (const dbl of [false, true])
  test(`CV entry ${dbl ? "double click" : "control: two clicks, 1 s between"}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await pkg(page);
      await page.waitForTimeout(1500);
      const box = page.locator("fieldset:visible input[type=checkbox]").first();
      const shown = page.locator("fieldset:visible label").first();
      const before = await box.isChecked();
      if (dbl) await shown.dblclick();
      else {
        await shown.click();
        await page.waitForTimeout(1000);
        await shown.click();
      }
      await page.waitForTimeout(1500);
      expect(await box.isChecked()).toBe(before);
    }, true);
  });

// Typed into a bullet, and at once another template / a new letter / the PDF.
for (const then of ["template", "regenerate letter", "switch tab"])
  test(`bullet typed, then ${then}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await pkg(page);
      await page.waitForTimeout(1500);
      const text = page.locator("[data-entries] textarea").first();
      await text.fill("My own sentence about the ward");
      if (then === "template") await page.locator("select:visible").filter({ hasText: "Modern" }).selectOption("modern");
      else {
        const tab = (n: string) => page.getByRole("tab", { name: n }).or(page.getByRole("button", { name: n, exact: true })).first();
        await tab("Cover letter").click();
        if (then !== "switch tab") {
          cfg.delay = 800;
          await page.locator("main button:visible").filter({ hasText: /^(Regenerate|Rewrite|Write again)/ }).last().click();
          await page.waitForTimeout(200);
          await tab("CV").click();
          await text.pressSequentially(" at night", { delay: 60 });
          await page.waitForTimeout(3500);
        }
      }
      await page.waitForTimeout(1500);
      await page.reload();
      await nav(page, "Applications");
      await page.locator("main").getByText("Draft").first().click();
      await expect(text).toHaveValue(then === "regenerate letter" ? /at night|My own/ : "My own sentence about the ward");
      console.log(then, "|", await text.inputValue());
    }, true);
  });

const LIST_JOBS = 285285733; // JobService.ListJobs
// Every key hits the row that is marked on the screen, also while slow lists come in, and
// none works behind a dialog. Nothing found here.
for (const slow of [0, 600])
  test(`inbox keys, lists take ${slow} ms`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.waitForTimeout(800);
      const marked = () => page.locator("[role=option][aria-selected=true]").getAttribute("id");
      await page.locator("[id^=job-option-]").first().click();
      await page.route("**/wails/**", async (r) => {
        if (slow && (r.request().postData() ?? "").includes(String(LIST_JOBS))) await new Promise((f) => setTimeout(f, slow));
        await r.continue().catch(() => {});
      });
      const all = await page.locator("[id^=job-option-]").evaluateAll((l) => l.map((e) => e.id));
      const gone: (string | null)[] = [];
      for (let i = 0; i < 3; i++) {
        await page.keyboard.press("j");
        await page.waitForTimeout(150);
        gone.push(await marked());
        await page.keyboard.press("h");
        await page.waitForTimeout(150);
      }
      await page.waitForTimeout(2500);
      const left = await page.locator("[id^=job-option-]").evaluateAll((l) => l.map((e) => e.id));
      expect(new Set(gone).size).toBe(3);
      expect(all.filter((x) => !left.includes(x)).sort()).toEqual([...gone].sort());
      await page.keyboard.press("?");
      await page.waitForTimeout(200);
      for (const k of ["h", "s", "j", "h"]) await page.keyboard.press(k);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(1500);
      expect(await page.locator("[id^=job-option-]").evaluateAll((l) => l.map((e) => e.id))).toEqual(left);
    });
  });
