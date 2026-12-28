import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect } from "./provider";

test.setTimeout(90_000);

async function own(browser: Browser, lang: "tr" | "en", body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", lang]);
  const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: lang === "tr" ? "tr-TR" : "en-GB", timezoneId: "Europe/Istanbul" });
  page.setDefaultTimeout(6000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
const nav = (page: Page, s: string) => page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();
const main = (page: Page) => page.locator("main");
const words = {
  tr: { inbox: "Gelen Kutusu", settings: "Ayarlar", lang: "Arayüz dili", score: "Puanla", unknown: /^Belirsiz kalan koşullar/, prepare: "Başvuru hazırla", local: /^Yapay zek.sız|yapay zek. olmadan/i, answers: "Form cevapları" },
  en: { inbox: "Inbox", settings: "Settings", lang: "Interface language", score: "Score", unknown: /^Conditions left unknown/, prepare: "Prepare application", local: /without AI/, answers: "Form answers" },
};
const seen = {
  reason: { tr: "ilan dil koşulu belirtmiyor", en: "the posting does not state a language requirement" },
  note: { tr: /uygulama maaş önermez/, en: /the app does not suggest a salary/ },
};

// The reason beside a score and the note under an empty form answer are texts of the app.
// They are stored in the language of the day and shown as stored. (Quality flags, stored
// in the same way, are written again after a switch.)
for (const what of ["reason", "note"] as const)
  for (const c of [
    { from: "tr", to: "en" },
    { from: "en", to: "tr" },
    { from: "tr", to: "tr" }, // control
    { from: "en", to: "en" }, // control
  ] as const)
    test(`R70B stored text, ${what}: made in ${c.from}, read in ${c.to}`, async ({ browser }) => {
      await own(browser, c.from, async (page) => {
        const open = async (l: "tr" | "en") => {
          await nav(page, words[l].inbox);
          await page.getByRole("option", { name: /Örnek Körfez/ }).click();
          const d = page.locator("[data-job-detail]");
          if (what === "reason") {
            const s = d.locator("summary").filter({ hasText: words[l].unknown });
            if (!(await s.count())) await d.getByRole("button", { name: words[l].score, exact: true }).first().click();
            await s.click();
            return d.locator("details").filter({ hasText: words[l].unknown }).locator("li").first();
          }
          await d.getByRole("button", { name: words[l].prepare }).click();
          const make = main(page).getByRole("button", { name: words[l].local }).filter({ visible: true });
          const tab = page.getByRole("tab", { name: words[l].answers }).filter({ visible: true });
          await expect(make.or(tab).first()).toBeVisible();
          if (await make.count()) await make.click();
          await tab.click();
          return main(page).locator("section:has(textarea) > p").filter({ visible: true, hasText: /maaş|salary/ }).first();
        };
        await expect(await open(c.from)).toContainText(seen[what][c.from]); // control: it is there
        if (c.to !== c.from) {
          await nav(page, words[c.from].settings);
          await page.getByRole("combobox", { name: words[c.from].lang }).selectOption(c.to);
          await expect(page.getByRole("combobox", { name: words[c.to].lang })).toBeVisible(); // control: switched
        }
        await page.reload();
        await expect(await open(c.to)).toContainText(seen[what][c.to]);
      });
    });

// A plan takes a minute and costs a call. When the user looks at a saved plan meanwhile,
// the line "Preparing a plan" goes away and nothing else happens: a plan that is not saved
// is in no list, so there is no sign that it is ready.
const plan = { summary_tr: "Sum", weeks: [1, 2].map((n) => ({ goal_tr: `Goal ${n}`, tasks_tr: [`Task ${n}`], resources: [] })), project: { title_tr: "P", description_tr: "D", deliverables_tr: [], fact_hint_tr: "" } };
let srv: Server;
let url = "";
let delay = 0;
test.beforeAll(async () => {
  srv = createServer((req, res) => {
    req.resume();
    req.on("end", () => setTimeout(() => {
      res.writeHead(200, { "content-type": "application/json" });
      res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(plan) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
    }, delay));
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(srv.address() as AddressInfo).port}/v1`;
});
test.afterAll(() => void srv.close());

for (const look of [false, true])
  test(`R70B a learning plan that is ready ${look ? "while another one is open is told" : "is shown (control)"}`, async ({ browser }) => {
    await own(browser, "en", async (page, data) => {
      const db = new DatabaseSync(path.join(data, "vardiya.db"));
      db.prepare("UPDATE jobs SET skills_required = ?").run('["Welding","Beekeeping"]');
      db.close();
      delay = 0;
      await connect(page, url);
      await nav(page, "Insights");
      await page.getByRole("tab", { name: "Skills" }).click();
      const ask = main(page).getByRole("button", { name: "Learning plan", exact: true }).filter({ visible: true });
      await ask.first().click();
      const save = main(page).getByRole("button", { name: "Save plan" });
      await save.click();
      const saved = main(page).locator("aside button").filter({ visible: true });
      await expect(saved).toHaveCount(1); // control: the first plan is saved
      delay = 2500;
      await page.getByRole("tab", { name: "Skills" }).click();
      await ask.nth(1).click();
      const line = main(page).getByText(/^Preparing a plan for/);
      const skill = (await line.innerText()).match(/"(.+?)"/)![1];
      if (look) await saved.first().click();
      await expect(line).toHaveCount(0, { timeout: 8000 }); // control: it is ready
      await page.waitForTimeout(300);
      await expect(page.getByText(skill, { exact: false }).filter({ visible: true }), `"${skill}" is named on the screen`).not.toHaveCount(0, { timeout: 1500 });
    });
  });
