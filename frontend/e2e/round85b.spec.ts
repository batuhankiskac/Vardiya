import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(60_000);

/** A page on its own data: the profile is saved here. */
async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(7000);
  try {
    await page.goto(app.url);
    await nav(page, "Profile");
    await page.getByRole("button", { name: /YAML/ }).click();
    await expect(page.getByLabel("profile.yaml")).toHaveValue(/languages:/);
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}

test("R85B-2 the raw tab does not save a profile whose second half it did not read", async ({ browser }) => {
  await own(browser, async (page) => {
    const box = page.getByLabel("profile.yaml");
    const save = page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true });
    const text = await box.inputValue();
    await box.fill(text.replace("\nexperience:", "\n---\nexperience:"));
    await page.waitForTimeout(500);
    if (await save.isEnabled()) await save.click();
    await page.waitForTimeout(500);
    // Either refused with a message, or kept: never saved without the work history.
    await expect(box).toHaveValue(/\nexperience:/);
  });
});

test("R85B-2 control: a misspelled key is refused, an ordinary edit is saved", async ({ browser }) => {
  await own(browser, async (page) => {
    const box = page.getByLabel("profile.yaml");
    const save = page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true });
    const text = await box.inputValue();
    await box.fill(text + "\nfoo_bar: 1\n");
    await expect(page.getByText(/unknown field "foo_bar"/)).toBeVisible();
    await expect(save).toBeDisabled();
    await box.fill("# my own note\n" + text);
    await save.click();
    await expect(save).toBeDisabled();
    await expect(box).toHaveValue(/# my own note[\s\S]*\nexperience:/);
  });
});
