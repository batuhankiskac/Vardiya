import { createServer } from "node:http";
import { expect, type Page } from "./app";

// A provider whose answers pass the app's checks. cfg.fail = 401 makes it refuse, cfg.delay slows it down.
export const cfg = { delay: 0, fail: 0, calls: [] as string[] };
const ids = (s: string) => [...new Set(s.match(/exp\.\w+\.b\d+/g) ?? [])];
const answers: Record<string, (user: string) => any> = {
  cv_selection: (u) => ({ fact_ids: ids(u).slice(0, 4), skills: [], rationale_tr: "r" }),
  cv_bullets: (u) => ({ bullets: ids(u).map((id) => ({ fact_id: id, text: "Model bullet " + id })) }),
  entailment: (u) => ({ results: ids(u).map((id) => ({ id, verdict: "supported", reason: "" })) }),
  cover_letter: () => ({ text: "Model letter" + " word".repeat(50), fact_ids: [] }),
  form_answers: () => ({ answers: ["why_company", "why_role", "relevant_experience"].map((key) => ({ key, text: "Model answer", fact_ids: [] })) }),
  interview_prep: () => ({ questions: Array.from({ length: 12 }, (_, i) => ({ kind: "technical", text: `Question about ward ${i}?`, why: "", skill: "", fact_ids: [], star: { situation: "", task: "", action: "", result: "" }, prepare: "p" })), ask: ["One?", "Two?", "Three?"] }),
  interview_feedback: () => ({ summary: "Model feedback", strengths: [], improve: [], unsupported: [], rubric: { structure: 3, evidence: 3, result: 3, clarity: 3, structure_note: "", evidence_note: "", result_note: "", clarity_note: "" } }),
  bullet_questions: (u) => ({ items: ids(u).map((id) => ({ id, questions: ["How many patients?"] })) }),
  strengthened_bullets: (u) => ({ bullets: ids(u).map((id) => ({ id, text: "Model bullet", tech: [] })) }),
  cv_import: () => ({
    basics: { name: null, email: null, phone: null, city: "Berlin", summary: null, military_status: null, links: [] }, education: [], projects: [], skills: [], languages: [], certifications: [], licences: [],
    experience: [{ company: "Deneme Hastanesi", role: "Hemşire", type: "full_time", location: null, start: "2020-01", end: "2022-01", quote: "Hemşire, Deneme Hastanesi 2020-01 2022-01", bullets: [] }],
  }),
};
export async function provider() {
  const server = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      const body = JSON.parse(raw || "{}");
      const name = body.response_format?.json_schema?.name ?? "";
      const user = JSON.stringify((body.messages ?? []).slice(1));
      cfg.calls.push(name);
      setTimeout(() => {
        res.writeHead(cfg.fail || 200, { "content-type": "application/json" });
        res.end(JSON.stringify(cfg.fail ? { error: { message: "Incorrect API key provided" } } : { id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(answers[name]?.(user) ?? {}) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, cfg.delay);
    });
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  return { url: `http://127.0.0.1:${(server.address() as any).port}/v1`, close: () => server.close() };
}
export const nav = (page: Page, s: string) => page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + s) }).click();
/** Adds the provider and routes both tasks to it. */
export async function connect(page: Page, url: string) {
  await nav(page, "Settings");
  await expect(page.getByRole("heading", { name: "Providers", exact: true })).toBeVisible();
  await page.waitForTimeout(300);
  if (await page.getByRole("button", { name: /^Fake/ }).count()) return;
  await page.locator("select").filter({ hasText: "Choose a provider type" }).selectOption("custom");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const f = page.locator("div.rounded-lg").filter({ hasText: "Base URL" }).filter({ visible: true });
  await f.getByLabel(/^Name/).fill("Fake");
  await f.getByLabel(/^Model/).fill("fake-model");
  await f.getByLabel(/Base URL/).fill(url);
  await f.getByRole("button", { name: "Save" }).click();
  const rows = page.locator("section").filter({ has: page.getByRole("heading", { name: "Task routing", exact: true }) }).locator("div.grid");
  for (let i = 0; i < 2; i++) {
    await rows.nth(i).locator("select").selectOption({ label: "Fake" });
    await rows.nth(i).getByRole("button", { name: "Apply" }).click();
    await expect(rows.nth(i).getByRole("button", { name: "Saved" })).toBeVisible();
  }
}
/** Opens the application package of the nursing job; makes it when there is none. */
export async function pkg(page: Page) {
  await nav(page, "Inbox");
  await page.getByRole("option", { name: /Örnek Körfez/ }).click();
  await page.locator("[data-job-detail]").getByRole("button", { name: "Prepare application" }).click();
  const create = page.getByRole("button", { name: "Create package" });
  const regen = page.getByRole("button", { name: "Regenerate CV" });
  await expect(create.or(regen)).toBeVisible();
  if (await create.isVisible()) await create.click();
  await expect(regen).toBeEnabled();
}
