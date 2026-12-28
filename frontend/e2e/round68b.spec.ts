import path from "node:path";
import { rmSync, writeFileSync } from "node:fs";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}

const main = (page: Page) => page.locator("main");
const openPackage = async (page: Page) => {
  await nav(page, "Inbox");
  await page.getByRole("option", { name: /Örnek Körfez/ }).click();
  await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
  await expect(page.getByRole("heading", { name: "Prepare application package" })).toBeVisible();
};
const said = {
  today: "Fill in your Profile first",
  package: "Your profile is empty",
  insights: "Your profile is empty",
};
const screens = {
  today: async (page: Page) => {
    await nav(page, "Today");
    await expect(main(page).getByRole("heading", { name: "New and matching" })).toBeVisible();
  },
  package: openPackage,
  insights: async (page: Page) => {
    await nav(page, "Insights");
    await expect(main(page).getByText("Jobs in scope")).toBeVisible();
  },
};

// A profile.yaml that cannot be read (a slip in an editor, a half synced file) holds
// all the user wrote. It is not empty, and the user must not be told to fill it in.
for (const c of [
  { name: "a damaged file", state: "damaged", empty: false },
  { name: "control: no file", state: "none", empty: true },
  { name: "control: a good file", state: "good", empty: false },
])
  for (const screen of ["today", "package", "insights"] as const)
    test(`R68B profile, ${screen}: ${c.name}`, async ({ browser }) => {
      await own(browser, async (page, data) => {
        const f = path.join(data, "profile.yaml");
        if (c.state === "damaged") writeFileSync(f, "basics:\n  name: [oops\n");
        if (c.state === "none") rmSync(f);
        await page.reload();
        await screens[screen](page);
        await page.waitForTimeout(500);
        await expect(main(page).getByText(said[screen])).toHaveCount(c.empty ? 1 : 0);
      });
    });

test("R68B control: the Profile screen tells that the file cannot be read", async ({ browser }) => {
  await own(browser, async (page, data) => {
    writeFileSync(path.join(data, "profile.yaml"), "basics:\n  name: [oops\n");
    await page.reload();
    await nav(page, "Profile");
    await expect(main(page).getByText("profile.yaml could not be read").filter({ visible: true })).toBeVisible();
  });
});

// The fields of the form answers are all called "Empty: write your own answer.", also
// when they are filled: a screen reader does not say which question it is.
test("R68B form answers: every field has the name of its question", async ({ browser }) => {
  await own(browser, async (page) => {
    await openPackage(page);
    await main(page).getByRole("button", { name: /without AI/ }).click();
    await page.getByRole("tab", { name: "Form answers" }).click();
    const questions = await main(page).locator("section:has(textarea):visible > div h3:visible").allTextContents();
    expect(questions.length).toBeGreaterThan(3);
    await expect(main(page).getByRole("textbox")).toHaveCount(questions.length); // control
    for (const q of questions) await expect.soft(main(page).getByRole("textbox", { name: q })).toHaveCount(1);
  });
});
