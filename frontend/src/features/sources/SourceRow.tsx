import { useState } from "react";
import { AlertCircle, CheckCircle2, ChevronDown, ChevronRight, RefreshCw, Settings2, Trash2 } from "lucide-react";
import { model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { formatDateTime, formatDuration, relativeTime } from "../../lib/format";
import { countryLabel, label, sourceLabels } from "../../lib/labels";
import { cn } from "../../lib/cn";
import { fmtNumber, useLocale, useT } from "../../i18n";

interface Props {
  row: model.SourceStatus;
  running: boolean;
  fetching: boolean; // this very source is being fetched right now
  /** The switch as last set, also while it is being saved. */
  on: boolean;
  onToggle: (enabled: boolean) => void;
  onFetch: () => void;
  onConfig: () => void;
  onRemove: () => void;
}

/** One source line of the Sources table; a failed fetch expands to its full error text. */
export function SourceRow({ row: r, on, running, fetching, onToggle, onFetch, onConfig, onRemove }: Props) {
  const t = useT();
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  const c = r.company;
  const note = (locale === "en" && c.noteEn) || c.note;
  const off = c.disabled;
  const kw = (c.keywords ?? []).length;
  return (
    <>
      <tr className={cn("border-t border-grid hover:bg-hover/60", off && "text-muted")}>
        <td className="w-8 pr-0 pl-6">
          <input
            type="checkbox"
            checked={on}
            onChange={(e) => onToggle(e.target.checked)}
            title={off ? t("sources.row.offTitle") : t("sources.row.onTitle")}
            aria-label={t("sources.row.toggle", { name: c.name })}
          />
        </td>
        <td className="w-full max-w-0 px-2 py-1.5">
          <div className="flex items-center gap-1.5">
            <span className="font-semibold">{c.name}</span>
            {c.userAdded && <Badge tone="outline">{t("sources.row.userAdded")}</Badge>}
            {c.custom && (
              <Badge tone="outline" title={t("sources.row.customTitle")}>
                {t("sources.row.custom")}
              </Badge>
            )}
            {(c.countries ?? []).length > 0 && (
              <Badge tone="outline" title={t("sources.row.countriesTitle")}>
                {(c.countries ?? []).map(countryLabel).join(", ")}
              </Badge>
            )}
            {kw > 0 && (
              <Badge tone="outline" title={(c.keywords ?? []).join(", ")}>
                {t("sources.row.keywords", { count: kw })}
              </Badge>
            )}
          </div>
          {note && (
            <div className="truncate text-[12px] text-subtle" title={note}>
              {note}
            </div>
          )}
        </td>
        <td className="px-2 py-1.5 text-muted">{c.custom ? t("sources.row.customType") : label(sourceLabels, c.ats)}</td>
        <td className="num px-2 py-1.5 text-right">{fmtNumber(r.jobCount)}</td>
        <td className="num px-2 py-1.5 text-right text-muted">{r.closedCount ? fmtNumber(r.closedCount) : ""}</td>
        <td className="px-2 py-1.5 text-muted" title={formatDateTime(r.lastFetchAt)}>
          {r.lastFetchAt ? relativeTime(r.lastFetchAt) : t("sources.row.never")}
          {r.lastDurationMs > 0 && <span className="ml-2 text-subtle">{formatDuration(r.lastDurationMs)}</span>}
        </td>
        <td className="max-w-[180px] min-w-[120px] px-2 py-1.5">
          {r.lastError ? (
            <button
              type="button"
              onClick={() => setOpen(!open)}
              className="flex max-w-full items-center gap-1 rounded-sm text-risk cursor-default"
              title={t("sources.row.errorTitle")}
            >
              {open ? <ChevronDown size={13} className="shrink-0" /> : <ChevronRight size={13} className="shrink-0" />}
              <AlertCircle size={13} className="shrink-0" />
              <span className="truncate">{r.lastError}</span>
            </button>
          ) : r.lastSuccessAt ? (
            <span className="flex items-center gap-1 text-ok">
              <CheckCircle2 size={13} /> {t("sources.row.working")}
            </span>
          ) : (
            <span className="text-subtle">{t("sources.row.waiting")}</span>
          )}
        </td>
        <td className="px-6 py-1.5 text-right whitespace-nowrap">
          <Button size="sm" variant="ghost" onClick={onConfig} title={t("sources.row.configTitle")}>
            <Settings2 size={12} />
            {t("sources.row.config")}
          </Button>{" "}
          {c.userAdded && (
            <>
              <Button size="sm" variant="danger" disabled={running} onClick={onRemove} title={t("sources.row.removeTitle")}>
                <Trash2 size={12} />
              </Button>{" "}
            </>
          )}
          <Button size="sm" variant="outline" disabled={running} onClick={onFetch}>
            <RefreshCw size={12} className={cn(fetching && "animate-spin")} />
            {t("sources.row.fetchNow")}
          </Button>
        </td>
      </tr>
      {open && r.lastError && (
        <tr className="bg-risk/5">
          <td />
          <td colSpan={7} className="px-2 pb-2 text-[12px]">
            <div className="selectable whitespace-pre-wrap text-risk">{r.lastError}</div>
            <dl className="mt-1 flex flex-wrap gap-x-6 text-[12px]">
              <div className="flex gap-1.5">
                <dt className="text-subtle">{t("sources.row.lastTry")}</dt>
                <dd className="text-muted">{formatDateTime(r.lastFetchAt)}</dd>
              </div>
              <div className="flex gap-1.5">
                <dt className="text-subtle">{t("sources.row.lastSuccess")}</dt>
                <dd className="text-muted">{r.lastSuccessAt ? formatDateTime(r.lastSuccessAt) : t("sources.row.none")}</dd>
              </div>
            </dl>
            <p className="mt-1 text-[12px] text-muted">{t("sources.row.errorHelp")}</p>
          </td>
        </tr>
      )}
    </>
  );
}
