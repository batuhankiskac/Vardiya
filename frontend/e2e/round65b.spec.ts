import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav, pkg, provider } from "./provider";

// Round 65, reviewer B: whole journeys. Every test starts its own app.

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

let prov: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (prov = await provider()));
test.afterAll(() => prov.close());
test.setTimeout(90_000);

const tab = (page: Page, name: string) =>
  page
    .getByRole("tab", { name: new RegExp("^" + name) })
    .or(page.getByRole("button", { name: new RegExp("^" + name) }))
    .filter({ visible: true })
    .first();
const answer = (page: Page, question: string) =>
  page.locator("section").filter({ has: page.getByRole("heading", { name: question, exact: true }) }).filter({ visible: true }).locator("textarea");
const notice = "İhbar süren ne kadar?";
const why = "Neden bu pozisyon?";

/** The stored form answers of the only package. */
function stored(data: string): Array<{ key: string; text: string; source: string }> {
  const db = new DatabaseSync(path.join(data, "vardiya.db"), { readOnly: true });
  try {
    const row = db.prepare("SELECT * FROM applications").get() as Record<string, unknown>;
    for (const v of Object.values(row)) {
      if (typeof v !== "string" || !v.includes('"notice_period"')) continue;
      const found = (o: any): any => (Array.isArray(o) ? (o.some((x) => x?.key === "notice_period") ? o : o.map(found).find(Boolean)) : o && typeof o === "object" ? Object.values(o).map(found).find(Boolean) : undefined);
      const list = found(JSON.parse(v));
      if (list) return list;
    }
    return [];
  } finally {
    db.close();
  }
}

/** A package made with "1 ay", then the profile says "2 ay" and the CV is written again. */
async function noticeChanged(page: Page, data: string, meanwhile?: () => Promise<void>) {
  await connect(page, prov.url);
  await pkg(page);
  await tab(page, "Form answers").click();
  await expect(answer(page, notice)).toHaveValue(/1 ay/); // control
  await meanwhile?.();
  await nav(page, "Profile");
  await page.getByRole("navigation", { name: /sections/i }).getByRole("button", { name: /raw yaml/i }).click();
  const yaml = page.getByLabel("profile.yaml");
  await expect(yaml).toHaveValue(/notice_period: 1 ay/);
  await yaml.fill((await yaml.inputValue()).replace("notice_period: 1 ay", "notice_period: 2 ay"));
  await page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).first().click();
  await expect.poll(() => readFileSync(path.join(data, "profile.yaml"), "utf8")).toContain("2 ay");
  await nav(page, "Applications");
  await tab(page, "CV").click();
  await page.getByRole("button", { name: "Regenerate CV" }).click();
  // Control: Go has taken the new notice period over.
  await expect.poll(() => stored(data).find((a) => a.key === "notice_period")?.text, { timeout: 20_000 }).toContain("2 ay");
  await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled();
  await tab(page, "Form answers").click();
}

test("R65B-1 control: opened again, the package shows the new notice period and keeps the user's text", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await noticeChanged(page, data, async () => {
      await answer(page, why).fill("My own words");
      await expect.poll(() => stored(data).find((a) => a.text === "My own words")?.source).toBe("user");
    });
    await expect(answer(page, why)).toHaveValue("My own words");
    await page.reload();
    await nav(page, "Applications");
    await pkg(page);
    await tab(page, "Form answers").click();
    await expect(answer(page, notice)).toHaveValue(/2 ay/);
    await expect(answer(page, why)).toHaveValue("My own words");
  });
});

test("R65B-1a the form answers show the notice period that rewriting the CV took over", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await noticeChanged(page, data);
    await expect(answer(page, notice)).toHaveValue(/2 ay/);
  });
});

test("R65B-1b editing one answer does not store the old notice period as the user's own", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await noticeChanged(page, data);
    await answer(page, why).fill("My own words");
    await expect.poll(() => stored(data).find((a) => a.text === "My own words")?.source).toBe("user");
    const n = stored(data).find((a) => a.key === "notice_period")!;
    expect(n.source).toBe("profile");
    expect(n.text).toContain("2 ay");
  });
});

test("R65B-2 the inbox shows the deadline the user set, as the tracker does", async ({ browser }) => {
  await own(browser, async (page) => {
    const detail = page.locator("[data-job-detail]");
    const shown = detail.locator("dt", { hasText: /^Application deadline/ }).locator("xpath=following-sibling::dd[1]");
    await nav(page, "Inbox");
    await page.getByRole("option", { name: /Servis Hem/ }).click();
    await expect(shown).toBeVisible(); // control: the posting's own date
    const before = (await shown.innerText()).trim();
    await nav(page, "Tracker");
    await page.locator("[data-job-id]").filter({ hasText: "Servis Hem" }).click();
    const dl = page.getByRole("group", { name: "Deadline" }).filter({ visible: true }).first();
    await dl.locator("select").nth(0).selectOption("20");
    await dl.locator("select").nth(1).selectOption("1");
    await page.getByRole("tab", { name: "Table" }).or(page.getByRole("button", { name: "Table" })).first().click();
    await expect(page.locator("tr").filter({ hasText: "Servis Hem" })).toContainText("20 Jan"); // control: the tracker
    await nav(page, "Inbox");
    await page.getByRole("option", { name: /Servis Hem/ }).click();
    expect(before).not.toContain("20 Jan");
    await expect(shown).toContainText("20 Jan");
  });
});
