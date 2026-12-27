// The app with late answers, double clicks and a provider that refuses.
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import type { Page } from "@playwright/test";
import { expect, open, test } from "./app";

test.setTimeout(90_000);
// The app handles the call at once; only the answer is late.
const late = (page: Page, ms: (body: string) => number) =>
  page.route("**/wails/**", async (r) => {
    const d = ms(r.request().postData() ?? "");
    if (!d) return r.continue();
    const a = await r.fetch();
    await new Promise((f) => setTimeout(f, d));
    await r.fulfill({ response: a }).catch(() => {});
  });
const nav = (p: Page, s: string) => p.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();
const row = (p: Page, t: string) => p.getByRole("listbox", { name: "İlanlar" }).getByRole("option").filter({ hasText: t }).first();

// Provider: 401 | "cut" (the answer text is cut-off JSON) | "empty" | "ok" (learning plans)
const cfg = { mode: "ok" as number | string, delay: 0, calls: 0 };
let srv: Server;
let base = "";
const plan = { summary_tr: "Ozet", weeks: [1, 2].map((n) => ({ goal_tr: `Hedef ${n}`, tasks_tr: [`Is ${n}`], resources: [] })), project: { title_tr: "P", description_tr: "D", deliverables_tr: [], fact_hint_tr: "" } };
test.beforeAll(async () => {
  srv = createServer((q, r) => {
    q.resume();
    q.on("end", () => setTimeout(() => {
      cfg.calls++;
      const head = { "content-type": "application/json" };
      if (cfg.mode === 401) return r.writeHead(401, head).end('{"error":{"message":"Incorrect API key provided"}}');
      const content = cfg.mode === "cut" ? '{"text":"yar' : cfg.mode === "empty" ? "" : JSON.stringify(plan);
      r.writeHead(200, head).end(JSON.stringify({ id: "x", object: "chat.completion", model: "m1", choices: [{ index: 0, message: { role: "assistant", content }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
    }, cfg.delay));
  });
  await new Promise<void>((f) => srv.listen(0, "127.0.0.1", f));
  base = `http://127.0.0.1:${(srv.address() as AddressInfo).port}/v1`;
});
test.afterAll(() => void srv.close());
test.beforeEach(() => void Object.assign(cfg, { mode: "ok", delay: 0, calls: 0 }));
// provider.ts connect() only knows the English labels; this one is for the Turkish UI.
async function connect(page: Page) {
  await nav(page, "Ayarlar");
  await page.waitForTimeout(500);
  if (await page.getByRole("button", { name: /^Sahte/ }).count()) return;
  await page.locator("select").filter({ hasText: "Sağlayıcı türü seç" }).selectOption("custom");
  await page.getByRole("button", { name: "Ekle", exact: true }).filter({ visible: true }).click();
  const f = page.locator("div.rounded-lg").filter({ hasText: "Taban adres" }).filter({ visible: true });
  await f.locator("input").nth(0).fill("Sahte");
  await f.locator("input").nth(1).fill("m1");
  await f.locator("input").nth(2).fill(base);
  await f.getByRole("button", { name: "Kaydet", exact: true }).click();
  const rows = page.locator("section").filter({ has: page.locator("h2", { hasText: "Görev" }) }).locator("div.grid");
  for (let i = 0; i < 2; i++) {
    await rows.nth(i).locator("select").selectOption({ label: "Sahte" });
    await rows.nth(i).getByRole("button", { name: "Uygula" }).click();
    await page.waitForTimeout(300);
  }
}
const openJob = async (page: Page, title: string) => {
  await nav(page, "Gelen Kutusu");
  await page.getByRole("button", { name: "Tümü", exact: true }).click();
  await row(page, title).click();
  await expect(page.locator("[data-job-detail] h1")).toContainText(title);
};

// First: later tests hide jobs.
test("a cut-off answer is explained in Turkish", async ({ page }) => {
  await connect(page);
  cfg.mode = "cut";
  await openJob(page, "Yoğun Bakım Hemşiresi");
  await page.locator("[data-job-detail]").getByRole("button", { name: "Başvuru hazırla" }).click();
  await page.getByRole("button", { name: "Paket oluştur" }).click();
  const err = page.locator("main").getByText(/olgu seçimi başarısız/).filter({ visible: true }).last();
  await expect(err).toBeVisible({ timeout: 15_000 }); // control
  await expect(err).not.toContainText(/invalid structured output|no valid JSON/, { timeout: 500 });
});
test("today: a double click hides one job", async ({ page }) => {
  await open(page, "Bugün");
  const hide = page.locator("main").getByRole("button", { name: "Gizle", exact: true });
  await expect(hide.first()).toBeVisible();
  const n = await hide.count();
  expect(n).toBeGreaterThan(1); // control
  const box = (await hide.first().boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down(); await page.mouse.up();
  await page.waitForTimeout(150);
  await page.mouse.down({ clickCount: 2 }); await page.mouse.up({ clickCount: 2 });
  await page.waitForTimeout(1500);
  await expect(hide).toHaveCount(n - 1, { timeout: 500 });
});

test("a rejected key is shown while extracting", async ({ page }) => {
  await connect(page);
  cfg.mode = 401;
  await openJob(page, "Fizyoterapist");
  cfg.calls = 0;
  await page.locator("[data-job-detail]").getByRole("button", { name: "Ayrıştır", exact: true }).click();
  await expect.poll(() => cfg.calls).toBeGreaterThan(0); // control: the key was refused
  await expect(page.locator("body")).toContainText(/401|Incorrect API key|anahtar.*(geçersiz|reddedildi)/, { timeout: 10_000 });
});

test("tracker: the later of two moves stays", async ({ page }) => {
  await open(page, "Takip");
  const card = (t: string) => page.locator("[data-job-id]").filter({ hasText: t });
  const lane = (t: string) => card(t).evaluate((e) => (e.parentElement!.previousElementSibling as HTMLElement).innerText.split("\n")[0]);
  const drop = (t: string, l: string) => card(t).dragTo(page.getByText(l, { exact: true }).filter({ visible: true }).last());
  await expect(card("Servis Hemşiresi")).toBeVisible();
  let n = 0;
  await late(page, (b) => (b.includes("3779013612") ? (n++ === 0 ? 2000 : 100) : 0)); // TrackerService.ListTracked
  await drop("İş Yeri Hemşiresi", "Mülakat");
  await page.waitForTimeout(300);
  await drop("Servis Hemşiresi", "Hazırlanıyor");
  await expect.poll(() => lane("Servis Hemşiresi")).toBe("Hazırlanıyor"); // control
  await page.waitForTimeout(500);
  expect(await lane("Servis Hemşiresi")).toBe("Hazırlanıyor"); // control: its own refresh is in
  await page.waitForTimeout(2500);
  expect(await lane("Servis Hemşiresi")).toBe("Hazırlanıyor");
});

test("today: a hidden job stays hidden", async ({ page }) => {
  await open(page, "Bugün");
  const hide = page.locator("main").getByRole("button", { name: "Gizle", exact: true });
  await expect(hide.first()).toBeVisible();
  const n = await hide.count();
  await nav(page, "Profil");
  let k = 0;
  await late(page, (b) => (b.includes("4082705777") && k++ === 0 ? 1500 : 0)); // TodayService.Get
  await nav(page, "Bugün");
  await page.waitForTimeout(200);
  await hide.first().click();
  await expect(hide).toHaveCount(n - 1, { timeout: 700 }); // control
  await page.waitForTimeout(2500);
  await expect(hide).toHaveCount(n - 1, { timeout: 500 });
});

test("plans: the opened plan stays open", async ({ page }) => {
  await connect(page);
  const api = (id: number, ...args: unknown[]) => page.evaluate(async ([id, args]) => (await fetch("/wails/runtime", { method: "POST", headers: { "Content-Type": "application/json", "x-wails-client-id": "t" }, body: JSON.stringify({ object: 0, method: 0, args: { "call-id": String(Math.random()), methodID: id, args } }) })).status, [id, args] as const);
  for (const s of ["Excel", "Python"]) {
    expect(await api(1023580049, s, 3, false)).toBe(200); // GeneratePlan
    expect(await api(1557428771, s.toLowerCase(), true)).toBe(200); // SavePlan
  }
  await nav(page, "İçgörüler");
  await page.getByText("Öğrenme planları", { exact: true }).click();
  const item = (n: string) => page.locator("main aside button").filter({ hasText: n });
  const title = (n: string) => page.getByRole("heading", { level: 2, name: n, exact: true });
  await item("Python").click();
  await expect(title("Python")).toBeVisible(); // control
  await item("Excel").click();
  await expect(title("Excel")).toBeVisible();
  cfg.delay = 4000;
  await page.getByRole("button", { name: /Yeniden/ }).filter({ visible: true }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: /Yeniden/ }).click(); // a saved plan is replaced only after a question
  await page.waitForTimeout(300);
  await item("Python").click();
  await page.waitForTimeout(6000); // the new Excel plan is ready
  await expect(title("Python")).toBeVisible({ timeout: 500 });
});

test("an empty answer is explained in Turkish", async ({ page }) => {
  await connect(page);
  const b = page.getByRole("button", { name: "Bağlantıyı test et" }).filter({ visible: true });
  if (!(await b.count())) await page.getByRole("button", { name: /^Sahte/ }).click();
  cfg.mode = "empty";
  await b.last().click();
  const res = page.locator("main .text-danger").filter({ hasText: /sn\)/ });
  await expect(res).toBeVisible({ timeout: 15_000 }); // control
  await expect(res).not.toContainText("empty completion", { timeout: 500 });
});
test("yaml: an unknown field is explained in Turkish", async ({ page }) => {
  await open(page, "Profil");
  await page.getByRole("button", { name: "Ham YAML" }).click();
  const ta = page.getByLabel("profile.yaml");
  await expect(ta).toHaveValue(/basics:/);
  await ta.fill((await ta.inputValue()) + "\nhobbies: [a]\n");
  await expect(page.getByRole("button", { name: "Eğitim", exact: true })).toBeDisabled(); // control: refused
  await expect(page.locator("main").filter({ visible: true })).not.toContainText(/unmarshal errors|not found in type/, { timeout: 500 });
});

test("yaml: broken text stays when the check is slow", async ({ page }) => {
  await open(page, "Profil");
  await page.getByRole("button", { name: "Ham YAML" }).click();
  const ta = page.getByLabel("profile.yaml");
  await expect(ta).toHaveValue(/basics:/);
  const text = await ta.inputValue();
  await late(page, (b) => (b.includes("493300394") ? 700 : 0)); // ProfileService.CheckYAML
  await ta.fill(text + "\nnotum: [yarim\n");
  await expect(ta).toHaveValue(/notum/); // control
  await page.getByRole("button", { name: "Eğitim", exact: true }).click({ timeout: 300 }).catch(() => {}); // a fix may disable it
  await page.waitForTimeout(1500);
  await page.getByRole("button", { name: "Ham YAML" }).click();
  await page.waitForTimeout(1500);
  await expect(ta).toHaveValue(/notum/, { timeout: 500 });
});

test("inbox: a hidden job stays hidden", async ({ page }) => {
  await open(page, "Gelen Kutusu");
  await page.getByRole("button", { name: "Tümü", exact: true }).click();
  const detail = page.locator("[data-job-detail]");
  await row(page, "Fizyoterapist").click();
  await expect(detail.getByRole("heading", { level: 1, name: "Fizyoterapist" })).toBeVisible();
  await open(page, "Bugün");
  await page.waitForTimeout(500);
  await late(page, (b) => (b.includes("285285733") ? 1200 : 0)); // JobService.ListJobs
  await nav(page, "Gelen Kutusu"); // refreshes the list
  await page.waitForTimeout(200);
  await detail.getByRole("button", { name: "Gizle", exact: true }).click();
  await expect(row(page, "Fizyoterapist")).toHaveCount(0, { timeout: 700 }); // control
  await page.waitForTimeout(3500);
  await expect(row(page, "Fizyoterapist")).toHaveCount(0, { timeout: 500 });
});

test("profile: the warnings follow the language", async ({ page }) => {
  await open(page, "Profil");
  const name = page.getByLabel("Ad soyad").first();
  const before = await name.inputValue();
  await name.fill("");
  await page.getByRole("button", { name: "Kaydet", exact: true }).first().click();
  await expect(page.locator("main")).toContainText("ad soyad boş");
  await nav(page, "Ayarlar");
  await page.locator("select").filter({ has: page.locator('option[value="en"]') }).first().selectOption("en");
  await nav(page, "Profile");
  await expect(page.locator("main").filter({ visible: true })).toContainText(/warning/);
  await expect(page.locator("main").filter({ visible: true })).not.toContainText("ad soyad boş", { timeout: 3000 });
  await page.getByLabel(/name/i).first().fill(before);
});
