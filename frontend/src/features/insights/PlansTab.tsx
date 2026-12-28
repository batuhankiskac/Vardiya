import { useCallback, useEffect, useState, useRef } from "react";
import { AlertCircle, BookmarkCheck, BookmarkPlus, ExternalLink, Loader2, RefreshCw, Trash2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { confirmAction } from "../../lib/confirm";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { useFocusBack } from "../../lib/useFocusBack";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { cn } from "../../lib/cn";
import { fmtPercent, tDynamic, tRich, useLocale, useT, whenLocaleSaved } from "../../i18n";

/** A plan generation requested from the skills tab. */
export interface PlanRequest {
  skill: string;
  demand: number;
  nonce: number;
}

const kindLabel = (kind: string) => tDynamic(`insights.plans.kind.${kind}`, undefined, kind);

function PlanView({ plan, busy, locked, onSave, onRegenerate, onToggle, onDelete }: {
  plan: insights.Plan;
  busy: boolean;
  locked: boolean; // this plan is being saved or written again
  onSave: (saved: boolean) => void;
  onRegenerate: () => void;
  onToggle: (taskId: string, done: boolean) => void;
  onDelete: () => void;
}) {
  const t = useT();
  const done = new Set(plan.done ?? []);
  const pct = plan.total > 0 ? done.size / plan.total : 0;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-[18px] font-bold">{plan.skill}</h2>
        <Badge tone="outline">{t("insights.plans.suggestion")}</Badge>
        {plan.saved && <Badge tone="success">{t("common.saved")}</Badge>}
        {plan.stale && <Badge tone="outline">{t("insights.plans.profileChanged")}</Badge>}
        <span className="flex-1" />
        <Button size="sm" variant="outline" active={plan.saved} disabled={busy} onClick={() => onSave(!plan.saved)}>
          {plan.saved ? <BookmarkCheck size={12} /> : <BookmarkPlus size={12} />}
          {plan.saved ? t("common.saved") : t("insights.plans.save")}
        </Button>
        <Button size="sm" variant="ghost" disabled={busy} onClick={onRegenerate} title={t("insights.plans.regenerateTitle")}>
          {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          {t("insights.plans.regenerate")}
        </Button>
        {plan.saved && (
          <Button size="sm" variant="ghost" disabled={busy} onClick={onDelete} title={t("insights.plans.delete")}>
            <Trash2 size={12} />
          </Button>
        )}
      </div>
      <p className="border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-[13px] text-warning">{plan.disclaimer}</p>
      {plan.summary && <p className="selectable max-w-[72ch] text-[15px] leading-[1.55]">{plan.summary}</p>}
      {plan.saved && plan.total > 0 && (
        <div className="flex items-center gap-2 text-[12px] text-muted">
          <span className="h-1.5 w-40 overflow-hidden bg-hover">
            <span className="block h-full bg-ok" style={{ width: `${pct * 100}%` }} />
          </span>
          <span>
            {t("insights.plans.progress", { done: done.size, total: plan.total, pct: fmtPercent(pct) })}
          </span>
        </div>
      )}
      {(plan.weeks ?? []).map((w) => (
        <section key={w.week} className="border-t border-grid pt-4">
          <h3 className="flex gap-3 text-[15px] font-bold">
            <span className="shrink-0">{t("insights.plans.week", { n: w.week })}</span>
            <span className="font-normal text-muted">{w.goal}</span>
          </h3>
          <ul className="mt-2 space-y-1">
            {(w.tasks ?? []).map((task) => (
              <li key={task.id} className="flex items-start gap-2 text-[13px]">
                <input
                  aria-labelledby={"task-" + task.id}
                  type="checkbox"
                  className="mt-0.5"
                  checked={done.has(task.id)}
                  disabled={!plan.saved}
                  // Not disabled while locked: that would take the keyboard focus away.
                  onChange={(e) => !locked && onToggle(task.id, e.target.checked)}
                  title={plan.saved ? "" : t("insights.plans.saveToTrack")}
                />
                <span id={"task-" + task.id} className={cn("selectable", done.has(task.id) && "text-subtle line-through")}>{task.text}</span>
              </li>
            ))}
          </ul>
          {(w.resources ?? []).length > 0 && (
            <ul className="mt-2.5 space-y-0.5 border-t border-grid pt-2 text-[13px]">
              {(w.resources ?? []).map((r, i) => (
                <li key={i} className="flex items-center gap-1.5">
                  <Badge tone="outline">{kindLabel(r.kind)}</Badge>
                  {r.url ? (
                    <button type="button" className="inline-flex items-center gap-1 rounded-sm text-lacivert hover:underline cursor-default" onClick={() => openExternal(r.url)}>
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
        <section className="border-l-2 border-lacivert bg-accent-soft px-4 py-3">
          <h3 className="text-[15px] font-bold">{t("insights.plans.project", { title: plan.project.title })}</h3>
          <p className="selectable mt-1 text-[13px] leading-relaxed">{plan.project.description}</p>
          {(plan.project.deliverables ?? []).length > 0 && (
            <ul className="selectable mt-1.5 list-disc space-y-0.5 pl-4 text-[13px]">
              {(plan.project.deliverables ?? []).map((d, i) => (
                <li key={i}>{d}</li>
              ))}
            </ul>
          )}
          {plan.project.factHint && (
            <p className="selectable mt-2 text-[12px] text-muted">
              {tRich("insights.plans.factHint", { fact: <q>{plan.project.factHint}</q> })}
            </p>
          )}
        </section>
      )}
      <p className="text-[12px] text-subtle">{plan.generatedBy && t("insights.plans.generatedBy", { name: plan.generatedBy })}</p>
    </div>
  );
}

export function PlansTab({ active, request }: { active: boolean; request: PlanRequest | null }) {
  const t = useT();
  const [saved, setSaved] = useState<insights.Plan[]>([]);
  const [current, setCurrent] = useState<insights.Plan | null>(null);
  const shown = useRef(current);
  shown.current = current;
  const [saving, setSaving] = useState(false);
  const [generating, setGenerating] = useState("");
  const [error, setError] = useState("");
  useFocusBack(saving || !!generating);

  // Only the newest request may change what is shown.
  const req = useLatestRequest();
  // The plan the user opened stays open when another one is ready.
  const pick = useLatestRequest();
  const [picked, setPicked] = useState(false); // opened while one is being generated
  const [ready, setReady] = useState<insights.Plan | null>(null); // made meanwhile; in no list until it is saved

  // A change of the open plan is a request of its own: a plan can be ticked while another is written.
  const edit = useLatestRequest();
  const list = useLatestRequest();
  const locale = useLocale();

  const loadSaved = useCallback(() => {
    const isLatest = list.begin();
    const unchanged = edit.current();
    // Go writes the warning and the state of the open plan too: they follow the language and the profile.
    const key = shown.current?.skillKey;
    whenLocaleSaved()
      .then(() => Promise.all([InsightsService.Plans(), key ? InsightsService.Plan(key) : null]))
      .then(([p, open]) => {
        if (!isLatest()) return;
        setSaved(p ?? []);
        if (open && unchanged()) setCurrent((c) => (c?.skillKey === open.skillKey ? open : c));
      })
      .catch((e) => setError(errText(e)));
  }, [list, edit]);
  useEffect(() => {
    if (active) loadSaved();
  }, [active, loadSaved, locale]);

  const generate = useCallback(
    (skill: string, demand: number, force: boolean) => {
      const isLatest = req.begin();
      const stillOpen = pick.begin();
      setPicked(false);
      setReady(null);
      setGenerating(skill);
      setError("");
      InsightsService.GeneratePlan(skill, demand, force)
        .then((p) => {
          // The open one may be the old version of this plan.
          if (p && isLatest()) stillOpen() || shown.current?.skillKey === p.skillKey ? setCurrent(p) : setReady(p);
          loadSaved();
        })
        .catch((e) => isLatest() && setError(errText(e)))
        .finally(() => {
          if (isLatest()) setGenerating("");
        });
    },
    [loadSaved, req, pick],
  );

  // A request from the skills tab: show the stored plan or generate one.
  const nonce = request?.nonce;
  useEffect(() => {
    if (request) generate(request.skill, request.demand, false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nonce]);

  const apply = (p: Promise<insights.Plan | null>) => {
    const isLatest = edit.begin();
    const stillOpen = pick.current();
    setSaving(true);
    setError("");
    p.then((pl) => {
      if (isLatest() && stillOpen()) setCurrent(pl);
      loadSaved();
    })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setSaving(false));
  };

  /** A saved plan and its ticked tasks are gone afterwards. */
  const ask = async (plan: insights.Plan, action: string, then: () => void) => {
    if (!plan.saved || (await confirmAction(t("insights.plans.confirmLose", { skill: plan.skill }), action))) then();
  };

  return (
    <div className="grid grid-cols-[200px_1fr] gap-4">
      <aside className="space-y-1">
        <h3 className="text-[15px] font-bold">{t("insights.plans.savedTitle")}</h3>
        {saved.length === 0 && <p className="text-[13px] text-muted">{t("insights.plans.savedEmpty")}</p>}
        {saved.map((p) => {
          const pct = p.total > 0 ? (p.done ?? []).length / p.total : 0;
          return (
            <button
              key={p.skillKey}
              type="button"
              onClick={() => {
                pick.invalidate();
                setPicked(true);
                setCurrent(p);
              }}
              className={cn("flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-[13px] cursor-default", current?.skillKey === p.skillKey ? "bg-selected font-semibold" : "hover:bg-hover")}
            >
              <span className="min-w-0 flex-1 truncate">{p.skill}</span>
              <span className="text-[12px] text-subtle">{fmtPercent(pct)}</span>
            </button>
          );
        })}
      </aside>
      <div className="min-w-0">
        {error && (
          <div className="mb-2 flex items-start gap-1.5 text-[13px] text-risk">
            <AlertCircle size={13} className="mt-0.5 shrink-0" />
            <span className="selectable">{error}</span>
          </div>
        )}
        {generating && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-muted">
            <Loader2 size={14} className="animate-spin" />
            {t("insights.plans.generating", { skill: generating })}
          </div>
        )}
        {ready && ready.skillKey !== current?.skillKey && (
          <div role="status" className="mb-3 flex items-center gap-2 border-l-2 border-lacivert bg-accent-soft px-3 py-1.5 text-[13px]">
            <span className="flex-1">{t("insights.plans.ready", { skill: ready.skill })}</span>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                pick.invalidate();
                setCurrent(ready);
                setReady(null);
              }}
            >
              {t("insights.plans.openReady")}
            </Button>
          </div>
        )}
        {!generating && !current && <p className="py-6 text-[13px] text-subtle">{t("insights.plans.pick")}</p>}
        {(!generating || picked) && current && (
          <PlanView
            key={current.skillKey}
            plan={current}
            busy={saving || !!generating}
            locked={saving || generating === current.skill}
            onSave={(s) => {
              const save = () => apply(InsightsService.SavePlan(current.skillKey, s));
              if (s) save();
              else ask(current, t("common.delete"), save);
            }}
            onRegenerate={() => ask(current, t("insights.plans.regenerate"), () => generate(current.skill, current.demand, true))}
            onToggle={(id, d) => apply(InsightsService.SetPlanTask(current.skillKey, id, d))}
            onDelete={() =>
              ask(current, t("common.delete"), () => {
                InsightsService.SavePlan(current.skillKey, false)
                  .then(() => {
                    setCurrent((c) => (c?.skillKey === current.skillKey ? null : c));
                    loadSaved();
                  })
                  .catch((e) => setError(errText(e)));
              })
            }
          />
        )}
      </div>
    </div>
  );
}
