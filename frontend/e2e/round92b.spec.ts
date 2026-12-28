import { DatabaseSync } from "node:sqlite";
import { createServer } from "node:http";
import path from "node:path";
import type { Browser, Locator, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { connect, nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);

const sql = (data: string, q: string, write = false) => {
  const db = new DatabaseSync(path.join(data, "vardiya.db"));
  db.exec("PRAGMA busy_timeout=5000");
  try { if (write) { db.exec(q); return []; } return db.prepare(q).all() as Record<string, any>[]; } finally { db.close(); }
};
let ai = "";
const st = { delay: 0, failAfter: Infinity, calls: [] as string[] };
test.beforeEach(() => void Object.assign(st, { delay: 0, failAfter: Infinity, calls: [] }));
test.beforeAll(async () => {
  const srv = createServer((q, r) => {
    let raw = "";
    q.on("data", (d) => (raw += d));
    q.on("end", () => {
      const b = JSON.parse(raw || "{}");
      const user = JSON.stringify(b.messages ?? "");
      const name = b.response_format?.json_schema?.name ?? "";
      const bad = name === "job_match" && st.calls.filter((c) => c === "job_match").length >= st.failAfter;
      st.calls.push(name);
      const f = [...new Set(user.match(/exp\.\w+\.b\d+/g) ?? [])].slice(0, 1);
      const out = { requirements: [
        { text: "Need A", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need B", weight: "must", weight_source: "stated", status: "met", fact_ids: f, note: "n" },
        { text: "Need C", weight: "nice", weight_source: "stated", status: "unknown", fact_ids: [], note: "n" }], verdict_tr: "Basvur", gaps: [] };
      setTimeout(() => {
        r.writeHead(bad ? 401 : 200, { "content-type": "application/json" });
        r.end(JSON.stringify(bad ? { error: { message: "Incorrect API key provided" } } : { id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, st.delay);
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  srv.unref();
  ai = `http://127.0.0.1:${(srv.address() as any).port}/v1`;
});
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const ctx = await browser.newContext({ viewport: { width: 1500, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
async function wizard(page: Page) {
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  await w.getByRole("button", { name: "Skip this step" }).click();
  return w;
}


const forget = (data: string) => {
  sql(data, `INSERT OR REPLACE INTO settings(key,value) VALUES('sources.last_full_fetch', strftime('%Y-%m-%dT%H:%M:%SZ','now'))`, true);
  sql(data, `UPDATE jobs SET match_status='', match_score=NULL, matched_at='', match_profile=''`, true);
};
const ranked = (data: string) => sql(data, "SELECT city||' '||match_status||' '||match_profile||' '||title v FROM jobs WHERE match_status<>''").map((r) => r.v);

/** The run has ended: "Go to Today" stands and nothing is active. */
const ended = async (page: Page, w: Locator) => {
  await expect(w.getByRole("button", { name: "Go to Today" })).toBeVisible({ timeout: 25_000 });
  await page.waitForTimeout(1500);
};

for (const when of ["before the run (control)", "while the postings are scored"])
  test(`R92B-W1 the first jobs belong to the preferences set last: ${when}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await connect(page, ai);
      forget(data);
      st.delay = 2000;
      const w = await wizard(page);
      const change = async (city: string) => {
        const input = w.locator("section").filter({ has: page.getByRole("heading", { level: 3 }) }).nth(2).locator("input").first();
        await input.fill(city);
        await input.press("Tab");
      };
      if (when.startsWith("while")) {
        await change("Manisa");
        await w.getByRole("button", { name: "Continue", exact: true }).click();
        await expect.poll(() => st.calls.length, { timeout: 15_000 }).toBeGreaterThan(0);
        await w.getByRole("button", { name: "Back", exact: true }).click();
      }
      await change("İzmir");
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await ended(page, w);
      const v = sql(data, "SELECT value v FROM settings WHERE key='profile.version'")[0].v;
      await expect.poll(() => sql(data, `SELECT count(*) n FROM jobs WHERE match_status='ranked' AND match_profile='${v}'`)[0].n, { timeout: 12_000 }).toBeGreaterThan(0);
    });
  });

for (const [failAfter, name] of [[Infinity, "never (control)"], [2, "in the middle"], [0, "from the first call"]] as const)
  test(`R92B-W2 the wizard says that the provider refused the key: ${name}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await connect(page, ai);
      forget(data);
      st.failAfter = failAfter;
      const w = await wizard(page);
      await w.getByRole("button", { name: "Continue", exact: true }).click();
      await ended(page, w);
      if (failAfter === Infinity) await expect(w.getByText("Your first jobs are ready")).toBeVisible();
      else await expect(w.getByText(/API key|Incorrect|refused|rejected/i).first()).toBeVisible({ timeout: 3000 });
    });
  });

test("R92B-E1 a mailbox that was saved can be taken out again", async ({ browser }) => {
  await own(browser, async (page, data) => {
    await nav(page, "Inbox");
    await page.getByRole("button", { name: /^Add/ }).filter({ visible: true }).first().click();
    await page.getByRole("menuitem", { name: "Add from email" }).click();
    const d = page.getByRole("dialog");
    await d.getByRole("tab", { name: "IMAP" }).or(d.getByRole("button", { name: "IMAP", exact: true })).first().click();
    const stored = () => JSON.parse(sql(data, "SELECT value v FROM settings WHERE key='email.imap.config'")[0]?.v ?? "{}").host ?? "";
    await d.getByPlaceholder("imap.gmail.com").fill("127.0.0.1");
    await d.getByPlaceholder("ad@gmail.com").fill("ben@example.com");
    await d.locator("input[type=password]").fill("app-password");
    await d.getByRole("button", { name: "Save", exact: true }).click();
    await expect(d.getByText("Saved", { exact: true })).toBeVisible();
    expect(stored()).toBe("127.0.0.1"); // control
    // Whatever way there is: a button for it, or an emptied form.
    const remove = d.getByRole("button", { name: /remove|delete|forget|disconnect/i });
    if (await remove.count()) {
      await remove.first().click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Remove mailbox" }).click();
    }
    else {
      await d.getByPlaceholder("imap.gmail.com").fill("");
      await d.getByPlaceholder("ad@gmail.com").fill("");
      await d.getByRole("button", { name: "Save", exact: true }).click();
    }
    await page.waitForTimeout(500);
    await expect.poll(stored, { timeout: 3000 }).toBe("");
  });
});
