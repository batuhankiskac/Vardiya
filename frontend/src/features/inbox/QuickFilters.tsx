import { model } from "../../lib/api";
import { cn } from "../../lib/cn";
import { useT } from "../../i18n";

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: string }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "h-6 cursor-default rounded-sm border px-2 text-[12px] font-semibold transition-colors duration-100",
        on ? "border-lacivert bg-accent-soft text-lacivert" : "border-grid-strong/70 text-ink hover:bg-hover",
      )}
    >
      {children}
    </button>
  );
}

interface Props {
  filter: model.JobFilter;
  fit: boolean;
  /** A jump to one job is shown: neither scope is pressed. */
  jumpedAway: boolean;
  onFitMode: (on: boolean) => void;
  levelChips: { value: string; label: string }[];
  placeChips: { value: string; label: string }[];
  onToggle: (key: "levels" | "places", value: string) => void;
}

/** The "Fits me / All" switch with the level and place chips. */
export function QuickFilters({ filter, fit, jumpedAway, onFitMode, levelChips, placeChips, onToggle }: Props) {
  const t = useT();
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1.5 bg-paper px-3 pb-1.5">
      <div role="group" aria-label={t("inbox.page.scopeAria")} className="flex shrink-0 overflow-hidden rounded-sm border border-grid-strong/70">
        {[
          { on: true, label: t("inbox.page.fit"), title: t("inbox.page.fitTitle") },
          { on: false, label: t("inbox.page.all"), title: t("inbox.page.allTitle") },
        ].map((o) => (
          <button
            key={o.label}
            type="button"
            aria-pressed={!jumpedAway && fit === o.on}
            title={o.title}
            onClick={() => (jumpedAway || fit !== o.on) && onFitMode(o.on)}
            className={cn("h-6 cursor-default px-2.5 text-[12px] font-semibold", !jumpedAway && fit === o.on ? "bg-lacivert text-accent-fg" : "text-muted hover:bg-hover hover:text-ink")}
          >
            {o.label}
          </button>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-1" role="group" aria-label={t("inbox.page.levelAria")}>
        {levelChips.map((c) => (
          <Chip key={c.value} on={(filter.levels ?? []).includes(c.value)} onClick={() => onToggle("levels", c.value)}>
            {c.label}
          </Chip>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-1" role="group" aria-label={t("inbox.page.placeAria")}>
        {placeChips.map((c) => (
          <Chip key={c.value} on={(filter.places ?? []).includes(c.value)} onClick={() => onToggle("places", c.value)}>
            {c.label}
          </Chip>
        ))}
      </div>
    </div>
  );
}
