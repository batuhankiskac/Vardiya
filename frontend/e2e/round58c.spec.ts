import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

/** Makes the package of the nursing job without a provider and the plain-text CV on its export tab. */
async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await nav(page, "Inbox");
    await page.getByRole("option", { name: /Örnek Körfez/ }).click();
    await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
    await page.getByRole("button", { name: /without AI/ }).click();
    await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
    await page.getByRole("tab", { name: "Export" }).or(page.getByRole("button", { name: "Export", exact: true })).first().click();
    await section(page).getByRole("button", { name: "Create" }).click();
    await expect(plain(page)).toHaveValue(/EXPERIENCE|DENEYİM/);
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}
const section = (page: Page) => page.locator("section").filter({ has: page.getByRole("heading", { name: /^Plain-text/ }) }).filter({ visible: true });
const plain = (page: Page) => section(page).locator("textarea");
async function edit(page: Page, part: RegExp, label: RegExp, value: string) {
  await nav(page, "Profile");
  await page.getByRole("button", { name: part }).filter({ visible: true }).first().click();
  await page.getByLabel(label).filter({ visible: true }).first().fill(value);
  await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).first().click();
  await expect(page.getByText(/^Saved/).filter({ visible: true }).first()).toBeVisible();
  await nav(page, "Applications");
  await expect(page.getByRole("button", { name: "Save PDF" })).toBeVisible();
  await page.waitForTimeout(700); // the package is read again on the way back
}

test("control: a new notice period in the profile clears the plain-text CV", async ({ browser }) => {
  await own(browser, async (page) => {
    await edit(page, /^Preferences/, /^Notice period/, "9 weeks");
    await expect(plain(page)).toHaveCount(0);
  });
});

test("the plain-text CV does not keep the old phone number after a visit to the profile", async ({ browser }) => {
  await own(browser, async (page) => {
    await edit(page, /^Basics|^Contact|^Personal/, /^Phone/, "+90 555 111 22 33");
    const text = (await plain(page).count()) ? await plain(page).inputValue() : "";
    if (text) {
      await section(page).getByRole("button", { name: "Refresh" }).click(); // control: the CV itself has the new number
      await expect(plain(page)).toHaveValue(/555 111 22 33/);
    }
    expect(text === "" || text.includes("555 111 22 33"), "text offered for copying:\n" + text.slice(0, 160)).toBe(true);
  });
});
