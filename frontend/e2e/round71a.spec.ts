import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { expect, startApp, test } from "./app";
import { connect } from "./provider";

test.setTimeout(90_000);

// Round 71, reviewer A. A saved plan is made again. The line "The plan is ready" is hidden when
// the open plan has the same skill, but the one opened from the list meanwhile is the old one.
let srv: Server;
let url = "";
let delay = 0;
let n = 0;
test.beforeAll(async () => {
  srv = createServer((req, res) => {
    let body = "";
    req.on("data", (b) => (body += b));
    req.on("end", () => {
      const v = body.includes("SKILL TO LEARN") ? ++n : n;
      const plan = { summary_tr: `Summary v${v}`, weeks: [1, 2].map((w) => ({ goal_tr: `Goal ${w}`, tasks_tr: [`Task ${w} v${v}`], resources: [] })), project: { title_tr: "P", description_tr: "D", deliverables_tr: [], fact_hint_tr: "" } };
      setTimeout(() => {
        res.writeHead(200, { "content-type": "application/json" });
        res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(plan) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, delay);
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(srv.address() as AddressInfo).port}/v1`;
});
test.afterAll(() => void srv.close());

for (const look of [false, true])
  test(`R71A a plan made again ${look ? "while its old version is open is shown or told" : "is shown (control)"}`, async ({ browser }) => {
    const app = await startApp(["-lang", "en"]);
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
    page.setDefaultTimeout(6000);
    try {
      await page.goto(app.url);
      const db = new DatabaseSync(path.join(app.data, "vardiya.db"));
      db.prepare("UPDATE jobs SET skills_required = ?").run('["Welding","Beekeeping"]');
      db.close();
      delay = 0;
      n = 0;
      await connect(page, url);
      const main = page.locator("main");
      await page.getByRole("complementary").first().getByRole("button", { name: /^Insights/ }).click();
      await page.getByRole("tab", { name: "Skills" }).click();
      await main.getByRole("button", { name: "Learning plan", exact: true }).filter({ visible: true }).first().click();
      await main.getByRole("button", { name: "Save plan" }).click();
      const saved = main.locator("aside button").filter({ visible: true });
      await expect(saved).toHaveCount(1);
      await expect(main.getByText("Summary v1")).toBeVisible(); // control
      delay = 2500;
      await main.getByRole("button", { name: "Regenerate" }).click();
      const dialog = page.getByRole("dialog").or(page.getByRole("alertdialog"));
      await dialog.getByRole("button", { name: "Regenerate" }).click();
      const line = main.getByText(/^Preparing a plan for/);
      await expect(line).toBeVisible();
      if (look) await saved.first().click();
      await expect(line).toHaveCount(0, { timeout: 8000 }); // control: it is ready
      await page.waitForTimeout(300);
      await expect(main.getByText("Summary v2").or(main.getByText(/^The plan for .* is ready/)).first()).toBeVisible({ timeout: 1500 });
    } finally {
      await page.close();
      await app.stop();
    }
  });
