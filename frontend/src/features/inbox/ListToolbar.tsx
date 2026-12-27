import { Loader2, SlidersHorizontal } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Select } from "../../components/ui/select";
import { fmtNumber, tRich, useT } from "../../i18n";

interface Props {
  filtersOpen: boolean;
  onToggleFilters: () => void;
  noFilters: boolean;
  loading: boolean;
  total: number;
  sort: string;
  onSort: (sort: string) => void;
}

/** Filter column toggle, result count and sort order. */
export function ListToolbar({ filtersOpen, onToggleFilters, noFilters, loading, total, sort, onSort }: Props) {
  const t = useT();
  return (
    <div className="flex h-9 shrink-0 items-center gap-2 bg-paper px-3 text-[12px] text-muted">
      <Button size="sm" variant="ghost" active={filtersOpen} onClick={onToggleFilters} aria-pressed={filtersOpen} title={filtersOpen ? t("inbox.page.filtersHide") : t("inbox.page.filtersShow")}>
        <SlidersHorizontal size={12} />
        {t("inbox.page.filters")}
        {!noFilters && <span aria-label={t("inbox.page.filtersActive")} className="h-1.5 w-1.5 rounded-full bg-lacivert" />}
      </Button>
      <span className="flex flex-1 items-center gap-1.5">
        {loading && <Loader2 size={12} className="animate-spin" />}
        {tRich("inbox.page.count", { count: <span className="font-semibold text-ink">{fmtNumber(total)}</span> }, total)}
      </span>
      <Select
        aria-label={t("common.sortBy")}
        className="w-[150px]"
        value={sort || "newest"}
        onValueChange={onSort}
        options={[
          { value: "newest", label: t("inbox.page.sortNewest") },
          { value: "first_seen", label: t("inbox.page.sortFirstSeen") },
          { value: "match", label: t("inbox.page.sortMatch") },
        ]}
      />
    </div>
  );
}
