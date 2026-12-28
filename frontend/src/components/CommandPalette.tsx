import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Briefcase, Command, CornerDownLeft, Search } from "lucide-react";
import { JobService, model } from "../lib/api";
import { fuzzyScore } from "../lib/fuzzy";
import { cn } from "../lib/cn";
import { useModalFocus } from "../lib/modalFocus";
import { useLatestRequest } from "../lib/useLatestRequest";
import { defaultFilter } from "../features/saved/viewFilter";
import { Kbd } from "./ui/kbd";
import { useT } from "../i18n";

/** Fixed palette groups; the header text comes from components.palette.group.<id>. */
export type PaletteGroup = "screens" | "actions" | "views" | "jobs";

export interface PaletteItem {
  id: string;
  group: PaletteGroup;
  label: string;
  /** Extra words that make the item findable but are not shown. */
  keywords?: string;
  hint?: string;
  shortcut?: string[];
  icon: ReactNode;
  run: () => void;
}

interface Props {
  open: boolean;
  onClose: () => void;
  /** Screens, actions and saved views; filtered here. */
  items: PaletteItem[];
  onOpenJob: (job: model.JobSummary) => void;
}

const groupOrder: PaletteGroup[] = ["screens", "actions", "views", "jobs"];

/**
 * Cmd/Ctrl+K palette: fuzzy search over screens, actions and saved views, plus
 * a live job search (title/company) once two characters are typed.
 */
