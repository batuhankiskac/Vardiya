import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav, provider } from "./provider";

test.setTimeout(120_000);

async function own(browser: Browser, body: (page: Page) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const ai = await provider();
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await connect(page, ai.url);
    await body(page);
  } finally {
    await page.close();
    ai.close();
    await app.stop();
  }
}
const NOTE = "I grew up beside this hospital";
const note = (page: Page) => page.getByLabel(/^Your motivation note/).filter({ visible: true });
const letterTab = (page: Page) => page.getByRole("tab", { name: /^Cover letter/ }).click();

// The motivation note is the user's own sentence for the cover letter. Where it was typed
// before the package was made it is there again in the tab of the letter.
for (const c of [
  { name: "Prepare without AI", button: "Prepare without AI" },
  { name: "control: Create package", button: "Create package" },
])
  test(`R77B the motivation note is kept: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
      await note(page).fill(NOTE);
      await page.getByRole("button", { name: c.button }).click();
      await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
      await letterTab(page);
      await expect(note(page)).toHaveValue(NOTE);
    });
  });

// In the package the letter and the answers save themselves; the note above the letter does not.
for (const c of [
  { name: "the note", field: note, text: NOTE },
  { name: "control: the letter", field: (p: Page) => p.getByPlaceholder("No cover letter yet.").filter({ visible: true }), text: "My own letter" },
])
  test(`R77B typed in the tab of the letter, then back to the list: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Inbox");
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
      await page.getByRole("button", { name: "Create package" }).click();
      await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
      await letterTab(page);
      await c.field(page).fill(c.text);
      await page.waitForTimeout(1500);
      await page.getByTitle("Back to the application list").click();
      await page.getByRole("button", { name: /Yoğun Bakım Hemşiresi/ }).filter({ visible: true }).click();
      await letterTab(page);
      await expect(c.field(page)).toHaveValue(c.text);
    });
  });
