/** Bug hunt round 93, reviewer B: the open job during a fetch. Boards answer from a local server (r93bkit.ts). */
import { test, expect, type Browser, type Page } from "@playwright/test";
import { board, boards, fetched, sql, start, svc } from "./r93bkit";
import { connect, nav, provider } from "./provider";

test.setTimeout(90_000);
let b: Awaited<ReturnType<typeof boards>>;
test.beforeAll(async () => void (b = await boards()));
test.afterAll(() => b.close());

/** The inbox with "Ward Nurse" of a board open in the detail. */
async function open(browser: Browser, run: (page: Page, slug: string, data: string) => Promise<void>, llm = "") {
  const app = await start(b);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    const page = await ctx.newPage();
    page.setDefaultTimeout(8000);
    await page.goto(app.url);
    if (llm) await connect(page, llm);
    board.acme = { jobs: [{ id: 1, title: "Ward Nurse", city: "Izmir, Turkey", text: "Day shifts on the ward." }, { id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
    const slug = await svc(page, "SourceService.AddCompany", "Acme Clinic", "greenhouse", "acme", "");
    await fetched(page, slug);
    await nav(page, "Inbox");
    await page.getByRole("button", { name: "All", exact: true }).click();
    await page.getByText("Ward Nurse", { exact: true }).filter({ visible: true }).first().click();
    await expect(page.getByRole("heading", { name: "Ward Nurse", exact: true })).toBeVisible();
    await run(page, slug, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
const row = (data: string) => sql(data, "SELECT title, closed, notes FROM jobs WHERE source = 'greenhouse' AND title LIKE '%Nurse'")[0];
/** Writes a note, waits until it is saved and stays in the field. */
async function write(page: Page, data: string) {
  await note(page).fill("ask for the shift plan");
  await expect.poll(() => row(data).notes).toBe("ask for the shift plan");
}
const note = (page: Page) => page.getByPlaceholder("Free-form notes").filter({ visible: true });

for (const typing of [false, true]) {
  test(`R93B-1 a posting the employer rewrote is shown rewritten in the open detail${typing ? " (the cursor is in the note)" : ""}`, async ({ browser }) => {
    await open(browser, async (page, slug, data) => {
      if (typing) await write(page, data);
      board.acme = { jobs: [{ id: 1, title: "Senior Ward Nurse", city: "Izmir, Turkey", text: "Night shifts only." }, { id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
      await fetched(page, slug);
      // Controls: stored, shown in the list, the note is kept.
      expect(row(data).title).toBe("Senior Ward Nurse");
      await expect(page.getByText("Senior Ward Nurse", { exact: true }).filter({ visible: true }).first()).toBeVisible();
      if (typing) await expect(note(page)).toHaveValue("ask for the shift plan");
      await expect(page.getByText("Night shifts only.").filter({ visible: true })).toBeVisible({ timeout: 4000 });
      await expect(page.getByRole("heading", { name: "Senior Ward Nurse", exact: true })).toBeVisible();
    });
  });
}

test("R93B-1 the open detail says that the posting has closed", async ({ browser }) => {
  await open(browser, async (page, slug, data) => {
    await write(page, data);
    board.acme = { jobs: [{ id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
    await fetched(page, slug);
    await expect.poll(() => row(data)).toMatchObject({ closed: 1, notes: "ask for the shift plan" });
    await expect(page.getByRole("heading", { name: "Ward Nurse", exact: true })).toBeVisible();
    await expect(note(page)).toHaveValue("ask for the shift plan");
    await expect(page.getByText(/^closed$/i).filter({ visible: true }).first()).toBeVisible({ timeout: 4000 });
  });
});

test("R93B-1 control: looked at again after a visit to another screen, the detail is up to date", async ({ browser }) => {
  await open(browser, async (page, slug) => {
    board.acme = { jobs: [{ id: 1, title: "Senior Ward Nurse", city: "Izmir, Turkey", text: "Night shifts only." }, { id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
    await fetched(page, slug);
    await nav(page, "Today");
    await nav(page, "Inbox");
    await expect(page.getByRole("heading", { name: "Senior Ward Nurse", exact: true })).toBeVisible();
  });
});

test("R93B-1 control: one more word in the note reads the detail again, and it says closed", async ({ browser }) => {
  await open(browser, async (page, slug, data) => {
    await write(page, data);
    board.acme = { jobs: [{ id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
    await fetched(page, slug);
    await note(page).press("End");
    await note(page).pressSequentially(" today");
    await expect(page.getByText(/^closed$/i).filter({ visible: true }).first()).toBeVisible();
    await expect(note(page)).toHaveValue("ask for the shift plan today");
  });
});

/** The package of "Ward Nurse", made from its first text. */
async function withPackage(browser: Browser, run: (page: Page, slug: string, data: string) => Promise<void>) {
  const llm = await provider();
  try {
    await open(browser, async (page, slug, data) => {
      await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
      await page.getByRole("button", { name: "Create package" }).click();
      await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled({ timeout: 20_000 });
      await expect(page.getByText("The employer rewrote the posting")).toHaveCount(0);
      board.acme = { jobs: [{ id: 1, title: "Senior Ward Nurse", city: "Izmir, Turkey", text: "Night shifts only. Theatre work." }, { id: 2, title: "Head Chef", city: "Izmir, Turkey" }] };
      await fetched(page, slug);
      expect(row(data).title).toBe("Senior Ward Nurse");
      await run(page, slug, data);
    }, llm.url);
  } finally {
    llm.close();
  }
}

test("R93B-2 an open package says that the employer rewrote the posting", async ({ browser }) => {
  await withPackage(browser, async (page) => {
    await expect(page.getByText("The employer rewrote the posting").filter({ visible: true })).toBeVisible({ timeout: 4000 });
  });
});

test("R93B-2 back on the package its heading is the title of today", async ({ browser }) => {
  await withPackage(browser, async (page) => {
    await nav(page, "Today");
    await nav(page, "Applications");
    // Control: the return reads the package again, and the notice stands there.
    await expect(page.getByText("The employer rewrote the posting").filter({ visible: true })).toBeVisible();
    await expect(page.getByRole("heading", { level: 1, name: "Senior Ward Nurse", exact: true })).toBeVisible({ timeout: 4000 });
  });
});

test("R93B-2 control: opened again from the list, the package has title and notice", async ({ browser }) => {
  await withPackage(browser, async (page) => {
    await page.getByRole("button", { name: "Applications" }).filter({ visible: true }).last().click();
    await page.getByText("Senior Ward Nurse").filter({ visible: true }).first().click();
    await expect(page.getByRole("heading", { level: 1, name: "Senior Ward Nurse", exact: true })).toBeVisible();
    await expect(page.getByText("The employer rewrote the posting").filter({ visible: true })).toBeVisible();
  });
});