export function CommandPalette({ open, onClose, items, onOpenJob }: Props) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);
  const [found, setFound] = useState<{ q: string; items: model.JobSummary[] }>({ q: "", items: [] });
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const { begin } = useLatestRequest();
  const panel = useRef<HTMLDivElement>(null);
  useModalFocus(panel, open);

  useEffect(() => {
    if (open) {
      setQuery("");
      setCursor(0);
      setFound({ q: "", items: [] });
      // Focus after the overlay mounts.
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }, [open]);

  // Debounced job search through the same FTS query as the inbox.
  useEffect(() => {
    const q = query.trim();
    const isLatest = begin();
    if (!open || q.length < 2) return;
    const t = setTimeout(() => {
      JobService.ListJobs({ ...defaultFilter(), query: q, states: [], hideClosed: false, hideStale: false }, { offset: 0, limit: 8 })
        .then((r) => isLatest() && setFound({ q, items: r.items ?? [] }))
        .catch(() => isLatest() && setFound({ q, items: [] }));
    }, 140);
    return () => clearTimeout(t);
  }, [query, open, begin]);

  const results = useMemo(() => {
    const q = query.trim();
    const scored = items
      .map((it) => ({ it, s: fuzzyScore(q, `${it.label} ${it.keywords ?? ""}`) }))
      .filter((x): x is { it: PaletteItem; s: number } => x.s !== null);
    if (q) scored.sort((a, b) => b.s - a.s);
    const list: PaletteItem[] = scored.map((x) => x.it);
    // Hits of an earlier query must not be offered (Enter would open one).
    for (const j of q.length >= 2 && found.q === q ? found.items : []) {
      list.push({
        id: `job:${j.id}`,
        group: "jobs",
        label: j.title,
        hint: [j.company, j.city].filter(Boolean).join(", "),
        icon: <Briefcase size={14} />,
        run: () => onOpenJob(j),
      });
    }
    // Group in a fixed order while keeping the in-group ranking.
    return groupOrder.flatMap((g) => list.filter((x) => x.group === g));
  }, [items, query, found, onOpenJob]);

  useEffect(() => setCursor(0), [query]);
  useEffect(() => {
    listRef.current?.querySelector<HTMLElement>(`[data-index="${cursor}"]`)?.scrollIntoView({ block: "nearest" });
  }, [cursor]);

  if (!open) return null;

  const runAt = (i: number) => {
    const it = results[i];
    if (!it) return;
    onClose();
    it.run();
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
    } else if (e.key === "ArrowDown" || (e.ctrlKey && e.key === "n")) {
      e.preventDefault();
      // No results yet (jobs are still being searched): stay on the first row.
      setCursor((c) => Math.max(0, Math.min(results.length - 1, c + 1)));
    } else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) {
      e.preventDefault();
      setCursor((c) => Math.max(0, c - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      runAt(cursor);
    }
  };

  let lastGroup: PaletteGroup | "" = "";
  return (
    <div className="anim-fade fixed inset-0 z-[65] flex items-start justify-center bg-[var(--scrim)] pt-[12vh]" onMouseDown={onClose}>
      <div
        ref={panel}
        tabIndex={-1}
        role="dialog"
        aria-label={t("components.palette.title")}
        className="anim-pop w-[560px] max-w-[92vw] overflow-hidden rounded-lg border border-grid bg-sheet shadow-pop focus-visible:outline-none"
        onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={onKeyDown}
      >
        <div className="flex h-12 items-center gap-2 border-b border-grid px-3">
          <Search size={15} className="shrink-0 text-subtle" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("components.palette.placeholder")}
            role="combobox"
            aria-label={t("components.palette.title")}
            aria-expanded={results.length > 0}
            aria-controls="palette-results"
            aria-activedescendant={results[cursor] ? `palette-option-${cursor}` : undefined}
            spellCheck={false}
            className="h-full flex-1 bg-transparent text-[15px] text-ink outline-none placeholder:text-subtle select-text focus-visible:shadow-none focus-visible:outline-none"
          />
          <Kbd>Esc</Kbd>
        </div>
        <div ref={listRef} id="palette-results" role="listbox" aria-label={t("components.palette.title")} className="max-h-[52vh] overflow-y-auto py-1 scroll-thin">
          {results.length === 0 && <div className="px-4 py-6 text-[13px] text-muted">{t("components.palette.empty")}</div>}
          {results.map((it, i) => {
            const header = it.group !== lastGroup ? it.group : null;
            lastGroup = it.group;
            return (
              <div key={it.id} role="presentation">
                {header && <div className="px-3 pt-3 pb-1 text-[12px] font-semibold text-subtle">{t(`components.palette.group.${header}`)}</div>}
                <button
                  type="button"
                  id={`palette-option-${i}`}
                  role="option"
                  aria-selected={i === cursor}
                  data-index={i}
                  onMouseMove={() => setCursor(i)}
                  onFocus={() => setCursor(i)}
                  onClick={() => runAt(i)}
                  className={cn("relative flex h-8 w-full items-center gap-2.5 px-3 text-left text-[13px] cursor-default", i === cursor ? "bg-selected" : "hover:bg-hover")}
                >
                  {i === cursor && <span aria-hidden className="absolute inset-y-1 left-0 w-[3px] bg-hivis" />}
                  <span className="shrink-0 text-muted">{it.icon}</span>
                  <span className="min-w-0 flex-1 truncate">{it.label}</span>
                  {it.hint && <span className="max-w-[200px] shrink-0 truncate text-[12px] text-muted">{it.hint}</span>}
                  {it.shortcut && (
                    <span className="flex shrink-0 items-center gap-1">
                      {it.shortcut.map((k) => (
                        <Kbd key={k}>{k}</Kbd>
                      ))}
                    </span>
                  )}
                </button>
              </div>
            );
          })}
        </div>
        <div className="flex h-8 items-center justify-between border-t border-grid bg-paper px-3 text-[12px] text-subtle">
          <span className="flex items-center gap-1">
            <Command size={11} /> Vardiya
          </span>
          <span className="flex items-center gap-1">
            <span className="flex items-center gap-3">
              <span className="flex items-center gap-1">
                <CornerDownLeft size={11} /> {t("components.palette.run")}
              </span>
              <span>↑↓ {t("components.palette.navigate")}</span>
            </span>
          </span>
        </div>
      </div>
    </div>
  );
}
