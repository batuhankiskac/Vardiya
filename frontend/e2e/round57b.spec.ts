import type { Browser, Page } from "@playwright/test";
import { readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expect, open, startApp, test } from "./app";
import { connect, nav, pkg, provider } from "./provider";

test.setTimeout(90_000);

/** Runs `body` in an app of its own. */
async function own(browser: Browser, args: string[], body: (page: Page, data: string, url: string) => Promise<void>) {
  const app = await startApp(args);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  try {
    await page.goto(app.url);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await body(page, app.data, app.url);
  } finally {
    await page.close();
    await app.stop();
  }
}
const job = async (page: Page) => {
  await page.getByRole("complementary").first().getByRole("button", { name: /^(Gelen Kutusu|Inbox)/ }).click();
  await page.getByRole("option", { name: /Yoğun Bakım Hemşiresi/ }).first().click();
  await expect(page.locator("[data-job-detail]").getByRole("textbox", { name: "Serbest notlar" }).or(page.getByPlaceholder("Serbest notlar").first())).toBeVisible();
};
const api = (page: Page, id: number, ...args: unknown[]) =>
  page.evaluate(async ([id, args]) => {
    const r = await fetch("/wails/runtime", { method: "POST", headers: { "Content-Type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": String(Math.random()), methodID: id, args } }) });
    return { status: r.status, text: await r.text() };
  }, [id, args] as const);

for (const leave of ["control: click elsewhere, then close", "close with the cursor in the note"]) {
  test(`TestR57B 1 a typed note survives the end of the app (${leave})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, _data, url) => {
      await job(page);
      const note = page.locator("[data-job-detail]").getByPlaceholder("Serbest notlar");
      await note.click();
      await page.keyboard.type("Aradım, Pazartesi dönecekler");
      await page.waitForTimeout(3000); // four times the autosave delay of the letter
      if (leave.startsWith("control")) {
        await page.locator("[data-job-detail] h1").click();
        await page.waitForTimeout(500);
      }
      await page.close({ runBeforeUnload: true });
      const again = await browser.newPage({ viewport: { width: 1280, height: 900 } });
      await again.goto(url);
      await job(again);
      await again.waitForTimeout(500);
      await expect(again.locator("[data-job-detail]").getByPlaceholder("Serbest notlar"), "the note is gone").toHaveValue("Aradım, Pazartesi dönecekler", { timeout: 2000 });
      await again.close();
    });
  });
}

for (const dirty of [false, true]) {
  test(`TestR57B 2 an edit of profile.yaml outside the app is not undone without a word (${dirty ? "form has unsaved edits" : "control: form is clean"})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, data) => {
      const file = path.join(data, "profile.yaml");
      await open(page, "Profil");
      const city = page.getByLabel("Şehir", { exact: true });
      const phone = page.getByLabel("Telefon", { exact: true });
      await expect(city).toBeVisible();
      if (dirty) await phone.fill("+90 555 000 77 88");
      const before = readFileSync(file, "utf8");
      writeFileSync(file, before.replace(/^(\s+)city: .*$/m, "$1city: Eskişehir"));
      expect(readFileSync(file, "utf8")).toContain("Eskişehir");
      await page.evaluate(() => window.dispatchEvent(new Event("focus"))); // back from the editor
      await page.waitForTimeout(700);
      if (!dirty) await phone.fill("+90 555 000 77 88");
      await page.getByRole("button", { name: "Kaydet", exact: true }).filter({ visible: true }).click();
      await page.waitForTimeout(1000);
      const text = readFileSync(file, "utf8");
      const asked = await page.getByText(/dışında|değişti/).filter({ visible: true }).count();
      expect(text.includes("Eskişehir") || asked > 0, "the outside edit was overwritten and nothing was said").toBe(true);
      if (!asked) expect(text).toContain("+90 555 000 77 88");
    });
  });
}

