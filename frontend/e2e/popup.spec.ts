import { expect, test, type Page } from "@playwright/test";
import path from "node:path";

// The function that the extension runs in the page, without the extension.
const popup = path.resolve(import.meta.dirname, "../../extension/popup.js");
const frame = `<iframe src="https://boards.greenhouse.io/embed/job_app?for=acme&amp;token=123"></iframe>`;
const link = (s: string) => `<li><a href="#">${s}</a></li>`;
const menu = `<header><nav><ul>${Array.from({ length: 45 }, (_, i) => link(`Ürünler ve çözümler ${i + 1}`)).join("")}</ul></nav></header>`;
const footer = `<footer>${"Çerez politikası, kişisel verilerin korunması ve kullanım koşulları. ".repeat(12)}</footer>`;

async function read(page: Page, body: string): Promise<{ frame?: string; html?: string }> {
  await page.route("https://boards.greenhouse.io/**", (r) => r.fulfill({ body: "<p>frame</p>", contentType: "text/html" }));
  await page.setContent(`<!doctype html><html><head><title>Kariyer | Acme</title></head><body>${body}</body></html>`);
  await page.addScriptTag({ path: popup });
  return page.evaluate("pageHTML()");
}

test("a short main with a frame, and a posting of its own", async ({ page }) => {
  expect((await read(page, `${menu}<main><p>Acme'de çalışmak harika.</p>${frame}</main>${footer}`)).frame).toContain("token=123");
  const own = `<main><h1>Hemşire</h1><p>${"Servisimizde vardiyalı çalışacak ekip arkadaşı arıyoruz. ".repeat(40)}</p>${frame}</main>`;
  expect((await read(page, own)).html).toContain("Hemşire");
});

test("the menu and the footer are no posting text on a page without main", async ({ page }) => {
  const got = await read(page, `${menu}<div class="content"><p>Acme'de çalışmak harika.</p>${frame}</div>${footer}`);
  expect(got.frame ?? "").toContain("token=123");
});
