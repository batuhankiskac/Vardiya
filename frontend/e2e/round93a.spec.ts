import { DatabaseSync } from "node:sqlite";
import path from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { nav } from "./provider";

test.describe.configure({ mode: "default" });
test.setTimeout(60_000);

async function own(browser: Browser, lang: string, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", lang]);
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

// A grade pasted over the old one, as it stands in a transcript.
for (const [name, start, paste, want] of [
  ["control: no scale", "3,42", "3,55", "3,55"],
  ["control: a longer text", "3,42", "3,55 / 4", "3,55"],
  ["one character longer than the old value", "3,42", "3,5/4", "3,5"],
  ["out of 100", "72,50", "85/100", "85"],
] as const)
  test(`R93A paste over the old grade: ${name}`, async ({ browser }) => {
    await own(browser, "tr", async (page) => {
      await nav(page, "Profil");
      await page.getByRole("button", { name: "Eğitim", exact: true }).click();
      const gpa = page.getByLabel("Not ortalaması").first();
      await gpa.fill(start);
      await gpa.press("ControlOrMeta+a");
      await page.evaluate((s) => document.execCommand("insertText", false, s), paste); // what a paste does
      expect(await gpa.inputValue()).toBe(want);
    });
  });

// One click beside "Save" must not drop the mailbox and its app password unasked.
for (const answer of ["not pressed (control)", "pressed"])
  test(`R93A the mailbox stands until the user agrees: ${answer}`, async ({ browser }) => {
    await own(browser, "en", async (page, data) => {
      const stored = () => {
        const db = new DatabaseSync(path.join(data, "vardiya.db"));
        try { return JSON.parse((db.prepare("SELECT value v FROM settings WHERE key='email.imap.config'").get() as any)?.v ?? "{}").host ?? ""; } finally { db.close(); }
      };
      await nav(page, "Inbox");
      await page.getByRole("button", { name: /^Add/ }).filter({ visible: true }).first().click();
      await page.getByRole("menuitem", { name: "Add from email" }).click();
      const d = page.getByRole("dialog").first();
      await d.getByRole("tab", { name: "IMAP" }).or(d.getByRole("button", { name: "IMAP", exact: true })).first().click();
      await d.getByPlaceholder("imap.gmail.com").fill("127.0.0.1");
      await d.getByPlaceholder("ad@gmail.com").fill("ben@example.com");
      await d.locator("input[type=password]").fill("app-password");
      await d.getByRole("button", { name: "Save", exact: true }).click();
      await expect(d.getByText("Saved", { exact: true })).toBeVisible();
      if (answer === "pressed") await d.getByRole("button", { name: "Remove mailbox" }).click();
      await page.waitForTimeout(700);
      expect(stored()).toBe("127.0.0.1");
    });
  });
