import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(60_000);
async function gpaField(browser: Browser, body: (page: Page, gpa: ReturnType<Page["locator"]>) => Promise<void>) {
  const app = await startApp(["-lang", "tr"]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 700 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await nav(page, "Profil");
    await page.getByRole("button", { name: "Eğitim", exact: true }).click();
    await body(page, page.getByLabel("Not ortalaması").first());
  } finally {
    await ctx.close();
    await app.stop();
  }
}

// A refused sign must not cost what stands in the field.
for (const [name, start, keys, want] of [
  ["control: a letter at the front", "3,42", ["Home", "x"], "3,42"],
  ["control: a sign at the end", "3,42", ["End", "-"], "3,42"],
  ["a minus at the front", "3,42", ["Home", "-"], "3,42"],
  ["a minus between the digits", "3,42", ["Home", "ArrowRight", "ArrowRight", "-"], "3,42"],
] as const) {
  test(`sign refused: ${name}`, async ({ browser }) => {
    await gpaField(browser, async (_, gpa) => {
      await gpa.fill(start);
      for (const k of keys) await gpa.press(k);
      expect(await gpa.inputValue()).toBe(want);
    });
  });
}

// Behind a refused sign the field was closed for good to who types the number anew.
for (const [name, first, again] of [
  ["control: no sign before", "3", "3,5"],
  ["control: another first digit", "3/4", "2,5"],
  ["the same first digit", "3/4", "3,5"],
] as const) {
  test(`typed anew: ${name}`, async ({ browser }) => {
    await gpaField(browser, async (_, gpa) => {
      await gpa.fill("");
      await gpa.pressSequentially(first);
      await gpa.press("ControlOrMeta+a");
      await gpa.pressSequentially(again);
      expect(await gpa.inputValue()).toBe(again);
    });
  });
}
