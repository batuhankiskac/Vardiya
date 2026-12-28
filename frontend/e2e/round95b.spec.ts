import { expect, test, type Browser, type Page } from "@playwright/test";
import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { board, boards, connect, nav, sql, start, svc } from "./r94bkit";

test.setTimeout(60_000);
let b: Awaited<ReturnType<typeof boards>>;
let ai = "";
let answer = {};
test.beforeAll(async () => {
  b = await boards();
  const s = createServer((q, r) => {
    q.resume().on("end", () => {
      r.writeHead(200, { "content-type": "application/json" });
      r.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(answer) }, finish_reason: "stop" }], usage: {} }));
    });
  });
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", r));
  s.unref();
  ai = `http://127.0.0.1:${(s.address() as { port: number }).port}/v1`;
});
test.afterAll(() => b.close());
async function own(browser: Browser, lang: string, llm: boolean, body: (page: Page, data: string) => Promise<void>) {
  const app = await start(b, lang);
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 950 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    const page = await ctx.newPage();
    page.setDefaultTimeout(6000);
    await page.goto(app.url);
    if (llm) await connect(page, ai);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}

// The CV the demo profile was made from: its owner then edited the profile by hand.
const summary = "Eski özgeçmişten kalan kısa özet cümlesi burada.";
const military = "Muaf";
const CV = `Elif Örnekoğlu\n${summary}\nAskerlik: ${military}\nServis Hemşiresi, Örnek Tıp Merkezi 2016-08 2019-02`;
const cvAnswer = {
  basics: { name: "Elif Örnekoğlu", email: null, phone: null, city: null, summary, military_status: military, links: [] },
  education: [], projects: [], skills: [], languages: [], certifications: [], licences: [],
  experience: [{ company: "Örnek Tıp Merkezi", role: "Servis Hemşiresi", type: "full_time", location: null, start: "2016-08", end: "2019-02", quote: "Servis Hemşiresi, Örnek Tıp Merkezi", bullets: [] }],
};
async function review(page: Page) {
  answer = cvAnswer;
  await page.getByRole("button", { name: "Import from CV text" }).click();
  const d = page.getByRole("dialog");
  await d.locator("textarea").fill(CV);
  await d.getByRole("button").last().click();
  await expect(d.getByRole("button", { name: /^Apply selected/ })).toBeVisible();
  return d;
}
test("R95B-1 an import does not add a job again whose title was changed by hand", async ({ browser }) => {
  await own(browser, "en", true, async (page, data) => {
    await nav(page, "Profile");
    await page.getByRole("button", { name: "Experience", exact: true }).click();
    await page.getByLabel(/^(Role|Title|Position)/).nth(1).fill("Dahiliye Sorumlusu");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    const d = await review(page);
    await d.getByRole("button", { name: /^Apply selected/ }).click();
    await expect(page.getByText("The import was applied and saved.")).toBeVisible();
    expect(readFileSync(data + "/profile.yaml", "utf8").match(/company: Örnek Tıp Merkezi/g)).toHaveLength(1);
  });
});
test("R95B-1 control: the unchanged job is not added again", async ({ browser }) => {
  await own(browser, "en", true, async (page, data) => {
    await nav(page, "Profile");
    const d = await review(page);
    await expect(d.locator("label").filter({ hasText: "Örnek Tıp Merkezi" }).getByRole("checkbox")).not.toBeChecked();
    await d.getByRole("button", { name: /^Apply selected/ }).click();
    await expect(page.getByText("The import was applied and saved.")).toBeVisible();
    expect(readFileSync(data + "/profile.yaml", "utf8").match(/company: Örnek Tıp Merkezi/g)).toHaveLength(1);
  });
});
test("R95B-2 an import replaces a summary written by hand only when it is ticked", async ({ browser }) => {
  await own(browser, "en", true, async (page) => {
    await nav(page, "Profile");
    const d = await review(page);
    const row = d.locator("label").filter({ hasText: summary });
    await expect(row).toContainText("changes"); // control: it is offered, with the old text
    await expect(d.locator("label").filter({ hasText: military }).getByRole("checkbox")).toBeChecked(); // control: an empty field is filled
    await expect(row.getByRole("checkbox")).not.toBeChecked();
  });
});

