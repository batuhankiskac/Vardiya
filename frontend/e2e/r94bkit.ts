import { createServer } from "node:http";
import type { Browser, Page } from "@playwright/test";
import { board, boards, fetched, sql, start, svc } from "./r93bkit";
import { connect, nav } from "./provider";
export { board, boards, fetched, sql, start, svc, connect, nav };

/** An AI provider that reads postings, scores them and writes packages. */
export const ai = { calls: [] as string[], delay: 0, status: "met" as string, slow: {} as Record<string, number>, bodies: [] as string[] };
const ids = (s: string) => [...new Set(s.match(/exp\.\w+\.b\d+/g) ?? [])];
const letter = "I look after patients on the ward and keep the shift plan. ";
const out: Record<string, (u: string) => any> = {
  job_extraction: (u) => ({
    employment_type: "full_time", remote: "onsite", city: null, country: null, deadline: null, language: "en", role_category: "healthcare", seniority: "mid",
    skills_required: ["Ventilator"], skills_nice: [], requirements: { class_years: null, gpa_min: null, graduation_window: null, languages: [], other: [] },
    summary_tr: "Read by the model.", salary_text: null, evidence: [],
  }),
  job_match: (u) => ({ requirements: ["A", "B", "C"].map((n) => ({ text: "Need " + n, weight: "must", weight_source: "stated", status: ai.status, fact_ids: ids(u).slice(0, 1), note: "n" })), verdict_tr: "Apply now", gaps: [] }),
  cv_selection: (u) => ({ fact_ids: ids(u).slice(0, 4), skills: [], rationale_tr: "r" }),
  cv_bullets: (u) => ({ bullets: ids(u).map((id) => ({ fact_id: id, text: "Model bullet " + id })) }),
  entailment: (u) => ({ results: ids(u).map((id) => ({ id, verdict: "supported", reason: "" })) }),
  cover_letter: () => ({ text: letter.repeat(8), fact_ids: [] }),
  form_answers: () => ({ answers: ["why_company", "why_role", "relevant_experience"].map((key) => ({ key, text: "Model answer", fact_ids: [] })) }),
};
export async function provider() {
  const server = createServer((req, res) => {
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      const body = JSON.parse(raw || "{}");
      const name = body.response_format?.json_schema?.name ?? "";
      const user = JSON.stringify((body.messages ?? []).slice(1));
      ai.calls.push(name);
      ai.bodies.push(user);
      setTimeout(() => {
        res.writeHead(200, { "content-type": "application/json" });
        res.end(JSON.stringify({ id: "x", object: "chat.completion", model: "m", choices: [{ index: 0, message: { role: "assistant", content: JSON.stringify(out[name]?.(user) ?? {}) }, finish_reason: "stop" }], usage: { prompt_tokens: 1, completion_tokens: 1 } }));
      }, ai.slow[name] ?? ai.delay);
    });
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  server.unref();
  return `http://127.0.0.1:${(server.address() as any).port}/v1`;
}
