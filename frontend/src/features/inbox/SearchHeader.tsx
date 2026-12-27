import type { RefObject } from "react";
import { Bookmark, BookmarkCheck, Search } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Kbd } from "../../components/ui/kbd";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { useT } from "../../i18n";

interface Props {
  searchRef: RefObject<HTMLInputElement>;
  query: string;
  onSearch: (q: string) => void;
  viewDrifted: boolean;
  onUpdateView: () => void;
  onSaveView: () => void;
}

export function SearchHeader({ searchRef, query, onSearch, viewDrifted, onUpdateView, onSaveView }: Props) {
  const t = useT();
  return (
    <div className={cn("flex shrink-0 items-center gap-2 bg-paper px-3", headerClass)} style={dragStyle}>
      <div className="relative flex-1" style={noDragStyle}>
        <Search size={13} className="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 text-subtle" />
        <Input
          ref={searchRef}
          value={query}
          onChange={(e) => onSearch(e.target.value)}
          placeholder={t("inbox.page.searchPlaceholder")}
          className="pr-7 pl-7"
          spellCheck={false}
        />
        <span className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2">
          <Kbd>/</Kbd>
        </span>
      </div>
      <div className="flex shrink-0 items-center gap-1" style={noDragStyle}>
        {viewDrifted && (
          <Button size="sm" variant="outline" onClick={onUpdateView} title={t("inbox.page.updateViewTitle")}>
            <BookmarkCheck size={12} />
            {t("inbox.page.updateView")}
          </Button>
        )}
        <Button size="icon" variant="ghost" className="h-7 w-7" onClick={onSaveView} title={t("inbox.page.saveViewTitle")} aria-label={t("inbox.page.saveViewAria")}>
          <Bookmark size={14} />
        </Button>
      </div>
    </div>
  );
}
