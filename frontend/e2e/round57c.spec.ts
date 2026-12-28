import type { Browser, Locator, Page } from "@playwright/test";
import { DatabaseSync } from "node:sqlite";
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expect, startApp, test } from "./app";
import { cfg, connect, nav, provider } from "./provider";

/** Runs `body` in an app of its own. */
async function own(browser: Browser, args: string[], body: (page: Page, data: string) => Promise<void>, size = { width: 1000, height: 700 }) {
  const app = await startApp(args);
  const page = await browser.newPage({ viewport: size, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
const en = ["-lang", "en"];
const focused = (page: Page) => page.evaluate(() => (document.activeElement?.getAttribute("aria-label") || document.activeElement?.textContent || "").trim().slice(0, 40));
const inWindow = (l: Locator) =>
  l.evaluate((e) => {
    const b = e.getBoundingClientRect();
    const at = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
    return !!at && e.contains(at);
  });
const pageShift = (page: Page) => page.evaluate(() => document.documentElement.scrollTop);
const saveView = (page: Page) => page.getByRole("button", { name: "Save view" }).filter({ visible: true }).first();
async function wizard(page: Page) {
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  await expect(w.getByRole("heading", { name: "Drop your CV" })).toBeVisible();
  return w;
}

for (const size of [{ width: 1000, height: 700 }, { width: 1280, height: 800 }]) {
  test(`1a a click on a checkbox of the preferences does not push the app out of the window, ${size.width}`, async ({ browser }) => {
    await own(browser, en, async (page) => {
      await nav(page, "Profile");
      await page.getByRole("button", { name: /^Preferences/ }).filter({ visible: true }).first().click();
      const box = page.locator("label").filter({ has: page.locator("input.sr-only") }).filter({ visible: true }).last();
      await box.scrollIntoViewIfNeeded();
      const menu = page.getByRole("complementary").first().getByRole("button", { name: /^Inbox/ });
      expect(await inWindow(box)).toBe(true); // control: the checkbox is on screen, nothing has to scroll
      expect(await inWindow(menu)).toBe(true); // control
      expect(await pageShift(page)).toBe(0); // control
      const b = (await box.boundingBox())!;
      await page.mouse.click(b.x + 30, b.y + 10);
      await page.waitForTimeout(300);
      await page.mouse.move(500, 200);
      await page.mouse.wheel(0, -2000); // the user cannot scroll back
      await page.waitForTimeout(300);
      expect.soft(await pageShift(page), "the whole app moved up by").toBe(0);
      expect(await inWindow(menu), "the menu is still in the window").toBe(true);
    }, size);
  });
}

test("1b Tab shows the focused checkbox of the wizard", async ({ browser }) => {
  await own(browser, ["empty"], async (page) => {
    const w = page.getByRole("dialog", { name: "Vardiya setup" });
    await w.getByRole("button", { name: "Start" }).click();
    await w.getByRole("button", { name: "Continue" }).click();
    await expect(w.getByRole("checkbox").first()).toBeAttached();
    const last = w.getByRole("textbox").last();
    await last.focus();
    expect(await inWindow(last)).toBe(true); // control: a text field is scrolled to
    const hidden: string[] = [];
    for (let i = 0; i < 12; i++) {
      await page.keyboard.press("Tab");
      const label = w.locator("label").filter({ has: page.locator("input:focus") });
      if ((await label.count()) && !(await inWindow(label))) hidden.push((await label.textContent())!);
    }
    expect(hidden, "focused but not on screen").toEqual([]);
  });
});

test("2 after saving an answer by keyboard Tab goes on from there", async ({ browser }) => {
  const p = await provider();
  try {
    await own(browser, en, async (page) => {
      await connect(page, p.url);
      await nav(page, "Inbox");
      await page.getByRole("button", { name: "More", exact: true }).click();
      await page.getByRole("menuitem", { name: /interview/i }).click();
      const d = page.getByRole("dialog");
      await d.getByRole("button", { name: "Generate questions" }).click();
      await expect(d.getByRole("textbox")).toHaveCount(12);
      await d.getByRole("textbox").nth(5).fill("My answer");
      await page.keyboard.press("Tab");
      expect(await focused(page)).toBe("Save"); // control: Tab works inside the dialog
      await page.keyboard.press("Enter");
      await expect(d.getByText("12 questions, 1 answered")).toBeVisible(); // control: saved
      await page.waitForTimeout(300);
      await page.keyboard.press("Tab");
      expect(await focused(page)).toBe("Get feedback");
    });
  } finally {
    p.close();
  }
});

test("3 jobs found in the mailbox survive Escape", async ({ browser }) => {
  await own(browser, en, async (page) => {
    // The mailbox answers once: its position has moved on after a check (services/email.go CheckIMAP).
    let checks = 0;
    await page.route("**/wails/runtime**", async (r) => {
      const call = r.request().url() + (r.request().postData() ?? "");
      if (call.includes("728844448")) return r.fulfill({ contentType: "application/json", body: "null" }); // SaveIMAP
      if (!call.includes("997973409")) return r.continue(); // CheckIMAP
      const candidates = checks++ ? [] : [1, 2].map((i) => ({ key: `linkedin:${i}`, site: "linkedin", source: "email:linkedin", url: `https://www.linkedin.com/jobs/view/${i}`, title: `Mail job ${i}`, company: "C", location: "İzmir", snippet: "", postedAt: "", subject: "", from: "", fetchPage: false, exists: false, count: 1 }));
      return r.fulfill({ contentType: "application/json", body: JSON.stringify({ messages: candidates.length ? 1 : 0, skipped: 0, candidates, cancelled: false, more: false }) });
    });
    await nav(page, "Inbox");
    const d = page.getByRole("dialog");
    const openDialog = async () => {
      await page.getByRole("button", { name: "Add", exact: true }).filter({ visible: true }).click();
      await page.getByRole("menuitem", { name: /email/i }).click();
      await d.getByRole("tab", { name: "IMAP" }).click();
    };
    const check = async () => {
      await d.getByLabel(/Server/).fill("imap.example.com");
      await d.getByLabel(/Username/).fill("a@example.com");
      await d.getByRole("button", { name: "Check now" }).click();
    };
    await openDialog();
    await check();
    await expect(d.getByText(/Mail job/)).toHaveCount(2); // control
    await page.keyboard.press("Escape");
    await expect(d).toHaveCount(0);
    await openDialog();
    await check();
    await expect.poll(() => checks).toBe(2); // control: the mailbox has nothing new to say
    await expect(d.getByText(/Mail job/), "the found jobs are gone").toHaveCount(2, { timeout: 2000 });
  });
});

test("4 the wizard shows why Continue does not go on", async ({ browser }) => {
  await own(browser, en, async (page, data) => {
    const file = path.join(data, "profile.yaml");
    const text = readFileSync(file, "utf8");
    expect(text).toMatch(/email: .*/); // control
    writeFileSync(file, text.replace(/email: .*/, "email: not-an-address"));
    const w = await wizard(page);
    await w.getByRole("button", { name: "Continue" }).click();
    await expect(w.getByRole("heading", { name: "What are you looking for?" })).toBeVisible();
    await w.getByRole("button", { name: "Continue" }).click();
    const why = w.getByText(/the profile is invalid/);
    await expect(why).toHaveCount(1); // control: refused, and the reason is in the page
    await expect(w.getByRole("heading", { name: "What are you looking for?" })).toBeVisible(); // control: no step further
    expect(await inWindow(why), "the reason is on screen").toBe(true);
  });
});

test("5 Continue does not pass over a pasted CV", async ({ browser }) => {
  const p = await provider();
  try {
    await own(browser, en, async (page) => {
      await connect(page, p.url);
      const w = await wizard(page);
      await w.getByRole("button", { name: /No file/ }).click();
      await w.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\n".repeat(10));
      await expect(w.getByRole("button", { name: "Analyse" })).toBeEnabled(); // control: it could be read
      cfg.calls.length = 0;
      await w.getByRole("button", { name: "Continue" }).click();
      await page.waitForTimeout(800);
      const left = await w.getByRole("heading", { name: "What are you looking for?" }).isVisible();
      expect(left && !cfg.calls.includes("cv_import"), "went on, the CV was not read and nothing said so").toBe(false);
    });
  } finally {
    p.close();
  }
});

for (const theme of ["dark", "light"]) {
  test(`6 a filtered-out job is readable, ${theme}`, async ({ browser }) => {
    await own(browser, en, async (page, data) => {
      const db = new DatabaseSync(path.join(data, "vardiya.db"), { timeout: 5000 });
      db.exec("UPDATE jobs SET match_status = 'filtered_out', match_profile = 'x' WHERE title = 'Sorumlu Hemşire'");
      db.close();
      await page.evaluate((t) => document.documentElement.setAttribute("data-theme", t), theme);
      await nav(page, "Inbox");
      const ratio = (name: RegExp) =>
        page.getByRole("option", { name }).getByText("İzmir", { exact: true }).evaluate((e) => {
          const g = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
          const rgba = (c: string) => {
            g.clearRect(0, 0, 1, 1);
            g.fillStyle = c;
            g.fillRect(0, 0, 1, 1);
            const d = g.getImageData(0, 0, 1, 1).data;
            return [d[0], d[1], d[2], d[3] / 255];
          };
          const over = (a: number[], b: number[]) => [0, 1, 2].map((i) => a[i] * a[3] + b[i] * (1 - a[3])).concat(1);
          const chain: Element[] = [];
          for (let p: Element | null = e; p; p = p.parentElement) chain.unshift(p);
          const paint = (i: number, back: number[], text: boolean): number[] => {
            if (i === chain.length) return text ? over(rgba(getComputedStyle(e).color), back) : back;
            const s = getComputedStyle(chain[i]);
            const c = paint(i + 1, over(rgba(s.backgroundColor), back), text);
            return over([c[0], c[1], c[2], Number(s.opacity)], back);
          };
          const lum = (c: number[]) => [0.2126, 0.7152, 0.0722].reduce((sum, w, i) => sum + w * (c[i] / 255 <= 0.03928 ? c[i] / 255 / 12.92 : ((c[i] / 255 + 0.055) / 1.055) ** 2.4), 0);
          const [a, b] = [true, false].map((t) => lum(paint(0, [255, 255, 255, 1], t)));
          return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
        });
      await expect(page.getByRole("option", { name: /Sorumlu Hemşire/ }).getByText("Filtered out")).toBeVisible(); // control
      expect(await ratio(/Acil Tıp Teknisyeni/)).toBeGreaterThanOrEqual(4.5); // control: the row of another job
      expect(await ratio(/Sorumlu Hemşire/)).toBeGreaterThanOrEqual(4.5);
    });
  });
}

test("7 a view stored late does not close the reopened dialog", async ({ browser }) => {
  await own(browser, en, async (page) => {
    await nav(page, "Inbox");
    let held = 0;
    await page.route("**/wails/runtime**", async (r) => {
      if (/First view/.test(r.request().postData() ?? "") && !held++) await new Promise((x) => setTimeout(x, 1500));
      await r.continue();
    });
    const d = page.getByRole("dialog");
    await saveView(page).click();
    await d.getByRole("textbox").fill("First view");
    await page.keyboard.press("Enter");
    await expect.poll(() => held).toBeGreaterThan(0); // control: the answer is on its way
    await page.keyboard.press("Escape");
    await expect(d).toHaveCount(0);
    await saveView(page).click();
    await d.getByRole("textbox").fill("Second view");
    await expect(d).toBeVisible(); // control
    await expect(page.getByRole("complementary").first().getByRole("button", { name: "First view" })).toBeVisible(); // the late answer
    await page.waitForTimeout(300);
    expect(await d.count(), "the dialog being typed in").toBe(1);
  });
});

test("8 Escape closes the list of shortcuts over the wizard", async ({ browser }) => {
  await own(browser, ["empty"], async (page) => {
    await expect(page.getByRole("dialog", { name: "Vardiya setup" })).toBeVisible();
    const list = page.getByRole("dialog", { name: "Keyboard shortcuts" });
    await page.keyboard.press("?");
    await expect(list).toBeVisible();
    await expect(list.getByText("Close a dialog or the palette")).toBeVisible(); // control: Esc is promised there
    await page.keyboard.press("Escape");
    await expect(list).toHaveCount(0, { timeout: 1500 });
  });
});
