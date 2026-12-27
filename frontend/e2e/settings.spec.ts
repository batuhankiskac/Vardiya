import { expect, open, test } from "./app";
import { fake, calls } from "./fake";

// Settings screens with a provider; round 43 of .bughunt/ledger.md. Deleting a
// provider needs an OS keychain and is tested in services.
test.use({ seed: ["-lang", "en"], viewport: { width: 960, height: 600 }, locale: "en-US" });
let srv: Awaited<ReturnType<typeof fake>>;
test.beforeAll(async () => { srv = await fake(); });
test.afterAll(() => { srv.server.close(); });

const sec = (page: any, title: any) => page.locator("section").filter({ has: page.getByRole("heading", { name: title, exact: true }) });
const form = (page: any) => page.locator("div.rounded-lg").filter({ hasText: "Base URL" }).filter({ visible: true });
const nav = (page: any, s: string) => page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();

async function addFake(page: any, name: string, mode: string) {
  await nav(page, "Settings");
  await page.locator("select").filter({ hasText: "Choose a provider type" }).selectOption("custom");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await form(page).getByLabel(/^Name/).fill(name);
  await form(page).getByLabel(/^Model/).fill("fake-model");
  await form(page).getByLabel(/Base URL/).fill(srv.url(mode));
  await form(page).getByRole("button", { name: "Save" }).click();
  await expect(sec(page, "Providers").getByRole("button", { name: new RegExp("^" + name) })).toBeVisible();
}
async function route(page: any, name: string) {
  const rows = sec(page, "Task routing").locator("div.grid");
  for (let i = 0; i < 2; i++) {
    await rows.nth(i).locator("select").selectOption({ label: name });
    await rows.nth(i).getByRole("button", { name: "Apply" }).click();
    await expect(rows.nth(i).getByRole("button", { name: "Saved" })).toBeVisible();
  }
}
async function match(page: any) {
  await nav(page, "Inbox");
  await page.getByRole("button", { name: "Match", exact: true }).click();
  await page.getByRole("button", { name: "Confirm" }).click();
}

// These two first: the others leave a provider behind.
test("strengthen: says at once that a provider is needed", async ({ page }) => {
  await open(page, "Profile");
  await page.getByRole("button", { name: "Strengthen bullets" }).click();
  const d = page.getByRole("dialog");
  await d.getByRole("checkbox").first().check();
  await expect(d.getByRole("button", { name: /question/i })).toBeDisabled();
  await d.getByRole("button", { name: "Open Settings" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
});

test("approximate results stop asking to connect a provider once one is connected", async ({ page }) => {
  await match(page);
  await expect(page.getByText(/6 passed the pre-filter/).first()).toBeVisible();
  await addFake(page, "H", "e401");
  await route(page, "H");
  await match(page);
  await expect(page.getByText(/HTTP 401/).first()).toBeVisible();
  await page.getByRole("option", { name: /Örnek Körfez Hastanesi/ }).click();
  await expect(page.getByText(/Approximate fit \d+\/100/)).toBeVisible();
  await expect(page.getByText(/connect an AI provider/i).filter({ visible: true })).toHaveCount(0);
});

test("strengthen: questions are asked for in the UI language", async ({ page }) => {
  await addFake(page, "Q", "ok");
  await route(page, "Q");
  await nav(page, "Profile");
  await page.getByRole("button", { name: "Strengthen bullets" }).click();
  const d = page.getByRole("dialog");
  await d.getByRole("checkbox").first().check();
  calls.length = 0;
  await d.getByRole("button", { name: /question/i }).click();
  await expect(d.getByRole("button", { name: "Write bullets" })).toBeVisible();
  expect(calls[0].body.messages[0].content).not.toContain("questions in Turkish");
});

test("a task route can be set back to none", async ({ page }) => {
  await addFake(page, "R", "ok");
  await route(page, "R");
  const row = sec(page, "Task routing").locator("div.grid").first();
  await row.locator("select").selectOption("");
  await row.getByRole("button", { name: "Apply" }).click();
  await expect(row.getByRole("button", { name: "Apply" })).toBeDisabled();
  await expect(row.locator("select")).toHaveValue("");
});

test("the score detail names the provider, not its internal id", async ({ page }) => {
  await addFake(page, "Named", "ok");
  await route(page, "Named");
  await match(page);
  await expect(page.getByText(/6 scored/).first()).toBeVisible();
  await page.getByRole("option", { name: /Örnek Körfez Hastanesi/ }).click();
  await expect.soft(page.getByText(/^custom-[0-9a-f]{8}$/).filter({ visible: true }), "match detail").toHaveCount(0);
});

