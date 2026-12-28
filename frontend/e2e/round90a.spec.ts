import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>, lang = "en") {
  const app = await startApp(["-lang", lang]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}

const gpaField = async (page: Page) => {
  await nav(page, "Profil");
  await page.getByRole("button", { name: "Eğitim", exact: true }).click();
  return page.getByLabel("Not ortalaması").first();
};
// A comma put into the middle of a number moved the cursor to its end.
for (const sep of [".", ","]) {
  test(`the cursor stays behind "${sep}"`, async ({ browser }) => {
    await own(browser, async (page) => {
      const gpa = await gpaField(page);
      await gpa.fill("342");
      await gpa.press("Home");
      await gpa.press("ArrowRight");
      await page.keyboard.type(sep);
      expect(await gpa.evaluate((e: HTMLInputElement) => [e.value, e.selectionStart])).toEqual([`3${sep}42`, 2]);
    }, "tr");
  });
}
// A separator typed first over another number was dropped.
for (const typed of ["0,5", ",5"]) {
  test(`${typed} over 3.2`, async ({ browser }) => {
    await own(browser, async (page) => {
      const gpa = await gpaField(page);
      await gpa.fill("3.2");
      await gpa.press("ControlOrMeta+a");
      await page.keyboard.type(typed, { delay: 80 });
      expect(Number((await gpa.inputValue()).replace(",", "."))).toBe(0.5);
    }, "tr");
  });
}
// The fields for whole numbers still drop the comma: 1,5 months are 15.
for (const [typed, want] of [["1.5", "2"], ["1,5", "2"], ["1,25", "1"], ["12,55", "13"], ["6", "6"]]) {
  test(`months ${typed}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profil");
      await page.getByRole("button", { name: /^Tercih/ }).first().click();
      await page.getByLabel("Kariyer aşaması").first().selectOption({ label: "Öğrenciyim" });
      const m = page.getByLabel("Staj süresi en az (ay)");
      await m.fill("");
      await m.pressSequentially(typed, { delay: 50 });
      await m.press("Tab");
      await expect(m).toHaveValue(want);
    }, "tr");
  });
}
