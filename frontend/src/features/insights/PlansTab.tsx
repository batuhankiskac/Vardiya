import { useCallback, useEffect, useState } from "react";
import { AlertCircle, BookmarkCheck, BookmarkPlus, ExternalLink, Loader2, RefreshCw, Trash2 } from "lucide-react";
import { InsightsService, SystemService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";

/** A plan generation requested from the skills tab. */
export interface PlanRequest {
  skill: string;
  demand: number;
  nonce: number;
}

const kindLabels: Record<string, string> = { docs: "Doküman", course: "Kurs", video: "Video", book: "Kitap", practice: "Pratik" };

function PlanView({ plan, busy, onSave, onRegenerate, onToggle, onDelete }: {
  plan: insights.Plan;
  busy: boolean;
  onSave: (saved: boolean) => void;
  onRegenerate: () => void;
  onToggle: (taskId: string, done: boolean) => void;
  onDelete: () => void;
}) {
  const done = new Set(plan.done ?? []);
  const pct = plan.total > 0 ? Math.round((done.size / plan.total) * 100) : 0;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-[15px] font-semibold">{plan.skill}</h2>
        <Badge tone="warning">Öneri</Badge>
        {plan.saved && <Badge tone="success">Kaydedildi</Badge>}
        {plan.stale && <Badge tone="outline">Profil değişti</Badge>}
        <span className="flex-1" />
        <Button size="sm" variant="outline" active={plan.saved} disabled={busy} onClick={() => onSave(!plan.saved)}>
          {plan.saved ? <BookmarkCheck size={12} /> : <BookmarkPlus size={12} />}
          {plan.saved ? "Kaydedildi" : "Planı kaydet"}
        </Button>
        <Button size="sm" variant="ghost" disabled={busy} onClick={onRegenerate} title="Yeniden üret (ilerleme sıfırlanır)">
          {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          Yeniden üret
        </Button>
        {plan.saved && (
          <Button size="sm" variant="ghost" disabled={busy} onClick={onDelete} title="Planı sil">
            <Trash2 size={12} />
          </Button>
        )}
      </div>
      <p className="rounded-md bg-warning/10 px-3 py-1.5 text-[11.5px] text-warning">{plan.disclaimer}</p>
      {plan.summary && <p className="selectable text-[13px] leading-relaxed">{plan.summary}</p>}
      {plan.saved && plan.total > 0 && (
        <div className="flex items-center gap-2 text-[12px] text-muted">
          <span className="h-1.5 w-40 overflow-hidden rounded bg-hover">
            <span className="block h-full bg-success" style={{ width: `${pct}%` }} />
          </span>
          {done.size}/{plan.total} görev · %{pct}
        </div>
      )}
      {(plan.weeks ?? []).map((w) => (
        <section key={w.week} className="rounded-lg border border-border bg-panel/60 px-3.5 py-3">
          <h3 className="text-[12.5px] font-semibold">
            {w.week}. hafta <span className="font-normal text-muted">· {w.goal}</span>
          </h3>
          <ul className="mt-2 space-y-1">
            {(w.tasks ?? []).map((t) => (
              <li key={t.id} className="flex items-start gap-2 text-[12.5px]">
                <input
                  type="checkbox"
                  className="mt-0.5 accent-[var(--accent)]"
                  checked={done.has(t.id)}
                  disabled={!plan.saved || busy}
                  onChange={(e) => onToggle(t.id, e.target.checked)}
                  title={plan.saved ? "" : "İlerlemeyi işaretlemek için planı kaydet"}
                />
                <span className={cn("selectable", done.has(t.id) && "text-subtle line-through")}>{t.text}</span>
              </li>
            ))}
          </ul>
          {(w.resources ?? []).length > 0 && (
            <ul className="mt-2.5 space-y-0.5 border-t border-border pt-2 text-[12px]">
              {(w.resources ?? []).map((r, i) => (
                <li key={i} className="flex items-center gap-1.5">
                  <Badge tone="outline">{kindLabels[r.kind] ?? r.kind}</Badge>
                  {r.url ? (
                    <button type="button" className="inline-flex items-center gap-1 text-accent hover:underline cursor-default" onClick={() => SystemService.OpenURL(r.url).catch(() => {})}>
                      {r.title}
                      <ExternalLink size={10} />
                    </button>
                  ) : (
                    <span className="selectable">{r.title}</span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
      {plan.project && (
        <section className="rounded-lg border border-accent/40 bg-accent-soft/40 px-3.5 py-3">
          <h3 className="text-[12.5px] font-semibold">Portfolyo projesi: {plan.project.title}</h3>
          <p className="selectable mt-1 text-[12.5px] leading-relaxed">{plan.project.description}</p>
          {(plan.project.deliverables ?? []).length > 0 && (
            <ul className="selectable mt-1.5 list-disc space-y-0.5 pl-4 text-[12.5px]">
              {(plan.project.deliverables ?? []).map((d, i) => (
                <li key={i}>{d}</li>
              ))}
            </ul>
          )}
          {plan.project.factHint && (
            <p className="selectable mt-2 text-[12px] text-muted">
              Bitirince profiline ekleyebileceğin olgu (yalnızca gerçekten yaptıysan): <q>{plan.project.factHint}</q>
            </p>
          )}
        </section>
      )}
      <p className="text-[11px] text-subtle">{plan.generatedBy && `Üreten: ${plan.generatedBy}`}</p>
    </div>
  );
}

export function PlansTab({ active, request }: { active: boolean; request: PlanRequest | null }) {
  const [saved, setSaved] = useState<insights.Plan[]>([]);
  const [current, setCurrent] = useState<insights.Plan | null>(null);
  const [busy, setBusy] = useState(false);
  const [generating, setGenerating] = useState("");
  const [error, setError] = useState("");

  const loadSaved = useCallback(() => {
    InsightsService.Plans()
      .then((p) => setSaved(p ?? []))
      .catch((e) => setError(errText(e)));
  }, []);
  useEffect(() => {
    if (active) loadSaved();
  }, [active, loadSaved]);

  const generate = useCallback(
    (skill: string, demand: number, force: boolean) => {
      setBusy(true);
      setGenerating(skill);
      setError("");
      InsightsService.GeneratePlan(skill, demand, force)
        .then((p) => {
          if (p) setCurrent(p);
          loadSaved();
        })
        .catch((e) => setError(errText(e)))
        .finally(() => {
          setBusy(false);
          setGenerating("");
        });
    },
    [loadSaved],
  );

  // A request from the skills tab: show the stored plan or generate one.
  const nonce = request?.nonce;
  useEffect(() => {
    if (request) generate(request.skill, request.demand, false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nonce]);

  const apply = (p: Promise<insights.Plan | null>) => {
    setBusy(true);
    setError("");
    p.then((pl) => {
      setCurrent(pl);
      loadSaved();
    })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="grid grid-cols-[200px_1fr] gap-4">
      <aside className="space-y-1">
        <h3 className="text-[11px] font-semibold tracking-wide text-subtle uppercase">Kayıtlı planlar</h3>
        {saved.length === 0 && <p className="text-[12px] text-subtle">Henüz kayıtlı plan yok. "Beceriler" sekmesinden bir eksik beceri için plan oluştur.</p>}
        {saved.map((p) => {
          const pct = p.total > 0 ? Math.round(((p.done ?? []).length / p.total) * 100) : 0;
          return (
            <button
              key={p.skillKey}
              type="button"
              onClick={() => setCurrent(p)}
              className={cn("flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[12.5px] cursor-default", current?.skillKey === p.skillKey ? "bg-selected font-medium" : "hover:bg-hover")}
            >
              <span className="min-w-0 flex-1 truncate">{p.skill}</span>
              <span className="text-[11px] text-subtle">%{pct}</span>
            </button>
          );
        })}
      </aside>
      <div className="min-w-0">
        {error && (
          <div className="mb-2 flex items-start gap-1.5 text-[12px] text-danger">
            <AlertCircle size={13} className="mt-0.5 shrink-0" />
            <span className="selectable">{error}</span>
          </div>
        )}
        {generating && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-muted">
            <Loader2 size={14} className="animate-spin" />
            "{generating}" için plan hazırlanıyor… kaliteli modelle bir dakika sürebilir.
          </div>
        )}
        {!generating && !current && <p className="py-6 text-[13px] text-subtle">Soldan kayıtlı bir plan seç ya da "Beceriler" sekmesinden yeni plan oluştur.</p>}
        {!generating && current && (
          <PlanView
            key={current.skillKey}
            plan={current}
            busy={busy}
            onSave={(s) => apply(InsightsService.SavePlan(current.skillKey, s))}
            onRegenerate={() => generate(current.skill, current.demand, true)}
            onToggle={(id, d) => apply(InsightsService.SetPlanTask(current.skillKey, id, d))}
            onDelete={() => {
              InsightsService.SavePlan(current.skillKey, false)
                .then(() => {
                  setCurrent(null);
                  loadSaved();
                })
                .catch((e) => setError(errText(e)));
            }}
          />
        )}
      </div>
    </div>
  );
}
