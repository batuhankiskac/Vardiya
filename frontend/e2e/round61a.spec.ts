// "s" pressed twice while the first change is being stored (InboxPage `pending`).
import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import { expect, startApp, test } from "./app";

const job = "Fizyoterapist";

for (const [name, before, wait, end] of [
  ["1a a hidden application, s twice (control: one after the other)", "applied", 1500, "applied"],
  ["1b a hidden application, s twice while the first is being stored", "applied", 150, "applied"],
  ["2a a saved job, s twice (control: one after the other)", "saved", 1500, "saved"],
  ["2b a saved job, s twice while the first is being stored", "saved", 150, "saved"],
] as const) {
  test(name, async ({ browser }) => {
    const app = await startApp(["-lang", "en"]);
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    const database = () => new DatabaseSync(path.join(app.data, "vardiya.db"), { timeout: 5000 });
    try {
      const db = database();
      const { id } = db.prepare("SELECT id FROM jobs WHERE title = ?").get(job) as { id: number };
      const state = before === "applied" ? "hidden" : "saved";
      const put = db.prepare("INSERT INTO job_state_history (job_id, from_state, to_state, at) VALUES (?, ?, ?, ?)");
      put.run(id, "new", before, "2026-12-01T10:00:00Z");
      if (state === "hidden") put.run(id, before, "hidden", "2026-12-02T10:00:00Z");
      db.prepare("UPDATE jobs SET user_state = ? WHERE id = ?").run(state, id);
      db.close();

      await page.goto(app.url);
      await page.getByRole("complementary").first().getByRole("button", { name: /^Inbox/ }).click();
      await page.getByRole("button", { name: "All", exact: true }).click();
      const row = page.getByRole("listbox").getByRole("option").filter({ hasText: job });
      if (state === "hidden") {
        const view = page.getByRole("combobox", { name: "View" });
        if (!(await view.isVisible())) await page.locator("button[aria-pressed]", { hasText: /filter/i }).first().click();
        await view.selectOption("hidden");
      }
      await row.click();
      await expect(page.locator("[data-job-detail]").getByRole("heading", { level: 1 })).toHaveText(job);
      await page.route("**/wails/**", async (r) => {
        await new Promise((f) => setTimeout(f, 200));
        await r.fallback();
      });
      await page.keyboard.press("s");
      await page.waitForTimeout(wait);
      await page.keyboard.press("s");
      await page.waitForTimeout(2500);
      const now = database();
      const got = now.prepare("SELECT user_state state FROM jobs WHERE id = ?").get(id) as { state: string };
      now.close();
      expect(got.state).toBe(end);
    } finally {
      await page.close();
      await app.stop();
    }
  });
}
