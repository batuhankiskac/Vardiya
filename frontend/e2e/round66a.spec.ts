import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

// Round 66, reviewer A: "Regenerate" without a provider promises that written text stays.

async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
test.setTimeout(90_000);

const why = "Neden bu pozisyon?";
const answer = (page: Page, question: string) =>
  page.locator("section").filter({ has: page.getByRole("heading", { name: question, exact: true }) }).filter({ visible: true }).locator("textarea");

function storedHas(data: string, text: string) {
  const db = new DatabaseSync(path.join(data, "vardiya.db"), { readOnly: true });
  try {
    return JSON.stringify(db.prepare("SELECT * FROM applications").all()).includes(text);
  } finally {
    db.close();
  }
}

async function localPackage(page: Page) {
  await nav(page, "Inbox");
  await page.getByRole("option", { name: /Örnek Körfez/ }).click();
  await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
  await page.getByRole("button", { name: "Prepare without AI" }).click();
  await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
  await page.getByRole("tab", { name: /^Form answers/ }).or(page.getByRole("button", { name: /^Form answers/ })).first().click();
}

for (const [name, wait] of [["control: after the autosave", 1500], ["right after typing", 0]] as const) {
  test(`R66A-6 text stays when the answers are regenerated without a provider, ${name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await localPackage(page);
      await answer(page, why).fill("My own words");
      await page.waitForTimeout(wait);
      await page.getByRole("button", { name: /^(Regenerate|Rewrite|Write again|Generate again)/ }).filter({ visible: true }).first().click();
      await page.waitForTimeout(2500);
      await expect(answer(page, why)).toHaveValue("My own words");
      expect(storedHas(data, "My own words")).toBe(true);
    });
  });
}
