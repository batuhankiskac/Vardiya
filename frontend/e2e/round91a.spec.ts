import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page) => Promise<void>, lang = "en") {
  const app = await startApp(["-lang", lang]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 700 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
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

// Pasted "3,42/4" is 3,42; typed, the digits behind the refused sign joined the number.
for (const [typed, want] of [["3,42", 3.42], ["3,42/4", 3.42], ["3,42 / 4", 3.42]] as const) {
  test(`GPA typed as ${typed}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profil");
      await page.getByRole("button", { name: "Eğitim", exact: true }).click();
      const gpa = page.getByLabel("Not ortalaması").first();
      await gpa.fill("");
      await gpa.pressSequentially(typed);
      expect(Number((await gpa.inputValue()).replace(",", "."))).toBe(want);
    }, "tr");
  });
}
for (const [typed, wrong] of [["3", "36"], ["3-6", "36"]]) {
  test(`months typed as ${typed}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profil");
      await page.getByRole("button", { name: /^Tercih/ }).first().click();
      await page.getByLabel("Kariyer aşaması").first().selectOption({ label: "Öğrenciyim" });
      const m = page.getByLabel("Staj süresi en az (ay)");
      await m.fill("");
      await m.pressSequentially(typed);
      await m.press("Tab");
      expect(await m.inputValue()).not.toBe(wrong);
    }, "tr");
  });
}

// The provider refuses: the bullets stay as they are, and so does the place the user reads.
for (const how of ["save", "regenerate"]) {
  test(`the page stays where the user scrolled to: ${how}`, async ({ browser }) => {
    await own(browser, async (page) => {
      const srv = await provider();
      try {
        await connect(page, srv.url);
        await pkg(page);
        const button = page.getByRole("button", { name: how === "save" ? "Save PDF" : "Regenerate CV", exact: true }); // control: Save PDF stands above the part that scrolls
        const top = () =>
          page.locator("[data-entries]").first().evaluate((e) => {
            let p: HTMLElement | null = e as HTMLElement;
            while (p && !(p.scrollHeight > p.clientHeight + 5 && getComputedStyle(p).overflowY !== "visible")) p = p.parentElement;
            return p?.scrollTop ?? -1;
          });
        cfg.fail = 401;
        cfg.delay = 700;
        await button.click();
        await page.locator("[data-entries]").first().hover();
        await page.mouse.wheel(0, 300);
        await expect.poll(top).toBeGreaterThan(100);
        await expect(button).toBeEnabled();
        await page.waitForTimeout(200);
        expect(await top()).toBeGreaterThan(100);
      } finally {
        cfg.fail = 0;
        cfg.delay = 0;
        srv.close();
      }
    });
  });
}
