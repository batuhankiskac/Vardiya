import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Loader2 } from "lucide-react";
import { AppService, MatchService, OnboardingService, model, type FirstJobsStatus } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { useMatchProgress } from "../../lib/useMatchProgress";
import { fmtNumber, tRich, useT } from "../../i18n";
import { FIRST_TOP_N } from "./shared";

/** One roster row of the first-jobs screen: status mark | what | detail. */
function RunRow({ state, title, children }: { state: "wait" | "run" | "ok" | "skip"; title: string; children?: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[20px_minmax(0,1fr)] gap-x-3 border-b border-grid py-3">
      <div className="pt-0.5">
        {state === "run" ? (
          <Loader2 size={14} className="animate-spin text-lacivert" />
        ) : state === "ok" ? (
          <Check size={14} className="text-ok" />
        ) : (
          <span className="mt-1 block h-2.5 w-2.5 rounded-full border border-grid-strong" />
        )}
      </div>
      <div className="min-w-0">
        <div className={cn("text-[13px] font-semibold", (state === "wait" || state === "skip") && "text-muted")}>{title}</div>
        {children}
      </div>
    </div>
  );
}

function Bar({ value, total }: { value: number; total: number }) {
  const pct = total > 0 ? Math.min(100, Math.round((value / total) * 100)) : 0;
  return (
    <div className="mt-1.5 h-1.5 overflow-hidden bg-grid">
      <div className="h-full bg-lacivert transition-[width]" style={{ width: `${pct}%` }} />
    </div>
  );
}

/**
 * "İlk ilanların hazırlanıyor": the backend fetches (or waits for the
 * first-launch fetch), then scores the best 10 eligible jobs. The user can
 * leave at any time; the run continues and Bugün shows the result.
 */
