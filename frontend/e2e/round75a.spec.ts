import { appendFileSync, readFileSync } from "node:fs";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(150_000);
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
const tab = (page: Page, name: string | RegExp) => page.getByRole("tab", { name }).or(page.getByRole("button", { name })).filter({ visible: true }).first();
const editor = (page: Page) => page.getByRole("textbox", { name: "profile.yaml" });
const save = (page: Page) => page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true });
async function openYaml(page: Page) {
  await nav(page, "Profile");
  await page.waitForTimeout(800);
  await tab(page, /YAML/).click();
  await expect(editor(page)).not.toHaveValue("");
  await page.waitForTimeout(600);
}

// Comments in profile.yaml are kept since round 74, but in the raw YAML tab a change of
// nothing but a comment is no change for the page.
for (const c of [
  { name: "a comment added", edit: (s: string) => s + "\n# NOTE\n", has: true },
  { name: "a comment taken out", edit: (s: string) => s.replace(/.*# OLD.*\n?/, ""), has: false },
  { name: "control: a comment and a value", edit: (s: string) => s.replace(/^  name: .*/m, "  name: Yeni Ad") + "\n# NOTE\n", has: true },
])
  test(`R75A the raw YAML tab saves ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      const file = path.join(data, "profile.yaml");
      appendFileSync(file, "\n# OLD\n");
      await page.reload();
      await openYaml(page);
      const text = await editor(page).inputValue();
      expect(text).toContain("# OLD");
      await editor(page).fill(c.edit(text));
      await page.waitForTimeout(800);
      await expect(save(page)).toBeEnabled({ timeout: 2000 });
      await save(page).click();
      await expect.poll(() => readFileSync(file, "utf8").includes(c.has ? "# NOTE" : "# OLD")).toBe(c.has);
    });
  });

// Text typed in the raw tab goes with the draft to the other tabs and back.
for (const c of [
  { name: "a comment", find: "# NOTE" },
  { name: "control: a value", find: "Yeni Ad" },
])
  test(`R75A another tab and back keeps ${c.name}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await openYaml(page);
      const text = await editor(page).inputValue();
      await editor(page).fill(text.replace(/^  name: .*/m, "  name: Yeni Ad # NOTE"));
      await page.waitForTimeout(800);
      await tab(page, /^(Contact|Basics|Personal|About)/).click();
      await page.waitForTimeout(500);
      await tab(page, /YAML/).click();
      await page.waitForTimeout(800);
      expect(await editor(page).inputValue()).toContain(c.find);
    });
  });