for (const full of [true, false]) {
  test(`TestR57B 3 a date without a year is not called saved (${full ? "control: with the year" : "year left out"})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page) => {
      await job(page);
      const box = page.locator("[data-job-detail]");
      await box.getByLabel("Sonraki adım", { exact: true }).fill("Teknik mülakat");
      const when = box.getByRole("group", { name: "Ne zaman", exact: true }).first();
      await when.getByLabel("Ne zaman: Gün").selectOption("15");
      await when.getByLabel("Ne zaman: Ay").selectOption("3");
      if (full) await when.getByLabel("Ne zaman: Yıl").selectOption(String(new Date().getFullYear() + 1));
      await box.locator("h1").click();
      await page.waitForTimeout(800);
      const saved = await box.locator(".text-ok").filter({ hasText: "Kaydedildi" }).count();
      const shown = await when.getByLabel("Ne zaman: Gün").inputValue();
      await page.reload();
      await job(page);
      await page.waitForTimeout(500);
      const kept = await box.getByRole("group", { name: "Ne zaman", exact: true }).first().getByLabel("Ne zaman: Gün").inputValue();
      expect({ saved, shown, kept }, "'Saved' stood beside a date that was dropped").not.toEqual({ saved: 1, shown: "15", kept: "" });
      if (full) expect(kept).toBe("15");
    });
  });
}

for (const when of ["control: closed during the check", "Escape after it"]) {
  test(`TestR57B 4 jobs found in the mailbox are offered again (${when})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page) => {
      // The mailbox gives its new mails once: the position moves on in CheckIMAP.
      let checks = 0;
      await page.route("**/wails/**", async (r) => {
        if (!(r.request().postData() ?? "").includes("997973409")) return r.continue();
        const first = ++checks === 1;
        if (when.startsWith("control")) await new Promise((f) => setTimeout(f, 1200));
        await r.fulfill({ contentType: "application/json", body: JSON.stringify({ messages: first ? 1 : 0, skipped: 0, more: false, cancelled: false, candidates: first ? [{ key: "k1", source: "linkedin", url: "https://www.linkedin.com/jobs/view/1", title: "Servis Hemşiresi", company: "Örnek", location: "İzmir", exists: false }] : [] }) }).catch(() => {});
      });
      await open(page, "Gelen Kutusu");
      const dialog = page.getByRole("dialog", { name: "E-posta ile ekle" });
      const show = async () => {
        await page.keyboard.press("Control+k");
        await page.getByRole("dialog", { name: "Komut paleti" }).getByRole("combobox").fill("E-posta");
        await page.getByRole("dialog", { name: "Komut paleti" }).getByRole("option", { name: /E-posta/ }).first().click();
        await expect(dialog).toBeVisible();
      };
      await show();
      await dialog.getByRole("tab", { name: "IMAP" }).or(dialog.getByRole("button", { name: "IMAP" })).first().click();
      await dialog.getByPlaceholder("imap.gmail.com").fill("imap.example.com");
      await dialog.getByPlaceholder("ad@gmail.com").fill("a@example.com");
      await dialog.getByRole("button", { name: "Şimdi kontrol et" }).click();
      if (when.startsWith("control")) await page.waitForTimeout(400);
      else await expect(dialog.getByText("Servis Hemşiresi")).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await page.waitForTimeout(1500);
      await show();
      if (!when.startsWith("control")) {
        await dialog.getByRole("tab", { name: "IMAP" }).or(dialog.getByRole("button", { name: "IMAP" })).first().click();
        await dialog.getByRole("button", { name: "Şimdi kontrol et" }).click();
        await page.waitForTimeout(800);
      }
      await expect(dialog.getByText("Servis Hemşiresi"), "the job is never offered again").toBeVisible({ timeout: 2000 });
    });
  });
}

test("TestR57B 5 a mailbox that refuses the hourly reply check is told", async ({ browser }) => {
  await own(browser, ["-lang", "tr"], async (page) => {
    // Nothing listens on port 9: every check fails, as with a withdrawn app password.
    const r = await api(page, 728844448, { host: "127.0.0.1", port: 9, security: "none", username: "a@example.com", folder: "INBOX", senders: [] }, "gizli", false);
    expect(r.status, r.text).toBe(200);
    await page.waitForTimeout(24_000); // the check runs 20 s after the start
    await open(page, "Takip");
    const strip = page.locator("section").filter({ hasText: "E-posta yanıtları" }).filter({ visible: true }).first();
    await expect(strip).toBeVisible();
    await page.waitForTimeout(800);
    const quiet = await strip.innerText();
    await strip.getByRole("button", { name: "Yanıtları tara" }).click();
    await expect(strip.locator(".text-risk")).toBeVisible(); // control: the same failure, asked for by hand
    const told = await strip.locator(".text-risk").innerText();
    expect(quiet, `the strip hid: ${told}`).toMatch(/hata|başarısız|bağlan|refused|kontrol edil/i);
  });
});

for (const broken of [false, true]) {
  test(`TestR57B 6 an automatic backup that fails is told (${broken ? "backups folder cannot be written" : "control"})`, async ({ browser }) => {
    await own(browser, ["-lang", "tr"], async (page, data) => {
      if (broken) {
        rmSync(path.join(data, "backups"), { recursive: true, force: true });
        writeFileSync(path.join(data, "backups"), "");
      }
      await open(page, "Ayarlar");
      await page.getByRole("combobox", { name: /Otomatik yedek/ }).or(page.getByLabel(/^Otomatik yedek/)).first().selectOption("24");
      await page.waitForTimeout(13_000); // the first run is 10 s after the start
      await open(page, "Bugün");
      await open(page, "Ayarlar");
      await page.waitForTimeout(700);
      const text = await page.locator("section").filter({ hasText: "Son otomatik yedek" }).last().innerText();
      if (!broken) expect(text).not.toContain("henüz");
      else expect(text, "nothing says that the backup failed").toMatch(/alınamadı|başarısız|yazılamadı|hata/i);
    });
  });
}

for (const n of [3900, 4600]) {
  test(`TestR57B 7 a pasted interview answer of ${n} characters is not cut without a word`, async ({ browser }) => {
    const p = await provider();
    try {
      await own(browser, ["-lang", "en"], async (page) => {
        await connect(page, p.url);
        await pkg(page);
        await page.getByRole("button", { name: /Interview/ }).filter({ visible: true }).first().click();
        const dialog = page.getByRole("dialog");
        await dialog.getByRole("button", { name: /Generate|Prepare|Create/ }).first().click();
        const area = dialog.locator("textarea").first();
        await expect(area).toBeVisible({ timeout: 15_000 });
        const text = ("I led the night shift and wrote the handover. ".repeat(120)).slice(0, n - 5) + " END.";
        const alone = await dialog.locator("li").first().innerText();
        await area.click();
        await page.evaluate((s) => document.execCommand("insertText", false, s), text);
        const got = (await area.inputValue()).length;
        const now = await dialog.locator("li").first().innerText();
        const told = /4,?000|too long|limit|cut/i.test(now.replace(alone, ""));
        expect(got === text.length || told, `only ${got} of ${text.length} characters arrived and nothing was said`).toBe(true);
      });
    } finally {
      p.close();
    }
  });
}
void nav;
