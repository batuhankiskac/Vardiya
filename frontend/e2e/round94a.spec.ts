/** Bug hunt round 94, reviewer A: what is open at the end of a fetch. */
import { test, expect, type Browser, type Page } from "@playwright/test";
import { board, boards, fetched, sql, start, svc } from "./r93bkit";
import { connect, nav, provider } from "./provider";

test.setTimeout(90_000);
let b: Awaited<ReturnType<typeof boards>>;
test.beforeAll(async () => void (b = await boards()));
test.afterAll(() => b.close());

const chef = { id: 2, title: "Head Chef", city: "Izmir, Turkey" };
const before = { id: 1, title: "Ward Nurse", city: "Izmir, Turkey", text: "Day shifts on the ward. " + "Ward work. ".repeat(400) };
const after = { ...before, title: "Senior Ward Nurse", text: "Night shifts only. " + "Ward work. ".repeat(400) };

async function open(browser: Browser, run: (page: Page, slug: string, data: string) => Promise<void>, llm = "") {
  const app = await start(b);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    const page = await ctx.newPage();
    page.setDefaultTimeout(8000);
    await page.goto(app.url);
    if (llm) await connect(page, llm);
    board.acme = { jobs: [before, chef] };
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
const focused = (page: Page) => page.evaluate(() => { const e = document.activeElement as HTMLTextAreaElement; return { tag: e.tagName, value: e.value ?? "", at: e.selectionStart ?? -1 }; });

test("R94A letter, note and cursor stay while a fetch ends", async ({ browser }) => {
  const llm = await provider();
  try {
    await open(browser, async (page, slug, data) => {
      await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
      await page.getByRole("button", { name: "Create package" }).click();
      await expect(page.getByRole("button", { name: "Regenerate CV" })).toBeEnabled({ timeout: 20_000 });
      await page.getByRole("tab", { name: /letter/i }).click();
      const area = page.locator("textarea").filter({ visible: true }).first();
      await area.fill("My own letter.");
      await area.evaluate((e: HTMLTextAreaElement) => e.setSelectionRange(3, 3));
      board.acme = { jobs: [after, chef] };
      const done = fetched(page, slug);
      for (let i = 0; i < 25; i++) { await page.keyboard.type("x"); await page.waitForTimeout(60); }
      await done;
      await page.waitForTimeout(1500);
      const want = "My " + "x".repeat(25) + "own letter.";
      expect(await focused(page)).toEqual({ tag: "TEXTAREA", value: want, at: 28 });
      await expect(page.getByRole("heading", { level: 1, name: "Senior Ward Nurse", exact: true })).toBeVisible();
      expect(JSON.stringify(sql(data, "SELECT * FROM applications"))).toContain(want);
      // A dialog open at the end of a fetch stays open.
      await page.getByRole("button", { name: "Company", exact: false }).filter({ visible: true }).last().click();
      await expect(page.getByRole("dialog")).toBeVisible();
      board.acme = { jobs: [before, chef] };
      await fetched(page, slug);
      await page.waitForTimeout(600);
      await expect(page.getByRole("dialog")).toBeVisible();
    }, llm.url);
  } finally {
    llm.close();
  }
});

test("R94A the chosen language stays while a fetch ends", async ({ browser }) => {
  await open(browser, async (page, slug) => {
    await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
    const lang = page.getByLabel("Language").filter({ visible: true }).first();
    await lang.selectOption("tr");
    board.acme = { jobs: [after, chef] };
    await fetched(page, slug);
    await expect(page.getByRole("heading", { level: 1, name: "Senior Ward Nurse", exact: true })).toBeVisible();
    await expect(lang).toHaveValue("tr");
  });
});

test("R94A the open detail keeps its scroll place and a half typed note", async ({ browser }) => {
  await open(browser, async (page, slug) => {
    const note = page.getByPlaceholder("Free-form notes").filter({ visible: true });
    await note.fill("half a no");
    const top = () => page.locator("[data-job-detail]").evaluate((d) => Math.max(...[d, ...d.querySelectorAll("*")].map((e) => e.scrollTop)));
    await page.locator("[data-job-detail]").evaluate((d) => { for (const e of [d, ...d.querySelectorAll("*")]) if (e.scrollHeight > e.clientHeight + 200 && /auto|scroll/.test(getComputedStyle(e).overflowY)) e.scrollTop = 300; });
    const was = await top();
    expect(was).toBeGreaterThan(100);
    board.acme = { jobs: [after, chef] };
    await fetched(page, slug);
    await expect(page.getByRole("heading", { name: "Senior Ward Nurse", exact: true })).toBeAttached();
    await page.waitForTimeout(500);
    expect(Math.abs((await top()) - was)).toBeLessThan(5);
    await expect(note).toHaveValue("half a no");
  });
});

for (const lang of ["en", "tr"])
  test(`R94A Escape in the question about the mailbox leaves the dialog open (${lang})`, async ({ browser }) => {
    const app = await start(b, lang);
    const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB" });
    try {
      const page = await ctx.newPage();
      page.setDefaultTimeout(8000);
      await page.goto(app.url);
      await nav(page, lang === "en" ? "Inbox" : "Gelen");
      await page.getByRole("button", { name: lang === "en" ? /^Add/ : /^Ekle|ekle$/ }).filter({ visible: true }).first().click();
      await page.getByRole("menuitem", { name: lang === "en" ? "Add from email" : /posta/i }).click();
      const d = page.getByRole("dialog").first();
      await d.getByRole("tab", { name: "IMAP" }).or(d.getByRole("button", { name: "IMAP", exact: true })).first().click();
      await d.getByPlaceholder("imap.gmail.com").fill("127.0.0.1");
      await d.getByPlaceholder("ad@gmail.com").fill("ben@example.com");
      await d.locator("input[type=password]").fill("app-password");
      await d.getByRole("button", { name: lang === "en" ? "Save" : "Kaydet", exact: true }).click();
      const rm = d.getByRole("button", { name: lang === "en" ? "Remove mailbox" : "Posta kutusunu kaldır" });
      await rm.click();
      await expect(page.getByText(lang === "en" ? /Remove this mailbox/ : /Bu posta kutusu kaldırılsın mı/)).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.getByText(lang === "en" ? /Remove this mailbox/ : /Bu posta kutusu kaldırılsın mı/)).toHaveCount(0);
      await expect(rm).toBeVisible();
      await expect(rm).toBeFocused();
      await rm.click();
      await page.getByRole("button", { name: lang === "en" ? "Remove mailbox" : "Posta kutusunu kaldır" }).last().click();
      await expect(rm).toHaveCount(0);
      await page.keyboard.press("Tab");
      expect(await page.evaluate(() => document.querySelector("[role=dialog]")?.contains(document.activeElement))).toBe(true);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
    } finally {
      await ctx.close();
      await app.stop();
    }
  });
