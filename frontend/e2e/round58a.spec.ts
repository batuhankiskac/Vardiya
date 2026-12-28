import type { Browser, Page } from "@playwright/test";
import { expect, open, startApp, test } from "./app";
import { cfg, connect, provider } from "./provider";

test.setTimeout(90_000);

async function own(browser: Browser, args: string[], body: (page: Page) => Promise<void>) {
  const app = await startApp(args);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await body(page);
  } finally {
    await page.close();
    await app.stop();
  }
}

for (const [back, how] of [[false, "control: Continue goes on after the CV was accepted"], [true, "Back and Continue after the CV was accepted"]] as const) {
  test(`TestR58A 1 an accepted CV is not read again (${how})`, async ({ browser }) => {
    const p = await provider();
    try {
      await own(browser, ["-lang", "en"], async (page) => {
        await connect(page, p.url);
        await page.keyboard.press("Control+k");
        await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
        await page.keyboard.press("Enter");
        const w = page.getByRole("dialog", { name: "Vardiya setup" });
        await w.getByRole("button", { name: "Start" }).click();
        await w.getByRole("button", { name: /No file/ }).click();
        await w.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\n".repeat(10));
        cfg.calls.length = 0;
        const go = w.getByRole("button", { name: "Continue", exact: true });
        const reads = () => cfg.calls.filter((c) => c === "cv_import").length;
        const prefs = w.getByRole("heading", { name: "What are you looking for?" });
        await go.click();
        await expect.poll(reads).toBe(1); // control
        await expect(go).toBeEnabled();
        await go.click(); // accepts the proposal
        await expect(prefs).toBeVisible(); // control
        if (back) {
          await w.getByRole("button", { name: "Back", exact: true }).click();
          await expect(w.getByRole("heading", { name: "Drop your CV" })).toBeVisible();
          await page.waitForTimeout(500);
          await go.click();
          await page.waitForTimeout(1200);
        }
        expect(await w.getByRole("heading", { level: 2 }).first().innerText(), "where Continue leads").toBe("What are you looking for?");
      });
    } finally {
      p.close();
    }
  });
}

for (const [how, day, month, want] of [
  ["control: picked with the mouse", "30", "12", "2026-12-30"],
  ["month reached with the arrow keys", "30", "keys", "2026-12-30"],
  ["a wrong month corrected", "30", "1,12", "2026-12-30"],
  ["control: 28 February", "28", "2", "2027-2-28"],
  ["29 February", "29", "2", "2028-2-29"],
] as const) {
  test(`TestR58A 2 a date without a year is the next such day (${how})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page) => {
      await page.clock.setFixedTime(new Date("2026-12-28T10:00:00"));
      await open(page, "Gelen Kutusu");
      await page.getByRole("option", { name: /Yoğun Bakım Hemşiresi/ }).first().click();
      const when = page.locator("[data-job-detail]").getByRole("group", { name: "Ne zaman", exact: true }).first();
      const [d, m, y] = ["Gün", "Ay", "Yıl"].map((n) => when.getByLabel(`Ne zaman: ${n}`));
      expect(await y.inputValue()).toBe(""); // control: no date yet
      await d.selectOption(day);
      if (month === "keys") {
        await m.focus();
        for (let i = 0; i < 12; i++) await page.keyboard.press("ArrowDown");
      } else for (const x of month.split(",")) await m.selectOption(x);
      expect(`${await y.inputValue()}-${await m.inputValue()}-${await d.inputValue()}`).toBe(want);
    });
  });
}

for (const escape of [false, true]) {
  test(`TestR58A 3 jobs the user unticked stay unticked (${escape ? "Escape and open again" : "control: no Escape"})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page) => {
      const c = (i: number) => ({ key: `k${i}`, source: "linkedin", url: `https://www.linkedin.com/jobs/view/${i}`, title: `Servis Hemşiresi ${i}`, company: "Örnek", location: "İzmir", exists: false });
      await page.route("**/wails/**", async (r) => {
        if (!(r.request().postData() ?? "").includes("997973409")) return r.continue();
        await r.fulfill({ contentType: "application/json", body: JSON.stringify({ messages: 1, skipped: 0, more: false, cancelled: false, candidates: [c(1), c(2), c(3)] }) });
      });
      await open(page, "Gelen Kutusu");
      const dialog = page.getByRole("dialog", { name: "E-posta ile ekle" });
      const show = async () => {
        await page.keyboard.press("Control+k");
        const palette = page.getByRole("dialog", { name: "Komut paleti" });
        await palette.getByRole("combobox").fill("E-posta");
        await palette.getByRole("option", { name: /E-posta/ }).first().click();
        await expect(dialog).toBeVisible();
      };
      await show();
      await dialog.getByRole("tab", { name: "IMAP" }).or(dialog.getByRole("button", { name: "IMAP" })).first().click();
      await dialog.getByPlaceholder("imap.gmail.com").fill("imap.example.com");
      await dialog.getByPlaceholder("ad@gmail.com").fill("a@example.com");
      await dialog.getByRole("button", { name: "Şimdi kontrol et" }).click();
      const tick = (i: number) => dialog.getByRole("checkbox", { name: `Servis Hemşiresi ${i}` });
      await expect(tick(1)).toBeChecked();
      await tick(1).uncheck();
      await tick(2).uncheck();
      if (escape) {
        await page.keyboard.press("Escape");
        await expect(dialog).toBeHidden();
        await show();
        await expect(tick(3)).toBeVisible(); // control: they are offered again
      }
      expect([await tick(1).isChecked(), await tick(2).isChecked(), await tick(3).isChecked()]).toEqual([false, false, true]);
    });
  });
}