const page_ = (title: string) => ({ headers: { "content-type": "text/html; charset=utf-8" }, raw: `<html><head><title>${title}</title></head><body><h1>${title}</h1>${"<p>We look for a colleague in Izmir who keeps the books, writes the monthly report and trains new people. Full time, on site.</p>".repeat(4)}</body></html>` });
const address = "https://boards-api.greenhouse.io/v1/boards/r95b/page";
async function addLink(page: Page) {
  board.r95b = page_("Accountant");
  await page.getByTitle("Add a job by hand").click();
  await page.getByRole("menuitem", { name: "Add by URL" }).click();
  const d = page.getByRole("dialog");
  await d.getByRole("textbox").fill(address);
  await d.getByRole("textbox").press("Enter");
  await expect(d.getByRole("button", { name: "Add", exact: true })).toHaveCount(0);
  return d;
}
async function openView(page: Page) {
  const f = { types: [], remote: [], cities: [], countries: [], companies: [], sources: [], states: [], roleCategories: [], seniority: [], levels: [], places: [], hideClosed: true, sort: "newest", query: "hemşire" };
  await svc(page, "SavedSearchService.Create", "Nursing", f);
  await page.reload();
  await page.getByRole("button", { name: /^Nursing/ }).click();
  await expect(page.locator("[role=option]").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Update", exact: true })).toHaveCount(0);
}
test("R95B-3 a job added by link does not turn into the filter of the open view", async ({ browser }) => {
  await own(browser, "en", false, async (page, data) => {
    await openView(page);
    const d = await addLink(page);
    await d.getByRole("button").last().click();
    await expect(page.getByRole("option", { name: /Accountant/ })).toBeVisible();
    // The user searched for nothing: a click on what is offered must not change the view.
    const update = page.getByRole("button", { name: "Update", exact: true });
    if (await update.count()) await update.click();
    await page.waitForTimeout(500);
    const [view] = sql(data, "SELECT filter FROM saved_searches");
    expect(JSON.parse(view.filter)).toMatchObject({ query: "hemşire", states: [], hideClosed: true });
  });
});
test("R95B-3 control: a view with another search can be updated", async ({ browser }) => {
  await own(browser, "en", false, async (page) => {
    await openView(page);
    await page.getByRole("textbox").first().fill("izmir");
    await expect(page.getByRole("button", { name: "Update", exact: true })).toBeVisible();
  });
});
test("R95B-4 a link of a job already there is not reported as added", async ({ browser }) => {
  await own(browser, "en", false, async (page) => {
    await nav(page, "Inbox");
    let d = await addLink(page);
    await expect(d).toContainText("The job was added, but no provider"); // control
    await d.getByRole("button").last().click();
    d = await addLink(page);
    await expect(d).toContainText(/already/i); // control
    await expect(d).not.toContainText("The job was added");
  });
});

for (const lang of ["en", "tr"]) {
  test(`R95B-5 the names of the profile sections do not run into each other (${lang}${lang === "tr" ? ", control" : ""})`, async ({ browser }) => {
    await own(browser, lang, false, async (page) => {
      await nav(page, lang === "tr" ? "Profil" : "Profile");
      const nav_ = page.locator("nav").filter({ hasText: "YAML" });
      await expect(nav_).toBeVisible();
      const cut = await nav_.getByRole("button").evaluateAll((bs) => bs.filter((x) => x.scrollHeight > x.clientHeight + 1).map((x) => x.textContent));
      expect(cut).toEqual([]);
    });
  });
}
