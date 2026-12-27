// Job states, keyboard use and small windows; round 43 of .bughunt/ledger.md.
// The tests share one data folder, so each works on a job of its own.
import { expect, open, test } from "./app";
import type { Page } from "@playwright/test";

const row = (p: Page, t: string) => p.getByRole("listbox", { name: "İlanlar" }).getByRole("option").filter({ hasText: t }).first();
const detail = (p: Page) => p.locator("[data-job-detail]");
const openRow = async (p: Page, t: string) => {
  await open(p, "Gelen Kutusu");
  await p.getByRole("button", { name: "Tümü", exact: true }).click();
  await row(p, t).click();
  await expect(detail(p).getByRole("heading", { level: 1, name: t })).toBeVisible();
};
const jobState = (p: Page) => detail(p).locator("select").first();
const panel = (p: Page) => p.getByRole("complementary").last(); // tracker side panel
const weekly = (p: Page, label: string) => p.locator("main dl div").filter({ hasText: label }).locator("visible=true").locator("dd");

test("s keeps an applied job applied", async ({ page }) => {
  await openRow(page, "İş Yeri Hemşiresi");
  await expect(jobState(page)).toHaveValue("applied");
  await page.keyboard.press("s");
  await page.waitForTimeout(500);
  await expect(jobState(page)).toHaveValue("applied");
  await expect(detail(page).getByRole("button", { name: "Kaydet", exact: true }).first()).toBeDisabled();
});

test("hiding and showing gives the state back", async ({ page }) => {
  await openRow(page, "Muhasebe Uzmanı");
  await jobState(page).selectOption("interview");
  await expect(jobState(page)).toHaveValue("interview");
  await page.waitForTimeout(500);
  await detail(page).getByRole("button", { name: "Gizle", exact: true }).click();
  await expect(row(page, "Muhasebe Uzmanı")).toHaveCount(0);
  const view = page.locator("select:has(option[value=hidden]):has(option[value=saved]):not(:has(option[value=applied]))");
  if (!(await view.isVisible())) await page.getByRole("button", { name: "Filtreler" }).click();
  await view.selectOption("hidden");
  await row(page, "Muhasebe Uzmanı").click();
  await detail(page).getByRole("button", { name: "Göster", exact: true }).click();
  await expect(row(page, "Muhasebe Uzmanı")).toHaveCount(0);
  await view.selectOption("");
  await row(page, "Muhasebe Uzmanı").click();
  await expect(jobState(page)).toHaveValue("interview");
});

test("arrow keys in the open menu do not change the job", async ({ page }) => {
  await openRow(page, "Fizyoterapist");
  await detail(page).getByRole("button", { name: "Diğer", exact: true }).focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("ArrowDown");
  await expect(detail(page).getByRole("menuitem").first()).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toHaveAccessibleName(/Fizyoterapist/);
});

test("choosing a state with the arrow keys does not record the states passed", async ({ page }) => {
  await open(page, "Takip");
  await page.getByRole("button", { name: /Servis Hemşiresi/ }).click();
  const state = panel(page).locator("select").first();
  const before = await weekly(page, "Teklif").innerText();
  await state.focus();
  for (let i = 0; i < 5; i++) {
    await page.keyboard.press("ArrowDown");
    await page.waitForTimeout(i % 2 ? 300 : 20);
  }
  await page.keyboard.press("Tab");
  await expect(state).toHaveValue("rejected");
  await page.waitForTimeout(500);
  await expect(state).toHaveValue("rejected");
  await expect(weekly(page, "Teklif")).toHaveText(before);
});

test("an offer set by mistake leaves the weekly count", async ({ page }) => {
  await openRow(page, "Grafik Tasarımcı");
  await jobState(page).selectOption("interview");
  await page.waitForTimeout(500);
  await open(page, "Takip");
  await page.getByRole("button", { name: /Grafik Tasarımcı/ }).click();
  const state = panel(page).locator("select").first();
  const before = Number(await weekly(page, "Teklif").innerText());
  await state.selectOption("offer");
  await expect(weekly(page, "Teklif")).toHaveText(String(before + 1));
  await state.selectOption("interview");
  await expect(weekly(page, "Teklif")).toHaveText(String(before));
});

test("shortcuts work after a click on a filter", async ({ page }) => {
  await openRow(page, "Yoğun Bakım Hemşiresi"); // viewport 1280: filter column open
  await page.locator("label").filter({ hasText: "Tam zamanlı" }).locator("visible=true").first().click();
  await page.waitForTimeout(600);
  await page.keyboard.press("j");
  await expect(detail(page).getByRole("heading", { level: 1, name: "Yoğun Bakım Hemşiresi", exact: true })).toHaveCount(0);
});

