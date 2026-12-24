import { useEffect, useRef, useState } from "react";
import { Loader2, X } from "lucide-react";
import { MatchService, model, type MatchStatus, type profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { errText } from "../../lib/errors";
import { useCommand } from "../../lib/commands";
import { useT } from "../../i18n";

interface Props {
  filter: model.JobFilter;
  setFilter: (f: model.JobFilter) => void;
  progress: model.MatchProgress;
  /** The inbox is on screen; the profile and threshold may have changed meanwhile. */
  active: boolean;
  profile: profile.Profile | null;
  selectedId: number | null;
  onOpenProfile: () => void;
  /** Called after a run was started or finished so the list refetches. */
  onChanged: () => void;
}

/**
 * Matching controls of the inbox: run on the filtered list or the selected
 * job (with a confirmation that states what is sent to the provider), the
 * "Sadece bana uygun" quick filter, progress, and the stale-profile banner.
 */
export function MatchBar({ filter, setFilter, progress, active, profile, selectedId, onOpenProfile, onChanged }: Props) {
  const t = useT();
  const [status, setStatus] = useState<MatchStatus | null>(null);
  // What the confirmed run looks at: the filtered list, or all out-of-date results.
  const [confirm, setConfirm] = useState<{ count: number; stale: boolean } | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  // The confirmed count belongs to the filter it was asked for.
  useEffect(() => setConfirm(null), [filter]);
  const filterRef = useRef(filter);
  filterRef.current = filter;

  // Refresh the counts when a run ends or the profile might have changed.
  useEffect(() => {
    if (!progress.active) MatchService.Status().then(setStatus).catch(() => {});
  }, [progress.active, progress.summary, active, profile]);

  const timer = useRef(0);
  const report = (text: string) => {
    setMsg(text);
    clearTimeout(timer.current); // of the message before
    timer.current = window.setTimeout(() => setMsg(""), 7000);
  };

  const ask = () => {
    setBusy(true);
    MatchService.CountFiltered(filter)
      .then((n) => {
        if (filterRef.current !== filter) return; // counted for an older filter
        if (n === 0) report(t("inbox.match.noJobs"));
        else setConfirm({ count: n, stale: false });
      })
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const run = (stale: boolean) => {
    setConfirm(null);
    setBusy(true);
    (stale ? MatchService.StartStale() : MatchService.StartFiltered(filter, false))
      .then(() => onChanged())
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const runSelected = () => {
    if (selectedId == null) return;
    setBusy(true);
    MatchService.Start([selectedId], true, true)
      .then(() => onChanged())
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const noProfile = status && !status.hasProfile;
  // Palette: "Match" runs the same confirm flow as the button.
  useCommand("match-filtered", () => (noProfile ? report(t("inbox.match.needProfile")) : ask()));
  const threshold = status?.settings.threshold ?? 60;
  const topN = status?.settings.topN ?? 40;

  // Rendered as `contents` inside the inbox action row (see ExtractBar).
  return (
    <div className="contents">
      <Button size="sm" variant="outline" disabled={busy || progress.active || !!noProfile} onClick={ask} title={t("inbox.match.runTitle")}>
        {t("inbox.match.run")}
      </Button>
      <Button size="sm" variant="outline" disabled={busy || progress.active || selectedId == null || !!noProfile} onClick={runSelected} title={t("inbox.match.scoreSelectedTitle")}>
        {t("inbox.match.scoreSelected")}
      </Button>
      {progress.active && (
        <span className="flex items-center gap-1 text-[12px] text-muted">
          <Loader2 size={11} className="animate-spin" />
          {progress.phase === "rerank"
            ? t("inbox.match.scoring", { done: progress.reranked, total: progress.toRerank })
            : progress.phase === "prefilter"
              ? t("inbox.match.prefilter")
              : t("inbox.match.filtering")}
          <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => MatchService.Cancel()} title={t("inbox.match.stop")} aria-label={t("inbox.match.stopAria")}>
            <X size={12} />
          </Button>
        </span>
      )}
      {noProfile && (
        <div className="order-2 mt-1 basis-full text-[13px] text-muted">
          {t("inbox.match.needProfilePrefix")}
          <button type="button" className="cursor-default rounded-sm font-semibold text-lacivert hover:underline" onClick={onOpenProfile}>
            {t("inbox.match.fillProfile")}
          </button>
          .
        </div>
      )}
      {status && status.stale > 0 && !progress.active && (
        <div className="order-2 mt-1 flex basis-full flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1 text-[13px]">
          <span>{t("inbox.match.staleBanner", { count: status.stale })}</span>
          <Button size="sm" variant="primary" disabled={busy} onClick={() => setConfirm({ count: status.stale, stale: true })}>
            {t("inbox.match.rematch")}
          </Button>
        </div>
      )}
      {confirm !== null && (
        <div className="order-2 mt-1 flex basis-full flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>
            {t("inbox.match.confirm", { count: confirm.count, topN })}
          </span>
          <Button size="sm" variant="primary" onClick={() => run(confirm.stale)}>
            {t("inbox.extract.confirmYes")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(null)}>
            {t("common.cancel")}
          </Button>
        </div>
      )}
      <div className="order-3 -ml-1.5 flex basis-full flex-wrap items-center gap-x-3">
        <Checkbox
          checked={(filter.minScore ?? 0) > 0}
          onChange={(on) => setFilter({ ...filter, minScore: on ? threshold : 0 } as model.JobFilter)}
          label={t("inbox.match.onlyFit", { n: filter.minScore || threshold })}
        />
        <Checkbox checked={!!filter.hideFilteredOut} onChange={(on) => setFilter({ ...filter, hideFilteredOut: on } as model.JobFilter)} label={t("inbox.match.hideFiltered")} />
      </div>
      {(msg || (!progress.active && progress.summary)) && <div className="order-3 basis-full px-0.5 text-[12px] text-muted selectable">{msg || progress.summary}</div>}
      {!progress.active && progress.lastError && !msg && <div className="order-3 basis-full px-0.5 text-[12px] text-risk selectable">{progress.lastError}</div>}
    </div>
  );
}
