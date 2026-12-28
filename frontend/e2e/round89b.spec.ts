import type { Browser, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readdirSync } from "node:fs";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(120_000);
async function own(browser: Browser, body: (page: Page, data: string, url: string) => Promise<void>, lang = "en", size = { width: 1500, height: 900 }) {
  const app = await startApp(["-lang", lang]);
  const ctx = await browser.newContext({ viewport: size, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  try {
    await page.goto(app.url);
    await body(page, app.data, app.url);
  } finally {
    await ctx.close();
    await app.stop();
  }
}
const sql = (data: string, q: string) => execFileSync("python3", ["-c", "import sqlite3,sys;c=sqlite3.connect(sys.argv[1],timeout=20);r=c.executescript(sys.argv[2]) if ';' in sys.argv[2] else c.execute(sys.argv[2]).fetchall();c.commit();print(r)", data + "/" + readdirSync(data).find((f) => f.endsWith(".db")), q]).toString();
// F1: a decimal comma must not disappear from a number.
for (const [typed, want] of [["3,20", "3.2"], ["3.20", "3.2"], ["3.05", "3.05"]] as const) {
  test(`average ${typed}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await nav(page, "Profil");
      await page.getByRole("button", { name: "Eğitim", exact: true }).click();
      const gpa = page.getByLabel("Not ortalaması").first();
      await gpa.fill("");
      await gpa.pressSequentially(typed);
      await page.getByLabel(/ölçe|ölçek/i).first().fill("100");
      await page.getByRole("button", { name: "Kaydet", exact: true }).click();
      await page.waitForTimeout(800);
      const y = execFileSync("sh", ["-c", `grep -rhoE "gpa: *[0-9.]+" ${data} | head -3`]).toString();
      expect(y.trim()).toBe(`gpa: ${want}`);
    }, "tr");
  });
}
for (const [typed, want] of [["2,5", 2.5], ["2.5", 2.5]] as const) {
  test(`weight ${typed}`, async ({ browser }) => {
    await own(browser, async (page, data) => {
      await nav(page, "Profile");
      await page.getByRole("button", { name: /^Match/ }).click();
      const w = page.getByLabel("Required (must) weight");
      await w.fill("");
      await w.pressSequentially(typed);
      await page.getByRole("button", { name: "Save", exact: true }).last().click();
      await expect(page.getByText(/^Saved/).last()).toBeVisible();
      const s = sql(data, "select value from settings where key like 'match%'");
      expect(s).toContain(`"must":${want}`);
    });
  });
}