test("a choice taken back before the reload is stored", async ({ page }) => {
  await open(page, "Takip");
  await page.getByRole("button", { name: /Servis Hemşiresi/ }).click();
  const state = panel(page).locator("select").first();
  await expect(state).toBeVisible();
  const was = await state.inputValue();
  await page.route("**/wails/**", async (r) => { await new Promise((f) => setTimeout(f, 300)); await r.continue(); });
  await state.selectOption("rejected");
  await page.waitForTimeout(100);
  await state.selectOption(was);
  await page.waitForTimeout(3000);
  await expect(state).toHaveValue(was, { timeout: 1000 }); // received "rejected"
});

test("Enter on a filter checkbox does not open the posting", async ({ page }) => {
  await open(page, "Gelen Kutusu");
  await page.getByRole("button", { name: "Tümü", exact: true }).click();
  await row(page, "Fizyoterapist").click();
  await expect(detail(page).getByRole("heading", { level: 1, name: "Fizyoterapist" })).toBeVisible();
  let calls: string[] = [];
  page.on("request", (r) => calls.push(r.postData() ?? ""));
  const box = page.locator("label").filter({ hasText: "Tam zamanlı" }).locator("input[type=checkbox]").locator("visible=true").first();
  await box.focus();
  await page.waitForTimeout(500);
  calls = [];
  await page.keyboard.press("Enter");
  await page.waitForTimeout(700);
  expect(calls.filter((c) => c.includes("ilan.example.com"))).toEqual([]); // received OpenURL("https://ilan.example.com/1006")
});

test("closing the panel after a state change gives the focus back", async ({ page }) => {
  await open(page, "Takip");
  const card = page.getByRole("button", { name: /Örnek Çelik/ });
  await card.focus();
  await page.keyboard.press("Enter");
  const state = panel(page).locator("select").first();
  const was = await state.inputValue();
  await state.selectOption(was === "applied" ? "interview" : "applied");
  await page.waitForTimeout(700);
  await panel(page).getByRole("button", { name: "Kapat" }).press("Enter");
  await expect(panel(page).getByRole("button", { name: "Kapat" })).toHaveCount(0);
  await expect(card).toBeFocused({ timeout: 1000 });
});

test("closing the tracker panel gives the focus back", async ({ page }) => {
  await open(page, "Takip");
  const card = page.getByRole("button", { name: /Örnek Çelik/ });
  for (const close of ["Kapat", "Escape"]) {
    await card.focus();
    await page.keyboard.press("Enter");
    await expect(panel(page).getByRole("button", { name: "Kapat" })).toBeVisible();
    if (close === "Escape") await page.keyboard.press("Escape");
    else await panel(page).getByRole("button", { name: close }).press("Enter");
    await expect(panel(page).getByRole("button", { name: "Kapat" })).toHaveCount(0);
    await expect(card).toBeFocused();
  }
});

for (const theme of ["dark", "light"]) {
  test(`the age in the selected row is readable, ${theme}`, async ({ page }) => {
    await page.evaluate((th) => document.documentElement.setAttribute("data-theme", th), theme);
    await openRow(page, "Depo Operasyon Görevlisi");
    const ratio = await row(page, "Depo Operasyon Görevlisi").evaluate((el) => {
      const lum = (c: string) => {
        const [r, g, b] = c
          .match(/[\d.]+/g)!
          .map((v) => Number(v) / 255)
          .map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      const a = lum(getComputedStyle(el.querySelector("span.text-right")!).color);
      const b = lum(getComputedStyle(el).backgroundColor);
      return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    });
    expect(ratio).toBeGreaterThanOrEqual(4.5);
  });
}

test.describe("smallest window", () => {
  test.use({ viewport: { width: 960, height: 600 } });
  test("the detail controls stay in the window with the filters open", async ({ page }) => {
    await openRow(page, "Acil Tıp Teknisyeni");
    await page.getByRole("button", { name: "Filtreler" }).click();
    await detail(page).getByRole("button", { name: "Düzenle", exact: true }).first().click();
    const right = await detail(page).locator("input, select, button").evaluateAll((els) => Math.max(...els.map((e) => e.getBoundingClientRect().right)));
    expect(right).toBeLessThanOrEqual(page.viewportSize()!.width);
  });
  test("tracker header is not covered by the panel", async ({ page }) => {
    await open(page, "Takip");
    await page.getByRole("button", { name: /Örnek Çelik/ }).click();
    const left = (await panel(page).boundingBox())!.x;
    const b = (await page.getByRole("button", { name: /Takvimi dışa aktar/ }).boundingBox())!;
    expect(b.x + b.width).toBeLessThanOrEqual(left);
  });
});
