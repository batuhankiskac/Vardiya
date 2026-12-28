import { appendFileSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(150_000);
async function own(browser: Browser, body: (page: Page, file: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, path.join(app.data, "profile.yaml"));
  } finally {
    await page.close();
    await app.stop();
  }
}
const tab = (page: Page, name: RegExp) => page.getByRole("navigation", { name: "Profile sections" }).or(page.locator("nav")).getByRole("button", { name }).filter({ visible: true }).first();
const editor = (page: Page) => page.getByRole("textbox", { name: "profile.yaml" });
const save = (page: Page) => page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true });
async function openYaml(page: Page) {
  await nav(page, "Profile");
  await page.waitForTimeout(800);
  await tab(page, /YAML/).click();
  await expect(editor(page)).not.toHaveValue("");
  await page.waitForTimeout(600);
}
async function type(page: Page, text: string) {
  await editor(page).fill(text);
  await page.waitForTimeout(700);
}

// `written` is compared letter by letter with the text of the file, so text that says the
// same leaves "Unsaved" and Save on, and the variant list, import and translation off.
for (const c of [
  { name: "a comment below a nested list, a letter typed and taken back", nested: true, blank: false, want: false },
  { name: "an empty line at the end, seen from another tab", nested: false, blank: true, want: false },
  { name: "control: a letter typed and taken back", nested: false, blank: false, want: false },
  { name: "control: a comment added", nested: false, blank: false, add: true, want: true },
])
  test(`R76A nothing changed, Save is off: ${c.name}`, async ({ browser }) => {
    await own(browser, async (page, file) => {
      if (c.nested) {
        writeFileSync(file, "basics:\n  name: Ada\n  email: ada@example.com\nprojects:\n  - id: p\n    name: A\n    bullets:\n      - id: b1\n        text: x\n        tech:\n          - Go\n          - C\n        # add Rust\n\n      - id: b2\n        text: y\n");
        await page.reload();
      }
      await openYaml(page);
      await expect(save(page)).toBeDisabled();
      const text = await editor(page).inputValue();
      if (c.nested) expect(text).toContain("# add Rust");
      await type(page, text + "\n# x\n");
      await expect(save(page)).toBeEnabled();
      if (!c.add) await type(page, c.blank ? text + "\n" : text);
      await tab(page, /^(Contact|Basics|Personal|About)/).click();
      await page.waitForTimeout(700);
      if (c.want) await expect(save(page)).toBeEnabled();
      else await expect(save(page)).toBeDisabled({ timeout: 2000 });
    });
  });

// Paths through `written` that lose or keep a comment.
test("R76A control: a comment typed, then saved from another tab", async ({ browser }) => {
  await own(browser, async (page, file) => {
    appendFileSync(file, "\n# OLD\n");
    await page.reload();
    await openYaml(page);
    const text = await editor(page).inputValue();
    await type(page, text.replace(/.*# OLD.*\n?/, "").replace(/^  name: .*/m, "$& # NOTE"));
    await tab(page, /^(Contact|Basics|Personal|About)/).click();
    await page.waitForTimeout(700);
    await save(page).click();
    await expect.poll(() => readFileSync(file, "utf8")).toContain("# NOTE");
    expect(readFileSync(file, "utf8")).not.toContain("# OLD");
    await page.waitForTimeout(600);
    await expect(save(page)).toBeDisabled();
  });
});
test("R76A control: a broken file repaired in the raw tab", async ({ browser }) => {
  await own(browser, async (page, file) => {
    const good = readFileSync(file, "utf8");
    writeFileSync(file, good + "\n# MINE\nfoo: [\n");
    await page.reload();
    await nav(page, "Profile");
    await page.waitForTimeout(800);
    await expect(save(page)).toBeDisabled();
    await type(page, good + "\n# MINE\n");
    await save(page).click();
    await expect.poll(() => readFileSync(file, "utf8")).not.toContain("foo:");
    expect(readFileSync(file, "utf8")).toContain("# MINE");
    await page.waitForTimeout(600);
    await expect(save(page)).toBeDisabled();
    await expect(tab(page, /^(Contact|Basics|Personal|About)/)).toBeEnabled();
  });
});
test("R76A control: a comment written into the file by another program is shown", async ({ browser }) => {
  await own(browser, async (page, file) => {
    await openYaml(page);
    appendFileSync(file, "\n# OUTSIDE\n");
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expect(editor(page)).toHaveValue(/# OUTSIDE/);
    await expect(save(page)).toBeDisabled();
  });
});