export function FirstJobsStep({
  fetch,
  autoStart,
  onStarted,
  onActive,
}: {
  fetch: model.FetchProgress;
  autoStart: boolean;
  onStarted: () => void;
  onActive: (active: boolean) => void;
}) {
  const t = useT();
  const [st, setSt] = useState<FirstJobsStatus | null>(null);
  const [ready, setReady] = useState<{ profile: boolean; provider: boolean } | null>(null);
  const [err, setErr] = useState("");
  const matching = useMatchProgress();
  const started = useRef(false);

  const poll = useCallback(
    () =>
      OnboardingService.FirstJobs()
        .then((s) => {
          setSt(s);
          onActive(s.active);
          return s;
        })
        .catch(() => null),
    [onActive],
  );

  const start = useCallback(
    async (r: { profile: boolean; provider: boolean }) => {
      setErr("");
      try {
        await OnboardingService.StartFirstJobs(r.profile && r.provider ? FIRST_TOP_N : 0);
        onStarted();
        await poll();
      } catch (e) {
        setErr(errText(e));
      }
    },
    [onStarted, poll],
  );

  useEffect(() => {
    let alive = true;
    Promise.all([poll(), AppService.Onboarding(), MatchService.Status()])
      .then(([s, o, m]) => {
        if (!alive) return;
        const r = { profile: m.hasProfile, provider: o.hasProvider };
        setReady(r);
        // Back from connecting a provider while the run still only collects.
        const scoreToo = !!s?.active && s.phase === "fetch" && s.topN === 0 && r.profile && r.provider;
        // A running one is told as well: the backend starts over when the profile changed.
        if (!started.current && (scoreToo || autoStart)) {
          started.current = true;
          start(r);
        }
      })
      .catch((e) => alive && setErr(errText(e)));
    return () => {
      alive = false;
    };
    // Run once on entering the step; autoStart is consumed via onStarted.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const active = !!st?.active;
  useEffect(() => {
    const id = setInterval(poll, active ? 700 : 3000);
    return () => clearInterval(id);
  }, [poll, active]);
  useEffect(() => () => onActive(false), [onActive]);

  const phase = st?.phase ?? "";
  const topN = st?.topN ?? 0;
  const canScore = !!ready?.profile && !!ready?.provider;
  const neverStarted = phase === "" && !active;
  const fetchState = phase === "fetch" ? "run" : neverStarted ? "wait" : "ok";
  const scoreState = phase === "score" ? "run" : phase === "done" && topN > 0 ? "ok" : topN === 0 && !neverStarted ? "skip" : "wait";
  const toRerank = matching.toRerank || topN;
  // Nothing to look forward to after a fetch-only run or when every call failed.
  const scoredAny = topN > 0 && !(matching.failed > 0 && matching.failed >= matching.reranked);

  return (
    <div>
      <h2 className="text-[18px] font-bold">{phase === "done" ? t("onboarding.first.titleDone") : t("onboarding.first.title")}</h2>
      <p className="mt-1 mb-3 max-w-[72ch] text-[13px] text-muted">
        {t("onboarding.first.lead", { n: FIRST_TOP_N })}
      </p>

      <div className="border-t border-grid">
        <RunRow state={fetchState} title={t("onboarding.first.collecting")}>
          {phase === "fetch" && fetch.running ? (
            <>
              <div className="mt-0.5 flex gap-4 text-[12px] text-muted">
                <span>
                  {tRich("onboarding.first.sources", { done: <span className="num">{fetch.done}</span>, total: <span className="num">{fetch.total}</span> }, fetch.total)}
                </span>
                <span>{tRich("onboarding.first.newJobs", { n: <span className="num">{fmtNumber(fetch.newJobs)}</span> }, fetch.newJobs)}</span>
                {st?.waitingFetch && <span>{t("onboarding.first.waitingFetch")}</span>}
              </div>
              <Bar value={fetch.done} total={fetch.total} />
            </>
          ) : phase === "fetch" ? (
            <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.preparing")}</div>
          ) : fetchState === "ok" ? (
            <div className="mt-0.5 text-[12px] text-muted">
              {t("onboarding.first.done")}
              {fetch.finishedAt && fetch.total > 0
                ? ` ${t("onboarding.first.lastFetch", { count: fetch.newJobs })}${fetch.failed > 0 ? t("common.toast.fetchFailedSources", { count: fetch.failed }) : ""}.`
                : ""}
            </div>
          ) : null}
        </RunRow>
        <RunRow state={scoreState} title={t("onboarding.first.scoring", { n: FIRST_TOP_N })}>
          {phase === "score" &&
            (matching.active && matching.phase === "rerank" ? (
              <>
                <div className="mt-0.5 text-[12px] text-muted">
                  {tRich("onboarding.first.scored", { done: <span className="num">{matching.reranked}</span>, total: <span className="num">{toRerank}</span> }, toRerank)}
                  {matching.failed > 0 ? t("common.toast.errorsSuffix", { count: matching.failed }) : ""}
                </div>
                <Bar value={matching.reranked} total={toRerank} />
              </>
            ) : (
              <div className="mt-0.5 text-[12px] text-muted">{matching.active ? t("onboarding.first.filtering") : t("onboarding.first.queued")}</div>
            ))}
          {scoreState === "skip" && <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.skipped")}</div>}
          {scoreState === "wait" && !canScore && ready && <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.needs")}</div>}
        </RunRow>
      </div>

      <p className="mt-3 text-[12px] text-subtle">{t("onboarding.first.quota", { n: FIRST_TOP_N })}</p>

      <div className="mt-4 flex flex-wrap items-center gap-3">
        {neverStarted && ready && (
          <Button variant="primary" onClick={() => start(ready)}>
            {canScore ? t("onboarding.first.prepare") : t("onboarding.first.collect")}
          </Button>
        )}
        {active && (
          <Button variant="outline" onClick={() => OnboardingService.CancelFirstJobs().then(poll)}>
            {t("onboarding.first.stop")}
          </Button>
        )}
        {!active && (phase === "cancelled" || phase === "error" || !!st?.error) && ready && (
          <Button variant="ghost" onClick={() => ready && start(ready)}>
            {t("onboarding.first.retry")}
          </Button>
        )}
      </div>
      {phase === "done" && (
        <div className="mt-3 flex items-center gap-1.5 text-[13px] text-ok">
          <Check size={13} /> {st?.message || t("onboarding.first.ready")} {scoredAny && t("onboarding.first.waitingToday")}
        </div>
      )}
      {phase === "cancelled" && (
        <div className="mt-3 text-[13px] text-muted">{t("onboarding.first.cancelled")}</div>
      )}
      {(st?.error || err) && <div className="selectable mt-3 text-[13px] text-risk">{st?.error || err}</div>}
    </div>
  );
}
