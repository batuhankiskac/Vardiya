/** Bug hunt round 96, reviewer B. */
import { expect, test, type Browser, type Page } from "@playwright/test";
import { existsSync, readFileSync } from "node:fs";
import { createServer } from "node:http";
import path from "node:path";
import { board, boards, connect, fetched, nav, sql, start, svc } from "./r94bkit";

test.setTimeout(60_000);
let b: Awaited<ReturnType<typeof boards>>;
let ai = "";
const plan = { summary_tr: "Plan", weeks: [1, 2].map((w) => ({ goal_tr: "Goal " + w, tasks_tr: ["Read " + w, "Practise " + w], resources: [] })), project: { title_tr: "Project", description_tr: "Text", deliverables_tr: ["d"], fact_hint_tr: "I did it" } };
test.beforeAll(async () => {
  b = await boards();
  const s = createServer((q, r) => {
    q.resume().on("end", () => {
      r.writeHead(200, { "content-type": "application/json" });
      r.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(plan) }, finish_reason: "stop" }], usage: {} }));
    });
  });
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", r));
  s.unref();
  ai = `http://127.0.0.1:${(s.address() as { port: number }).port}/v1`;
});
test.afterAll(() => b.close());
async function own(browser: Browser, lang: string, body: (page: Page, data: string) => Promise<void>) {
  const app = await start(b, lang);
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 950 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    const page = await ctx.newPage();
    page.setDefaultTimeout(6000);
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
const focused = (page: Page) => page.evaluate(() => (document.activeElement === document.body ? "" : (document.activeElement?.textContent ?? "")));

// A second copy of the nursing job of the demo data, from the board of the same employer.
async function copies(page: Page, data: string) {
  board.korfez = { jobs: [{ id: 5, title: "Yoğun Bakım Hemşiresi", city: "Izmir, Turkey", text: "Yoğun bakım servisinde vardiyalı çalışacak hemşire arıyoruz." }] };
  await fetched(page, await svc(page, "SourceService.AddCompany", "Örnek Körfez", "greenhouse", "korfez", ""));
  await svc(page, "QualityService.Rescan");
  expect(sql(data, "SELECT job_id FROM job_flags WHERE code = 'duplicate'")).toHaveLength(2);
  return Number(sql(data, "SELECT id FROM jobs WHERE source = 'greenhouse'")[0].id);
}
async function openCopy(page: Page, id: number) {
  await page.reload();
  await nav(page, "Inbox");
  await page.locator(`#job-option-${id}`).click();
  return page.locator("[data-job-detail]");
}

for (const state of ["new", "applied"])
  test(`R96B-1 hiding a copy ${state === "applied" ? "that is an application says so or asks" : "control: an untouched copy goes at once"}`, async ({ browser }) => {
    await own(browser, "en", async (page, data) => {
      const id = await copies(page, data);
      if (state === "applied") {
        await svc(page, "JobService.SetUserState", 1, "applied");
        await svc(page, "TrackerService.SaveTracking", 1, { ...(await svc(page, "TrackerService.GetTracking", 1)), nextAction: "Call the ward", nextActionAt: "2027-01-05T09:00:00Z" });
      }
      const d = await openCopy(page, id);
      const row = d.getByRole("listitem").filter({ has: page.getByRole("button", { name: "Merge" }) });
      const says = /applied/i.test(await row.innerText());
      if (state === "applied") {
        // Control: merging the application away is refused.
        await row.getByRole("button", { name: "Merge" }).click();
        await expect(d.getByText(/tracked/i).last()).toBeVisible();
        expect(await svc(page, "TrackerService.ListTracked").then((l) => l.some((j: any) => j.id === 1))).toBe(true);
      }
      await row.getByRole("button", { name: "Hide" }).click();
      await page.waitForTimeout(700);
      const asked = await page.getByRole("dialog").or(page.getByRole("alertdialog")).count();
      const now = sql(data, "SELECT user_state FROM jobs WHERE id = 1")[0].user_state;
      if (state === "new") return expect(now).toBe("hidden");
      const tracked = (await svc(page, "TrackerService.ListTracked")).some((j: any) => j.id === 1);
      expect({ says, asked: asked > 0, state: now, tracked }, "neither said nor asked").not.toEqual({ says: false, asked: false, state: "hidden", tracked: false });
    });
  });

for (const c of [
  { name: "control: a short title", title: "Yoğun Bakım Hemşiresi" },
  { name: "a long title", title: "Uzman Yoğun Bakım Hemşiresi (Yenidoğan, Çocuk ve Yetişkin Servisleri, Vardiyalı Çalışma, Anadolu Yakası, Deneyimli Adaylar İçin) Ekip Sorumlusu ve Eğitim Koordinatörü" },
])
  for (const lang of ["en", "tr"])
    test(`R96B-2 the title of the interview dialog stays in its header, ${c.name} (${lang})`, async ({ browser }) => {
      await own(browser, lang, async (page, data) => {
        sql(data, `UPDATE jobs SET title = '${c.title}' WHERE id = 1`, true);
        await page.reload();
        await nav(page, lang === "en" ? "Inbox" : "Gelen");
        await page.locator("#job-option-1").click();
        await page.locator("[data-job-detail]").getByRole("button", { name: /^(More|Diğer)$/ }).click();
        await page.getByRole("menuitem", { name: /Interview|Mülakat/ }).click();
        const h = page.getByRole("dialog").locator("h2");
        await expect(h).toContainText(c.title); // control: the whole title is there for a screen reader
        await page.waitForTimeout(400); // the opening animation
        const over = await h.evaluate((e) => Math.round(e.getBoundingClientRect().bottom - e.parentElement!.getBoundingClientRect().bottom));
        expect(over).toBeLessThanOrEqual(1);
      });
    });

test("R96B-3 a job the mail import could not read is named, not its internal key", async ({ browser }) => {
  await own(browser, "en", async (page) => {
    const eml = readFileSync(path.resolve(import.meta.dirname, "../../internal/emailimport/testdata/kariyernet.eml"), "utf8");
    await nav(page, "Inbox");
    await page.getByTitle("Add a job by hand").click();
    await page.getByRole("menuitem", { name: /email/i }).click();
    const d = page.getByRole("dialog");
    const file = await page.evaluateHandle((t) => {
      const dt = new DataTransfer();
      dt.items.add(new File([t], "alert.eml", { type: "message/rfc822" }));
      return dt;
    }, eml);
    await d.locator("div.border-dashed").dispatchEvent("drop", { dataTransfer: file });
    await expect(d.getByText("Yazılım Stajyeri")).toBeVisible(); // control: the preview names it
    await d.getByRole("button", { name: /^Add/ }).last().click();
    const row = d.getByRole("listitem").filter({ hasText: "Could not read the posting page" }).first();
    await expect(row).toBeVisible({ timeout: 20_000 });
    await expect(row).toContainText("Yazılım Stajyeri", { timeout: 1000 });
  });
});

test("R96B-4 the pressed button of a learning plan keeps the keyboard focus", async ({ browser }) => {
  await own(browser, "en", async (page) => {
    await connect(page, ai);
    const p = await svc(page, "InsightsService.GeneratePlan", "Ventilator", 1, false);
    await svc(page, "InsightsService.SavePlan", p.skillKey, true);
    await nav(page, "Insights");
    await page.getByRole("tab", { name: "Learning plans" }).or(page.getByRole("button", { name: "Learning plans" })).first().click();
    const main = page.locator("main");
    await main.getByRole("button", { name: /^Ventilator/ }).click();
    const tick = main.getByRole("checkbox").first();
    await tick.focus();
    await page.keyboard.press("Space");
    await page.waitForTimeout(400);
    await expect(tick).toBeFocused(); // control (FE-144)
    await main.getByRole("button", { name: "Saved", exact: true }).last().focus();
    await main.getByRole("button", { name: "Regenerate" }).focus();
    await page.keyboard.press("Enter");
    await page.getByRole("dialog").or(page.getByRole("alertdialog")).waitFor();
    await page.keyboard.press("Enter");
    await expect(main.getByRole("checkbox").first()).not.toBeChecked();
    await page.waitForTimeout(400);
    expect(await focused(page)).toContain("Regenerate");
  });
});
test("R96B-4 merging and undoing it by keyboard keep the focus in the detail", async ({ browser }) => {
  await own(browser, "en", async (page, data) => {
    const d = await openCopy(page, await copies(page, data));
    const at: string[] = [];
    for (const name of ["Merge", "Unmerge"]) {
      const button = d.getByRole("button", { name, exact: true });
      await button.focus();
      await page.keyboard.press("Enter");
      await expect(button).toHaveCount(0); // control: it was done
      await page.waitForTimeout(400);
      at.push(await d.evaluate((e) => (e.contains(document.activeElement) ? "detail" : "page")));
    }
    expect(at).toEqual(["detail", "detail"]);
  });
});

const city = (file: string) => (existsSync(file) ? /^ +city: (.*)$/m.exec(readFileSync(file, "utf8"))?.[1] : undefined);
for (const other of [false, true])
  test(`R96B-5 an edit of the main profile is saved in the main profile${other ? " after another window switched the variant" : ": control"}`, async ({ browser }) => {
    await own(browser, "en", async (page, data) => {
      await svc(page, "ProfileService.CreateVariant", "hospital");
      await svc(page, "ProfileService.SetActiveVariant", "main");
      const hospital = city(data + "/profiles/hospital.yaml");
      await page.reload();
      await nav(page, "Profile");
      await page.getByLabel("City").fill("Ankara");
      if (other) await svc(page, "ProfileService.SetActiveVariant", "hospital");
      await expect(page.locator("main select").filter({ hasText: "Main profile" })).toHaveValue("main"); // control: what the screen says
      await page.locator("main").getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).first().click();
      const anyway = page.getByRole("button", { name: "Save anyway" });
      await page.waitForTimeout(500);
      if (await anyway.count()) await anyway.click();
      await page.waitForTimeout(700);
      expect({ main: city(data + "/profile.yaml"), hospital: city(data + "/profiles/hospital.yaml") }).toEqual({ main: "Ankara", hospital });
    });
  });
