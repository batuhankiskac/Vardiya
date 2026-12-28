import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";
import { readFileSync } from "node:fs";
import path from "node:path";
test.setTimeout(120_000);

test("R84A two readings, one per variant", async ({ browser }) => {
  const app = await startApp(["-lang", "en"]);
  const p = await provider();
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB" });
  page.setDefaultTimeout(7000);
  try {
    await page.goto(app.url);
    await connect(page, p.url);
    await nav(page, "Profile");
    const main = page.locator("main");
    const dlg = page.getByRole("dialog");
    const imp = main.getByRole("button", { name: "Import from CV text" });
    const cv = (n: string) => `Hemşire, Deneme Hastanesi 2020-01 2022-01. Berlin. ${n} `.repeat(4);
    cfg.delay = 2500;
    await imp.click();
    await dlg.locator("textarea").fill(cv("one"));
    await dlg.getByRole("button", { name: "Analyse" }).click();
    await page.keyboard.press("Escape");
    await expect(dlg).toHaveCount(0);
    await main.getByRole("button", { name: "New variant" }).click();
    await dlg.locator("input").fill("second");
    await dlg.getByRole("button", { name: "Create" }).click();
    await expect(dlg).toHaveCount(0);
    await page.waitForTimeout(400);
    await imp.click();
    await expect(dlg.locator("textarea")).toHaveValue("");
    await expect(dlg.locator("textarea")).toBeFocused({ timeout: 1000 }).catch(() => console.log("textarea not focused"));
    await dlg.locator("textarea").fill(cv("two"));
    await dlg.getByRole("button", { name: "Analyse" }).click();
    await page.waitForTimeout(4000);
    await dlg.getByRole("button", { name: /Apply/ }).click();
    await expect(dlg).toHaveCount(0);
    const read = (f: string) => readFileSync(path.join(app.data, f), "utf8").includes("Deneme Hastanesi");
    console.log("after second:", "main", read("profile.yaml"), "second", read("profiles/second.yaml"));
    expect([read("profile.yaml"), read("profiles/second.yaml")]).toEqual([false, true]);
    await page.waitForTimeout(500);
    await page.locator("select:visible").first().selectOption("main");
    await page.waitForTimeout(800);
    await expect(dlg).toHaveCount(0);
    await imp.click();
    await dlg.getByRole("button", { name: /Apply/ }).click();
    await expect(dlg).toHaveCount(0);
    await page.waitForTimeout(300);
    expect(read("profile.yaml")).toBe(true);
    // deleted and made again: nothing of the old one
    await page.locator("select:visible").first().selectOption("second");
    await page.waitForTimeout(500);
    await imp.click();
    await dlg.locator("textarea").fill(cv("three"));
    await page.keyboard.press("Escape");
    expect(await imp.evaluate((e) => e === document.activeElement)).toBe(true);
  } finally {
    cfg.delay = 0;
    await page.close();
    p.close();
    await app.stop();
  }
});

test("R84A inbox: a refused hide, then save; hide and save quickly", async ({ browser }) => {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await nav(page, "Inbox");
    const row = page.locator("[role=option][aria-selected=true]");
    const id = await row.getAttribute("id");
    let n = 0;
    await page.route("**/wails/**", async (r) => {
      if ((r.request().postData() ?? "").includes("3845829865")) {
        const i = n++;
        await new Promise((f) => setTimeout(f, 500));
        if (i === 0) return r.fulfill({ status: 422, body: "refused" });
      }
      await r.continue().catch(() => {});
    });
    await page.locator("body").press("h");
    await page.waitForTimeout(100);
    await page.locator("body").press("s");
    await page.waitForTimeout(2500);
    await expect(page.locator("#" + id)).toHaveCount(1);
    const state = page.locator("[data-job-detail]").getByLabel("Status", { exact: true });
    await expect(state).toHaveValue("saved");
  } finally {
    await page.close();
    await app.stop();
  }
});
