import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.setTimeout(90_000);

// Round 72, reviewer A. A save of "Edit fields" fails once (locked database, disk). The user
// presses Enter in the same field again: DraftInput remembers that it has sent this text.
for (const c of [
  { name: "the same text again", retype: false, fail: true },
  { name: "control: the text changed and changed back", retype: true, fail: true },
  { name: "control: the first save works", retype: false, fail: false },
])
  test(`R72A saving a field again after an error: ${c.name}`, async ({ browser }) => {
    const app = await startApp(["-lang", "en"]);
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
    page.setDefaultTimeout(6000);
    const q = (s: string) => {
      const db = new DatabaseSync(path.join(app.data, "vardiya.db"));
      try {
        db.exec("PRAGMA busy_timeout=5000");
        return db.prepare(s).all() as Record<string, any>[];
      } finally {
        db.close();
      }
    };
    try {
      await page.goto(app.url);
      let sent = 0;
      await page.route("**/wails/**", async (r) => {
        if (!(r.request().postData() ?? "").includes("Ankara")) return r.continue();
        if (++sent === 1 && c.fail) return r.fulfill({ status: 500, contentType: "text/plain", body: "database is locked" });
        await r.continue();
      });
      const where = "WHERE company LIKE 'Örnek Körfez%'";
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "All", exact: true }).click();
      await page.getByRole("option", { name: /Örnek Körfez/ }).click();
      const d = page.locator("[data-job-detail]");
      await d.getByRole("button", { name: "Edit", exact: true }).click();
      const city = d.getByRole("group", { name: "City" }).getByRole("textbox");
      await city.fill("Ankara");
      await city.press("Enter");
      await expect.poll(() => sent).toBe(1);
      if (c.fail) {
        await expect(d.getByText(/database is locked/)).toBeVisible(); // the error is told
        expect(q(`SELECT city FROM jobs ${where}`)[0].city).not.toBe("Ankara");
      }
      await city.click();
      if (c.retype) {
        await city.press("End");
        await city.pressSequentially("x");
        await city.press("Backspace");
      }
      await city.press("Enter");
      await expect.poll(() => q(`SELECT city FROM jobs ${where}`)[0].city, { timeout: 4000 }).toBe("Ankara");
    } finally {
      await page.close();
      await app.stop();
    }
  });
