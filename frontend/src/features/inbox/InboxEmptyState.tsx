import { Loader2, Inbox as InboxIcon, SearchX } from "lucide-react";
import { SourceService } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { EmptyState } from "../../components/EmptyState";
import { emitCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { useT } from "../../i18n";

interface Props {
  fetching: boolean;
  /** "Fits me" hides everything although the pool has jobs. */
  hiddenByFit: boolean;
  /** No filter is applied and there is no job at all. */
  poolEmpty: boolean;
  onShowAll: () => void;
  onClearFilters: () => void;
}

/** Why the list is empty and what to do about it. */
export function InboxEmptyState({ fetching, hiddenByFit, poolEmpty, onShowAll, onClearFilters }: Props) {
  const t = useT();
  return (
    fetching ? (
      <EmptyState icon={<Loader2 size={20} className="animate-spin" />} title={t("inbox.page.fetchingTitle")} hint={t("inbox.page.fetchingHint")} />
    ) : hiddenByFit ? (
      <EmptyState icon={<SearchX size={22} />} title={t("inbox.page.noMatchTitle")} hint={t("inbox.page.noMatchHint")}>
        <Button variant="outline" onClick={onShowAll}>
          {t("inbox.page.all")}
        </Button>
      </EmptyState>
    ) : poolEmpty ? (
      <EmptyState icon={<InboxIcon size={22} />} title={t("inbox.page.emptyTitle")} hint={t("inbox.page.emptyHint")}>
        <Button variant="primary" onClick={() => SourceService.FetchAll().catch((e) => toast(errText(e), "error"))}>
          {t("inbox.page.fetchAll")}
        </Button>
        <Button variant="outline" onClick={() => emitCommand("add-url")}>
          {t("inbox.extract.addUrl")}
        </Button>
      </EmptyState>
    ) : (
      <EmptyState icon={<SearchX size={22} />} title={t("inbox.page.noMatchTitle")} hint={t("inbox.page.noMatchHint")}>
        <Button variant="outline" onClick={onClearFilters}>
          {t("inbox.page.clearFilters")}
        </Button>
      </EmptyState>
    )
  );
}
