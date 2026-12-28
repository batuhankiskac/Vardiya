import { createServer } from "node:http";
import type { Browser, Page } from "@playwright/test";
import { expect, startApp, test } from "./app";
import { cfg, nav, provider } from "./provider";

/** Every test has its own app: they add and delete providers and change the profile. */
async function own(browser: Browser, body: (page: Page, data: string) => Promise<void>) {
  const app = await startApp(["-lang", "en"]);
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 }, locale: "en-GB" });
  try {
    await page.goto(app.url);
    await body(page, app.data);
  } finally {
    await page.close();
    await app.stop();
  }
}
let srv: Awaited<ReturnType<typeof provider>>;
test.beforeAll(async () => void (srv = await provider()));
test.afterAll(() => srv.close());
test.beforeEach(() => void Object.assign(cfg, { delay: 0, fail: 0 }));

const form = (page: Page) => page.locator("div.rounded-lg").filter({ hasText: "Base URL" }).filter({ visible: true });
const row = (page: Page, name = "Mine") => page.locator("section").filter({ has: page.getByRole("heading", { name: "Providers", exact: true }) }).getByRole("button", { name: new RegExp("^" + name) });
const btn = (page: Page, name: string) => form(page).getByRole("button", { name, exact: true });
async function fillNew(page: Page, key = "") {
  await nav(page, "Settings");
  await expect(page.getByRole("heading", { name: "Providers", exact: true })).toBeVisible();
  await page.locator("select").filter({ hasText: "Choose a provider type" }).selectOption("custom");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await form(page).getByLabel(/^Name/).fill("Mine");
  await form(page).getByLabel(/^Model/).fill("good-model");
  await form(page).getByLabel(/Base URL/).fill(srv.url);
  if (key) await form(page).getByLabel(/API key/).first().fill(key);
}

test("provider: the refused first test is not shown again after a good one", async ({ browser }) => {
  await own(browser, async (page) => {
    cfg.fail = 401;
    await fillNew(page, "wrong-key-123");
    await btn(page, "Test connection").click();
    await expect(form(page).getByText(/401/)).toBeVisible();
    cfg.fail = 0;
    await form(page).getByLabel(/API key/).first().fill("right-key-123");
    await btn(page, "Test connection").click();
    await expect(form(page).getByText(/401/)).toHaveCount(0);
    await expect(form(page).locator(".text-success")).toBeVisible(); // control: it works now
    await btn(page, "Save").click();
    await btn(page, "Close").click();
    await row(page).click();
    await expect(form(page)).toBeVisible();
    await expect(form(page).getByText(/401/), "the old failure of a provider that works").toHaveCount(0);
  });
});

test("provider: deleting one asks first", async ({ browser }) => {
  await own(browser, async (page) => {
    await fillNew(page, "a-key-123456");
    await btn(page, "Save").click();
    await expect(row(page)).toContainText("Key stored"); // control: it is there
    await btn(page, "Delete provider").click();
    await page.waitForTimeout(500);
    await expect(row(page), "provider and key gone with one click").toHaveCount(1);
  });
});

for (const tried of [false, true])
  test(`provider: ${tried ? "'Test connection' does not store what was only tried" : "control: closing without a test stores nothing"}`, async ({ browser }) => {
    const keys: string[] = [];
    const server = createServer((req, res) => {
      keys.push(req.headers.authorization ?? "");
      res.writeHead(401, { "content-type": "application/json" });
      res.end('{"error":{"message":"refused"}}');
    });
    await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
    try {
      await own(browser, async (page) => {
        await fillNew(page, "good-key-123456");
        await form(page).getByLabel(/Base URL/).fill(`http://127.0.0.1:${(server.address() as any).port}/v1`);
        await btn(page, "Save").click();
        await expect(row(page)).toContainText("good-model");
        await form(page).getByLabel(/^Model/).fill("tried-model");
        await form(page).getByLabel(/API key/).first().fill("typo-key-9999");
        if (tried) {
          await btn(page, "Test connection").click();
          await expect(form(page).getByText(/401/)).toBeVisible();
        }
        await btn(page, "Close").click();
        await expect(form(page)).toHaveCount(0);
        await row(page).click();
        keys.length = 0;
        const model = await form(page).getByLabel(/^Model/).inputValue();
        await btn(page, "Test connection").click();
        await expect.poll(() => keys.length).toBeGreaterThan(0);
        expect({ model, key: keys[0] }).toEqual({ model: "good-model", key: "Bearer good-key-123456" });
      });
    } finally {
      server.close();
    }
  });

test("provider: 'Cancel' while a new one is tested stores nothing", async ({ browser }) => {
  await own(browser, async (page) => {
    cfg.delay = 1500;
    await fillNew(page);
    await btn(page, "Test connection").click();
    await page.waitForTimeout(300);
    await btn(page, "Cancel").click();
    await page.waitForTimeout(2500);
    await expect(row(page)).toHaveCount(0);
  });
});

test("match settings: a deleted embedding provider does not block saving", async ({ browser }) => {
  await own(browser, async (page) => {
    await fillNew(page);
    await btn(page, "Save").click();
    await expect(row(page)).toBeVisible();
    const matching = async () => {
      await nav(page, "Profile");
      await page.getByRole("navigation", { name: /sections/i }).getByRole("button", { name: /Match/ }).click();
      await expect(page.getByLabel(/^Mode|^Method/).filter({ visible: true }).first()).toBeVisible();
    };
    await matching();
    const mode = page.locator("select").filter({ visible: true }).filter({ has: page.locator('option[value="provider"]') });
    await mode.selectOption("provider");
    await page.locator("select").filter({ visible: true }).filter({ hasText: "Mine" }).selectOption({ label: "Mine" });
    await page.getByPlaceholder("text-embedding-3-small").fill("emb");
    const save = page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).last();
    await save.click();
    await expect(page.getByText(/^Saved/).filter({ visible: true }).first()).toBeVisible();
    await nav(page, "Settings");
    await btn(page, "Delete provider").click();
    const ask = page.getByRole("alertdialog").getByRole("button").last();
    await page.waitForTimeout(500);
    if (await ask.count()) await ask.click();
    await expect(row(page)).toHaveCount(0);
    await nav(page, "Profile");
    await expect(save).toBeVisible();
    await page.waitForTimeout(500);
    await save.click();
    await page.waitForTimeout(800);
    const told = (await save.locator("xpath=..").innerText()).replace(/\s+/g, " ");
    await expect(save.locator("xpath=..").locator(".text-risk"), told + " | saving refused for a choice the app itself has reset").toHaveCount(0);
  });
});

for (const [typed, ok] of [["DE", true], ["Turkey", false], ["Germany", false]] as const)
  test(`profile: country typed as ${typed}`, async ({ browser }) => {
    await own(browser, async (page) => {
      await nav(page, "Profile");
      const country = page.getByLabel(/^Country/).filter({ visible: true });
      await country.click();
      await country.press("ControlOrMeta+a");
      await country.pressSequentially(typed);
      await page.waitForTimeout(700);
      const save = page.getByRole("button", { name: "Save", exact: true }).filter({ visible: true }).first();
      if (await save.isEnabled()) await save.click();
      await page.waitForTimeout(700);
      const saved = await page.getByText(/^Saved/).filter({ visible: true }).count();
      const value = await country.inputValue();
      // Right: DE is stored; a name is refused, or stored as the country it names.
      const right = ok ? saved > 0 && value === "DE" : saved === 0 || value === { Turkey: "TR", Germany: "DE" }[typed as "Turkey"];
      expect(right, `typed ${typed}: field "${value}", saved ${saved}`).toBe(true);
    });
  });
