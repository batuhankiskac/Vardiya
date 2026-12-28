import { useEffect, useRef, useState } from "react";
import { AlertTriangle, EyeOff, GitMerge, Undo2 } from "lucide-react";
import { JobService, QualityService, model, type DuplicateInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Badge } from "../../components/ui/badge";
import { errText } from "../../lib/errors";
import { confirmAction } from "../../lib/confirm";
import { label, sourceLabels, stateLabels } from "../../lib/labels";
import { useFocusBack } from "../../lib/useFocusBack";
import { flagMeta } from "./FlagBadges";
import { openExternal } from "../../lib/openExternal";
import { useT } from "../../i18n";

interface Props {
  job: model.Job;
  /** A merge/hide changed the pool: refetch the list and the detail. */
  onChanged: () => void;
}

/**
 * "Warnings": every quality flag with its explanation, and for duplicates the
 * other copies of the job with merge/hide actions. Renders nothing for a
 * clean job.
 */
export function QualityPanel({ job, onChanged }: Props) {
  const t = useT();
  const flags = job.flags ?? [];
  const isDup = flags.some((f) => f.code === "duplicate");
  const [info, setInfo] = useState<DuplicateInfo | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const shown = useRef(job.id);
  shown.current = job.id;
  useFocusBack(busy);

  useEffect(() => {
    let alive = true;
    QualityService.Duplicates(job.id)
      .then((d) => alive && setInfo(d))
      .catch(() => alive && setInfo(null));
    return () => {
      alive = false;
    };
  }, [job.id, isDup, (job.postings ?? []).length]);

  const act = (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    const id = job.id;
    fn()
      .then(() => {
        onChanged();
        // Read before the buttons are enabled again: the row of this one may be gone.
        return QualityService.Duplicates(id).then((d) => shown.current === id && setInfo(d));
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  // The list does not show it otherwise: a copy can be an application with notes and dates.
  const hide = async (o: NonNullable<DuplicateInfo["others"]>[number]) => {
    const plain = !o.userState || o.userState === model.UserState.StateNew || o.userState === model.UserState.StateSaved;
    if (!plain && !(await confirmAction(t("inbox.quality.confirmHide", { title: o.title, state: label(stateLabels, o.userState) }), t("inbox.quality.hide")))) return;
    act(() => JobService.SetUserState(o.id, model.UserState.StateHidden).then(() => QualityService.Rescan()));
  };

  const others = (info?.others ?? []).filter((o) => o.userState !== model.UserState.StateHidden);
  const merged = info?.merged ?? [];
  if (flags.length === 0 && merged.length === 0) return null;

  return (
    <section className="mt-6 border-t border-grid pt-4">
      <h3 className="mb-2 text-[15px] font-bold">{t("inbox.quality.title")}</h3>
      <ul className="space-y-1.5">
        {flags.map((f) => (
          <li key={f.code} className="flex items-start gap-2 text-[13px]">
            <Badge tone={flagMeta[f.code]?.tone ?? "neutral"} className="mt-px">
              {flagMeta[f.code] ? t(flagMeta[f.code].label) : f.code}
            </Badge>
            <span className="selectable text-muted">{f.detail}</span>
          </li>
        ))}
      </ul>

      {others.length > 0 && (
        <div className="mt-3">
          <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.quality.others")}</div>
          <ul className="space-y-1">
            {others.map((o) => (
              <li key={o.id} className="flex flex-wrap items-center gap-2 text-[13px]">
                <Badge tone="outline">{label(sourceLabels, o.source)}</Badge>
                <button type="button" className="min-w-0 truncate rounded-sm text-lacivert hover:underline cursor-default" onClick={() => o.url && openExternal(o.url)} title={o.url}>
                  {o.title}
                </button>
                <span className="text-subtle">{o.company}</span>
                {o.userState && o.userState !== model.UserState.StateNew && <Badge tone="accent">{label(stateLabels, o.userState)}</Badge>}
                <span className="ml-auto flex gap-1">
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => act(() => QualityService.Merge(o.id, job.id))} title={t("inbox.quality.mergeTitle")}>
                    <GitMerge size={12} />
                    {t("inbox.quality.merge")}
                  </Button>
                  <Button size="sm" variant="ghost" disabled={busy} onClick={() => hide(o)} title={t("inbox.quality.hideTitle")}>
                    <EyeOff size={12} />
                    {t("inbox.quality.hide")}
                  </Button>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {merged.length > 0 && (
        <div className="mt-3">
          <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.quality.merged")}</div>
          <ul className="space-y-1">
            {merged.map((o) => (
              <li key={o.id} className="flex items-center gap-2 text-[13px]">
                <Badge tone="outline">{label(sourceLabels, o.source)}</Badge>
                <span className="min-w-0 truncate text-muted">{o.title}</span>
                <Button size="sm" variant="ghost" className="ml-auto" disabled={busy} onClick={() => act(() => QualityService.Unmerge(o.id))}>
                  <Undo2 size={12} />
                  {t("inbox.quality.unmerge")}
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
      {error && (
        <div className="mt-2 flex items-start gap-1.5 text-[13px] text-risk">
          <AlertTriangle size={13} className="mt-0.5 shrink-0" />
          <span>{error}</span>
        </div>
      )}
    </section>
  );
}
