/** Bug hunt round 94, reviewer B: what the app says to somebody without a profile, and a CV reading left behind. */
import { test, expect, type Browser, type Page } from "@playwright/test";
import { provider as cvProvider } from "./provider";
import { boards, connect, nav, sql, start, svc } from "./r94bkit";

test.setTimeout(60_000);
let b: Awaited<ReturnType<typeof boards>>;
let cv: Awaited<ReturnType<typeof cvProvider>>;
test.beforeAll(async () => void ([b, cv] = await Promise.all([boards(), cvProvider()])));
test.afterAll(() => (b.close(), cv.close()));
const noProfile = ["-profile", ""];

async function own(browser: Browser, more: string[], llm: boolean, body: (page: Page, data: string) => Promise<void>) {
  const app = await start(b, "en", more);
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 950 }, locale: "en-GB", timezoneId: "Europe/Istanbul" });
  try {
    const page = await ctx.newPage();
    page.setDefaultTimeout(8000);
    await page.goto(app.url);
    if (llm) await connect(page, cv.url);
    await body(page, app.data);
  } finally {
    await ctx.close();
    await app.stop();
  }
}

// Autopilot does nothing without a profile. "Run now" says "Autopilot is running…" and
// the card goes on: "It hasn't run yet. It processes new jobs after the next fetch."
test("R94B autopilot without a profile says what it waits for", async ({ browser }) => {
  await own(browser, noProfile, true, async (page) => {
    await svc(page, "AutopilotService.SaveSettings", { ...(await svc(page, "AutopilotService.Settings")), enabled: true });
    await nav(page, "Today");
    const card = page.locator("section").filter({ has: page.getByRole("heading", { name: "Autopilot", exact: true }) }).last();
    await card.getByRole("button", { name: "Run now" }).click();
    await expect(card, "the reason").toContainText(/profile/i, { timeout: 3000 });
  });
});
test("R94B control: autopilot with a profile that has not run asks for none", async ({ browser }) => {
  await own(browser, [], true, async (page) => {
    await svc(page, "AutopilotService.SaveSettings", { ...(await svc(page, "AutopilotService.Settings")), enabled: true });
    await nav(page, "Today");
    const card = page.locator("section").filter({ has: page.getByRole("heading", { name: "Autopilot", exact: true }) }).last();
    await expect(card).toContainText("hasn't run yet");
    await expect(card).not.toContainText(/profile/i);
  });
});

// Nothing was compared: there is no profile.
const claim = /roughly fits your profile/;
test("R94B Today does not say that nothing fits a profile that does not exist", async ({ browser }) => {
  await own(browser, noProfile, false, async (page) => {
    await nav(page, "Today");
    await expect(page.getByText(/Fill in your Profile/i).first()).toBeVisible();
    await expect(page.getByText(claim)).toHaveCount(0);
  });
});
test("R94B control: with a profile and no jobs Today says that nothing fits", async ({ browser }) => {
  await own(browser, [], false, async (page, data) => {
    sql(data, "UPDATE jobs SET closed = 1", true);
    await page.reload();
    await nav(page, "Today");
    await expect(page.getByText(claim)).toBeVisible();
  });
});

async function wizard(page: Page) {
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Command palette" }).fill("wizard");
  await page.keyboard.press("Enter");
  const w = page.getByRole("dialog", { name: "Vardiya setup" });
  await w.getByRole("button", { name: "Start" }).click();
  return w;
}
// "Close the wizard" asks before it drops a CV reading that was paid for; the button of the last step does not.
for (const how of ["read, then skipped", "control: read and accepted", "control: nothing read"])
  test(`R94B the last button of the wizard, CV ${how}`, async ({ browser }) => {
    await own(browser, noProfile, true, async (page) => {
      const w = await wizard(page);
      const skip = w.getByRole("button", { name: "Skip this step" });
      if (how !== "control: nothing read") {
        if (!(await w.locator("textarea").count())) await w.getByRole("button", { name: /paste/i }).click();
        await w.locator("textarea").fill("Hemşire, Deneme Hastanesi 2020-01 2022-01\nBerlin. " + "Yoğun bakımda hasta takibi yaptım. ".repeat(12));
        await w.getByRole("button", { name: "Continue", exact: true }).click();
        await expect(w.getByText("Deneme Hastanesi").first()).toBeVisible();
      }
      if (how === "control: read and accepted") await w.getByRole("button", { name: /^Accept and continue/ }).click();
      else await skip.click();
      await expect(w.locator('[aria-current="step"]')).toHaveText("Preferences");
      await skip.click();
      await w.getByRole("button", { name: /^(Go to Today|Continue in the background)$/ }).click();
      if (how.startsWith("control")) {
        await expect(w).toHaveCount(0);
        await expect(page.getByRole("alertdialog")).toHaveCount(0);
        const jobs = (await svc(page, "ProfileService.Get")).profile?.experience ?? [];
        expect(jobs.length).toBe(how === "control: nothing read" ? 0 : 1);
      } else await expect(page.getByRole("alertdialog"), "the reading is dropped without a question").toBeVisible({ timeout: 2500 });
    });
  });
