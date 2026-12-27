// file: frontend/e2e/round52c.spec.ts
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import type { Page } from "@playwright/test";
import { expect, open, test } from "./app";
import { cfg, connect, pkg, provider } from "./provider";

test.setTimeout(60_000);
test.use({ seed: ["-lang", "en"], locale: "en-US" });

// The provider of the other specs, plus learning plans.
const plan = { summary_tr: "Sum", weeks: [1, 2].map((n) => ({ goal_tr: `Goal ${n}`, tasks_tr: [`Task ${n}`], resources: [] })), project: { title_tr: "P", description_tr: "D", deliverables_tr: [], fact_hint_tr: "" } };
let srv: { url: string; close: () => void };
let front: Server;
let url = "";
test.beforeAll(async () => {
  srv = await provider();
  front = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", async () => {
      if (raw.includes('"learning_plan"')) {
        await new Promise((r) => setTimeout(r, cfg.delay));
        res.writeHead(200, { "content-type": "application/json" });
        return res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(plan) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }
      const a = await fetch(srv.url.replace("/v1", "") + req.url, { method: req.method, body: raw || undefined, headers: { "content-type": "application/json" } });
      res.writeHead(a.status, { "content-type": "application/json" });
      res.end(await a.text());
    });
  });
  await new Promise<void>((r) => front.listen(0, "127.0.0.1", r));
  url = `http://127.0.0.1:${(front.address() as AddressInfo).port}/v1`;
});
test.afterAll(() => {
  front.close();
  srv.close();
});
test.beforeEach(async ({ page }) => {
  Object.assign(cfg, { delay: 0, fail: 0, calls: [] });
  await connect(page, url);
});
const focus = (page: Page) => page.evaluate(() => document.activeElement?.tagName);
/** A call of the app by its method id, as the bindings make it. */
const api = (page: Page, id: number, ...args: unknown[]) =>
  page.evaluate(async ([id, args]) => (await fetch("/wails/runtime", { method: "POST", headers: { "Content-Type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": String(Math.random()), methodID: id, args } }) })).status, [id, args] as const);

test("moving or removing a CV bullet keeps the keyboard focus", async ({ page }) => {
  await pkg(page);
  const b = (name: string) => page.getByTitle(name, { exact: true }).filter({ visible: true });
  const ids = () => page.locator("main fieldset code").filter({ visible: true, hasText: /^exp/ }).allInnerTexts();
  const before = await ids();
  expect(before.length).toBeGreaterThan(2); // control
  await b("Down").first().focus();
  expect(await focus(page)).toBe("BUTTON"); // control
  await page.keyboard.press("Enter");
  await expect.poll(ids).toEqual([before[1], before[0], ...before.slice(2)]); // control: it moved
  await page.waitForTimeout(100);
  expect.soft(await focus(page), "after a move").toBe("BUTTON");
  await b("Down").nth(before.length - 2).focus();
  await page.keyboard.press("Enter"); // to the last place, which disables the arrow
  await expect.poll(async () => (await ids()).at(-1)).not.toBe(before.at(-1)); // control: it moved
  await page.waitForTimeout(100);
  expect.soft(await focus(page), "after a move to the end").toBe("BUTTON");
  await b("Remove from CV").first().focus();
  await page.keyboard.press("Enter");
  await expect.poll(ids).toHaveLength(before.length - 1); // control: it is gone
  await page.waitForTimeout(100);
  expect.soft(await focus(page), "after a removal").toBe("BUTTON");
});

test("the question before a rewrite keeps the keyboard focus", async ({ page }) => {
  await pkg(page);
  await page.getByRole("tab", { name: /^Cover letter/ }).click();
  await page.locator("main textarea").filter({ visible: true }).fill("My own words");
  const rewrite = page.getByRole("button", { name: "Rewrite", exact: true }).filter({ visible: true });
  await rewrite.focus();
  expect(await focus(page)).toBe("BUTTON"); // control
  await page.keyboard.press("Enter");
  const cancel = page.getByRole("button", { name: "Cancel", exact: true });
  await expect(cancel).toBeVisible(); // control: it asks
  await page.waitForTimeout(100);
  expect.soft(await focus(page), "after the question opens").toBe("BUTTON");
  await cancel.focus();
  await page.keyboard.press("Enter");
  await expect(rewrite).toBeVisible(); // control
  await page.waitForTimeout(100);
  expect.soft(await focus(page), "after Cancel").toBe("BUTTON");
});

test("an edit that cannot be saved on the way out is told", async ({ page }) => {
  await pkg(page);
  await page.getByRole("tab", { name: /^Cover letter/ }).click();
  const letter = page.locator("main textarea").filter({ visible: true });
  let refused = 0;
  await page.route("**/wails/**", (r) => {
    if (!(r.request().postData() ?? "").includes("1320388235")) return r.continue(); // SaveLetter
    refused++;
    return r.fulfill({ status: 422, contentType: "application/json", body: JSON.stringify({ message: "database is locked", cause: {}, kind: "RuntimeError" }) });
  });
  await letter.fill("Words of an hour");
  await expect(page.getByText(/database is locked/)).toBeVisible(); // control: on the tab the failure is told
  await letter.fill("Words of an hour, second version");
  const n = refused;
  await page.getByRole("button", { name: "Applications" }).filter({ visible: true }).last().click();
  await expect(page.getByRole("heading", { level: 1, name: "Applications" })).toBeVisible();
  await expect.poll(() => refused).toBeGreaterThan(n); // control: the last save was refused
  await expect(page.getByText(/database is locked/)).toBeVisible({ timeout: 2000 });
});

test("a ticked learning plan is not thrown away without a question", async ({ page }) => {
  const make = async (s: string) => {
    expect(await api(page, 1023580049, s, 3, false)).toBe(200); // GeneratePlan
    expect(await api(page, 1557428771, s.toLowerCase(), true)).toBe(200); // SavePlan
    expect(await api(page, 2429701777, s.toLowerCase(), "w1t1", true)).toBe(200); // SetPlanTask
  };
  await make("Excel");
  await make("Python");
  await open(page, "Insights");
  await page.getByRole("tab", { name: "Learning plans" }).click();
  const item = (n: string) => page.locator("main aside button").filter({ hasText: n });
  await expect(item("Excel")).toContainText("50%"); // control: half of the tasks are done
  await expect(item("Python")).toContainText("50%");
  await item("Excel").click();
  await page.getByRole("button", { name: "Saved", exact: true }).click();
  await page.waitForTimeout(800);
  await page.keyboard.press("Escape"); // a question would be answered with no
  await expect.soft(item("Excel"), "after a click on Saved").toHaveCount(1, { timeout: 1000 });
  await item("Python").click();
  await page.getByRole("button", { name: "Regenerate", exact: true }).filter({ visible: true }).click();
  await page.waitForTimeout(800);
  await page.keyboard.press("Escape");
  await expect.soft(item("Python"), "after a click on Regenerate").toContainText("50%", { timeout: 1000 });
});
