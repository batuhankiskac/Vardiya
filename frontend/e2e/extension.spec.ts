import { chromium, expect, test, type BrowserContext, type Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer, type IncomingMessage, type Server } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import { startApp } from "./app";

// The real extension in a real browser. A stand-in for the app answers on its
// port and records what arrives (the app's own checks: internal/clip).

const ext = path.resolve(import.meta.dirname, "../../extension");
const PORT = 47821;
const posting = `<!doctype html><title>Hemşire</title><style>p{color:red}</style><script>var secret=1</script>
<script type="application/ld+json">{"@type":"JobPosting"}</script><h1>Hemşire</h1><p>İlan metni</p><input value="yazdığım"><form><input type="hidden" name="__VIEWSTATE" value="uzun"><div contenteditable>mektubum</div></form>`;

let profileDir: string, ctx: BrowserContext, site: Server, app: Server | undefined, popup: Page;
let shown = posting;
let got: { req: IncomingMessage; body: { url: string; html: string } }[] = [];

function listen(s: Server, port: number): Promise<number> {
  return new Promise((ok, fail) => s.once("error", fail).listen(port, "127.0.0.1", () => ok((s.address() as { port: number }).port)));
}
async function startReceiver(status: number, answer: object) {
  app = createServer((req, res) => {
    let b = "";
    req.on("data", (d) => (b += d));
    req.on("end", () => {
      if (req.method === "POST") got.push({ req, body: JSON.parse(b) });
      res.writeHead(status, { "Content-Type": "application/json" }).end(JSON.stringify(answer));
    });
  });
  await listen(app, PORT);
}

test.beforeEach(async () => {
  got = [];
  shown = posting;
  site = createServer((_, res) => res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" }).end(shown));
  const url = `http://127.0.0.1:${await listen(site, 0)}/ilan/1`;
  profileDir = mkdtempSync(path.join(tmpdir(), "vardiya-ext-"));
  ctx = await chromium.launchPersistentContext(profileDir, {
    channel: process.env.PW_CHROMIUM ? undefined : "chromium", // extensions need the full browser
    executablePath: process.env.PW_CHROMIUM,
    locale: "tr-TR",
    args: [`--disable-extensions-except=${ext}`, `--load-extension=${ext}`, "--lang=tr"],
  });
  const page = await ctx.newPage();
  await page.goto("chrome://extensions");
  const id = await page.evaluate(async () => {
    const all = await (window as any).chrome.developerPrivate.getExtensionsInfo();
    return all.find((e: any) => e.name.startsWith("Vardiya")).id as string;
  });
  await page.goto(url);
  popup = await ctx.newPage();
  // Opened as a tab, the popup itself would be the active tab.
  await popup.addInitScript((u) => {
    const tabs = (globalThis as any).chrome?.tabs;
    if (!tabs) return;
    const query = tabs.query.bind(tabs);
    tabs.query = async () => (await query({})).filter((t: any) => t.url === u);
  }, url);
  await popup.goto(`chrome-extension://${id}/popup.html`);
  await popup.locator("#token").fill("  gizli-anahtar ");
  await popup.locator("#setup button").click();
});
test.afterEach(async () => {
  await ctx.close();
  site.close();
  app?.close();
  app = undefined;
  rmSync(profileDir, { recursive: true, force: true });
});

test("sends the open posting with the token", async () => {
  await startReceiver(200, { title: "Hemşire", company: "Örnek", created: true });
  await expect(popup.locator("#title")).toHaveText("Hemşire");
  await popup.locator("#send").click();
  await expect(popup.locator("#status")).toContainText("Hemşire");
  expect(got).toHaveLength(1);
  const { req, body } = got[0];
  expect(req.headers["x-vardiya-token"]).toBe("gizli-anahtar");
  expect(req.headers.origin).toMatch(/^chrome-extension:\/\//);
  expect(body.url).toMatch(/\/ilan\/1$/);
  expect(body.html).toContain("İlan metni");
  expect(body.html).toContain("JobPosting");
  // Neither code nor what the user typed into the page leaves it.
  expect(body.html).not.toMatch(/secret|color:red|yazdığım|mektubum|uzun/);
  expect(body.html).toContain("__VIEWSTATE"); // the app knows a page-wide ASP.NET form by it
});

test("sends the address the page has now, not that of the popup", async () => {
  await startReceiver(200, { title: "Eczacı", company: "Örnek", created: true });
  await expect(popup.locator("#title")).toHaveText("Hemşire");
  await ctx.pages().find((p) => p.url().includes("/ilan/1"))!.evaluate(() => history.pushState(null, "", "/ilan/2"));
  await popup.locator("#send").click();
  await expect.poll(() => got.length).toBe(1);
  expect(got[0].body.url).toMatch(/ilan\/2$/);
});

test("asks for the token again when it is refused", async () => {
  await startReceiver(401, { code: "token" });
  await popup.locator("#send").click();
  await expect(popup.locator("#token")).toBeVisible();
  await expect(popup.locator("#status")).not.toBeEmpty();
});

test("says when the app is not running", async () => {
  await popup.locator("#send").click();
  await expect(popup.locator("#status")).toContainText("Vardiya");
  await expect(popup.locator("#send")).toBeEnabled();
});

test("a posting inside a frame is not dropped without a word", async () => {
  await startReceiver(200, { title: "Kariyer", created: true });
  shown = `<title>Kariyer | Acme</title><main><p>Acme'de çalışmak harika.</p><iframe id="grnhse_iframe" src="/embed/job_app?for=acme&amp;token=123"></iframe></main>`;
  await ctx.pages().find((p) => p.url().endsWith("/ilan/1"))!.reload();
  await popup.locator("#send").click();
  await expect(popup.locator("#status")).toContainText("/embed/job_app?for=acme&token=123");
  expect(got).toHaveLength(0);
});

test("a pasted text that is no token is reported as a wrong token", async () => {
  await startReceiver(200, { title: "Hemşire", created: true });
  await popup.locator("#change").click();
  await popup.locator("#token").fill("Yarın saat 10'da görüşme");
  await popup.locator("#setup button").click();
  await popup.locator("#send").click();
  await expect(popup.locator("#status")).toContainText(/anahtar|token/i);
  await expect(popup.locator("#token")).toBeVisible();
});

test("the settings say in the chosen language why the extension's port is not open", async ({ browser }) => {
  await startReceiver(200, {}); // the port is taken
  const vardiya = await startApp(["-lang", "en"]);
  try {
    const page = await browser.newPage();
    await page.goto(vardiya.url);
    await page.getByRole("complementary").first().getByRole("button", { name: /^Settings/ }).click();
    const main = page.locator("main");
    await main.getByLabel(/Allow adding jobs from the extension/).click();
    const err = main.getByText(new RegExp(String(PORT)));
    await expect(err).toContainText("could not open port");
    await main.locator("select").filter({ has: page.locator('option[value="tr"]') }).filter({ visible: true }).first().selectOption("tr");
    await expect(main.getByText("Eklentiyi nasıl kurarım?")).toBeVisible();
    await expect(err).not.toContainText("could not open port");
  } finally {
    await vardiya.stop();
  }
});
