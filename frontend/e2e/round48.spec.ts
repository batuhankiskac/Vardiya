import { expect, test } from "./app";
import { cfg, connect, nav, pkg, provider } from "./provider";

let srv: any;
test.setTimeout(60_000);
test.beforeAll(async () => { srv = await provider(); });
test.afterAll(() => srv.close());
test.beforeEach(() => Object.assign(cfg, { delay: 0, fail: 0, calls: [] }));
test.use({ seed: ["-lang", "en"], locale: "en-US" });
const tab = (page: any, name: string) => page.getByRole("tab", { name: new RegExp("^" + name) }).or(page.getByRole("button", { name: new RegExp("^" + name) })).first().click();
const visibleBox = (page: any) => page.locator("main textarea").filter({ visible: true }).first();

test("1 an open regenerate question does not start a second rewrite that unlocks the first", async ({ page }) => {
  await connect(page, srv.url);
  await pkg(page);
  const box = visibleBox(page);
  await box.fill("My own bullet");
  await page.getByRole("button", { name: "Regenerate CV" }).click();
  const yes = page.getByRole("button", { name: "Yes, regenerate" });
  await expect(yes).toBeVisible();
  await tab(page, "Cover letter");
  Object.assign(cfg, { delay: 6000, calls: [] });
  await page.getByRole("button", { name: "Rewrite", exact: true }).filter({ visible: true }).click();
  await expect(box).toBeDisabled(); // control: the letter is locked while it is rewritten
  await expect.poll(() => cfg.calls.length).toBe(1);
  await tab(page, "CV");
  if ((await yes.count()) && (await yes.isEnabled())) await yes.click();
  await tab(page, "Cover letter");
  await page.waitForTimeout(300);
  const typed = await box.isEnabled();
  if (typed) await box.fill("My own letter text");
  await page.waitForTimeout(14_000); // both answers are in
  if (typed) await expect(box).toHaveValue("My own letter text");
});

test("2 the CV preview is inside a 960 px window", async ({ page }) => {
  // No typst on the test machine: a blank page stands in for the rendered one.
  const img = "data:image/svg+xml;base64," + Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="1240" height="1754"><rect width="1240" height="1754" fill="#fff"/></svg>').toString("base64");
  await page.route("**/wails/**", async (r) => {
    const res = await r.fetch();
    const body = await res.text();
    if (!res.ok() && /typst/i.test(body)) return r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ images: [img], pages: 1, warning: "" }) });
    await r.fulfill({ response: res, body });
  });
  await connect(page, srv.url);
  await pkg(page);
  const sheet = page.locator("main img").first();
  await expect(sheet).toBeVisible();
  const right = () => sheet.evaluate((e) => Math.round(e.getBoundingClientRect().right));
  expect(await right()).toBeLessThanOrEqual(1280); // control: fits at 1280
  await page.setViewportSize({ width: 960, height: 640 });
  await page.waitForTimeout(300);
  expect(await right()).toBeLessThanOrEqual(960);
});

test("3 the mailbox form survives a look at the other tab", async ({ page }) => {
  await nav(page, "Inbox");
  await page.getByRole("button", { name: /^Add/ }).filter({ visible: true }).first().click();
  await page.getByRole("menuitem", { name: "Add from email" }).click();
  const d = page.getByRole("dialog");
  const t = (n: string) => d.getByRole("tab", { name: n }).or(d.getByRole("button", { name: n, exact: true })).first();
  await d.locator("textarea").fill("Pasted mail");
  await t("IMAP").click();
  const host = d.getByPlaceholder("imap.gmail.com");
  await host.fill("imap.example.org");
  await t("File or paste").click();
  await expect(d.locator("textarea")).toHaveValue("Pasted mail"); // control: this tab keeps its text
  await t("IMAP").click();
  await expect(host).toHaveValue("imap.example.org");
});

test("4 a saved view shows its ticked company", async ({ page }) => {
  await nav(page, "Inbox");
  await page.getByRole("button", { name: "All", exact: true }).click();
  const sec = page.locator("section").filter({ has: page.getByRole("heading", { name: "Company", exact: true }) });
  const ticked = sec.getByRole("checkbox", { checked: true });
  const rows = page.getByRole("listbox").getByRole("option");
  await sec.getByRole("button", { name: /Show all/ }).click();
  await sec.locator("label").last().click();
  await expect(ticked).toHaveCount(1);
  await expect(rows).toHaveCount(1);
  await page.locator("button[title='Save this filter as a view']").click();
  await page.getByRole("dialog").getByRole("textbox").fill("One company");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.reload();
  await page.getByRole("button", { name: /^One company/ }).click();
  await expect(rows).toHaveCount(1); // control: the company still narrows the list
  await expect(ticked).toHaveCount(1);
});

test("5 passing February with the arrow keys keeps the day", async ({ page }) => {
  await nav(page, "Tracker");
  await page.locator("[data-job-id]").first().click();
  const g = page.getByRole("group", { name: "When" }).first();
  await g.getByLabel("When: Day").selectOption("31");
  await g.getByLabel("When: Month").selectOption("1");
  await g.getByLabel("When: Year").selectOption("2027");
  await expect(g.getByLabel("When: Day")).toHaveValue("31");
  await g.getByLabel("When: Month").focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(g.getByLabel("When: Month")).toHaveValue("3");
  await expect(g.getByLabel("When: Day")).toHaveValue("31");
});

test("6 the status of an application has a name for screen readers", async ({ page }) => {
  await nav(page, "Tracker");
  await page.locator("[data-job-id]").first().click();
  const panel = page.getByRole("complementary").last();
  await expect(panel.getByText("Status", { exact: true })).toBeVisible();
  await expect(panel.getByRole("combobox", { name: "When: Day" })).toHaveCount(1); // control: its neighbours have one
  await expect(panel.getByRole("combobox", { name: "Status" })).toHaveCount(1);
});

test("7 the posting link in the list of applications can be reached by keyboard", async ({ page }) => {
  await connect(page, srv.url);
  await pkg(page);
  await nav(page, "Applications");
  await page.getByRole("button", { name: /^Applications/ }).last().click();
  const link = page.locator("main").getByText("Posting", { exact: true }).first();
  await expect(link).toBeVisible();
  await link.focus();
  await expect(link).toBeFocused();
});

test("8 Saved goes away when a limit of the autopilot is changed again", async ({ page }) => {
  await nav(page, "Settings");
  const s = page.locator("section").filter({ has: page.getByRole("heading", { name: "Autopilot", exact: true }) });
  const n = s.locator("input[type=number]").first();
  const save = s.getByRole("button", { name: "Save", exact: true });
  await n.fill("20");
  await save.click();
  await expect(s.getByText("Saved", { exact: true })).toBeVisible();
  await n.fill("50");
  await expect(save).toBeEnabled(); // control: 50 is not stored yet
  await expect(s.getByText("Saved", { exact: true })).toHaveCount(0);
});
