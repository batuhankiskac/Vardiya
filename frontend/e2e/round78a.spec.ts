import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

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
    cfg.fail = 0;
    cfg.delay = 0;
    await page.close();
    ai.close();
    await app.stop();
  }
}
const note = (page: Page) => page.getByLabel(/^Your motivation note/).filter({ visible: true });
const text = (page: Page) => page.getByPlaceholder("No cover letter yet.").filter({ visible: true });
const letterTab = (page: Page) => page.getByRole("tab", { name: /^Cover letter/ }).click();
const reopen = async (page: Page) => {
  await page.getByTitle("Back to the application list").click();
  await page.waitForTimeout(700); // the list needs a moment, as for a person
  await page.getByRole("button", { name: /Yoğun Bakım Hemşiresi/ }).filter({ visible: true }).click();
  await letterTab(page);
};

// Round 78, reviewer A: note and letter in the two autosave slots.
test("R78A letter and note typed at once, left within the delay", async ({ browser }) => {
  await own(browser, async (page) => {
    await pkg(page);
    await letterTab(page);
    await text(page).fill("My own letter");
    await note(page).fill("My own note");
    await reopen(page);
    await expect(text(page)).toHaveValue("My own letter");
    await expect(note(page)).toHaveValue("My own note");
    await expect(page.getByText(/^edited( by hand)?$/i).filter({ visible: true })).toBeVisible();
  });
});

test("R78A letter and note typed at once, both saved by the delay", async ({ browser }) => {
  await own(browser, async (page) => {
    await pkg(page);
    await letterTab(page);
    await text(page).fill("My own letter");
    await note(page).fill("My own note");
    await page.waitForTimeout(1800);
    await expect(page.getByText(/^edited( by hand)?$/i).filter({ visible: true })).toBeVisible();
    await reopen(page);
    await expect(text(page)).toHaveValue("My own letter");
    await expect(note(page)).toHaveValue("My own note");
  });
});

for (const c of [
  { name: "the provider refuses", fail: 401, letter: /^Model letter/ },
  { name: "the provider answers slowly", fail: 0, letter: /^Model letter/ },
])
  test(`R78A note typed, then rewritten at once: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await pkg(page);
      await letterTab(page);
      cfg.fail = c.fail;
      cfg.delay = 1500;
      await note(page).fill("My own note");
      await page.getByRole("button", { name: /^Rewrite/ }).filter({ visible: true }).click();
      await page.waitForTimeout(4000);
      await expect(note(page)).toHaveValue("My own note");
      await expect(text(page)).toHaveValue(c.letter);
      await reopen(page);
      await expect(note(page)).toHaveValue("My own note");
      await expect(text(page)).toHaveValue(c.letter);
    });
  });
