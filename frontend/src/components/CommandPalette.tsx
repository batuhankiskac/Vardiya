import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Briefcase, Command, CornerDownLeft, Search } from "lucide-react";
import { JobService, model } from "../lib/api";
import { fuzzyScore } from "../lib/fuzzy";
import { cn } from "../lib/cn";
import { defaultFilter } from "../features/saved/viewFilter";
import { Kbd } from "./ui/kbd";

export interface PaletteItem {
  id: string;
  group: string;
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

const groupOrder = ["Ekranlar", "Eylemler", "Görünümler", "İlanlar"];

/**
 * Cmd/Ctrl+K palette: fuzzy search over screens, actions and saved views, plus
 * a live job search (title/company) once two characters are typed.
 */
export function CommandPalette({ open, onClose, items, onOpenJob }: Props) {
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);
  const [jobs, setJobs] = useState<model.JobSummary[]>([]);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const seq = useRef(0);

  useEffect(() => {
    if (open) {
      setQuery("");
      setCursor(0);
      setJobs([]);
      // Focus after the overlay mounts.
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }, [open]);

  // Debounced job search through the same FTS query as the inbox.
  useEffect(() => {
    const q = query.trim();
    if (!open || q.length < 2) {
      setJobs([]);
      return;
    }
    const my = ++seq.current;
    const t = setTimeout(() => {
      JobService.ListJobs({ ...defaultFilter(), query: q, states: [], hideClosed: false }, { offset: 0, limit: 8 })
        .then((r) => my === seq.current && setJobs(r.items ?? []))
        .catch(() => my === seq.current && setJobs([]));
    }, 140);
    return () => clearTimeout(t);
  }, [query, open]);

  const results = useMemo(() => {
    const q = query.trim();
    const scored = items
      .map((it) => ({ it, s: fuzzyScore(q, `${it.label} ${it.keywords ?? ""}`) }))
      .filter((x): x is { it: PaletteItem; s: number } => x.s !== null);
    if (q) scored.sort((a, b) => b.s - a.s);
    const list: PaletteItem[] = scored.map((x) => x.it);
    for (const j of jobs) {
      list.push({
        id: `job:${j.id}`,
        group: "İlanlar",
        label: j.title,
        hint: [j.company, j.city].filter(Boolean).join(" · "),
        icon: <Briefcase size={14} />,
        run: () => onOpenJob(j),
      });
    }
    // Group in a fixed order while keeping the in-group ranking.
    return groupOrder.flatMap((g) => list.filter((x) => x.group === g));
  }, [items, query, jobs, onOpenJob]);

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
      setCursor((c) => Math.min(results.length - 1, c + 1));
    } else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) {
      e.preventDefault();
      setCursor((c) => Math.max(0, c - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      runAt(cursor);
    }
  };

  let lastGroup = "";
  return (
    <div className="fixed inset-0 z-[65] flex items-start justify-center bg-black/40 pt-[12vh]" onMouseDown={onClose}>
      <div
        role="dialog"
        aria-label="Komut paleti"
        className="w-[560px] max-w-[92vw] overflow-hidden rounded-xl border border-border bg-elevated shadow-2xl"
        onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={onKeyDown}
      >
        <div className="flex h-11 items-center gap-2 border-b border-border px-3">
          <Search size={15} className="shrink-0 text-subtle" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Komut, ekran veya ilan ara…"
            spellCheck={false}
            className="h-full flex-1 bg-transparent text-[14px] text-fg outline-none placeholder:text-subtle select-text"
          />
          <Kbd>Esc</Kbd>
        </div>
        <div ref={listRef} className="max-h-[52vh] overflow-y-auto py-1 scroll-thin">
          {results.length === 0 && <div className="px-4 py-6 text-center text-[12.5px] text-subtle">Eşleşen sonuç yok</div>}
          {results.map((it, i) => {
            const header = it.group !== lastGroup ? it.group : null;
            lastGroup = it.group;
            return (
              <div key={it.id}>
                {header && <div className="px-3 pt-2 pb-1 text-[10.5px] font-semibold tracking-wide text-subtle uppercase">{header}</div>}
                <button
                  type="button"
                  data-index={i}
                  onMouseMove={() => setCursor(i)}
                  onClick={() => runAt(i)}
                  className={cn("flex h-8 w-full items-center gap-2.5 px-3 text-left text-[13px] cursor-default", i === cursor ? "bg-selected" : "hover:bg-hover")}
                >
                  <span className="shrink-0 text-muted">{it.icon}</span>
                  <span className="min-w-0 flex-1 truncate">{it.label}</span>
                  {it.hint && <span className="max-w-[200px] shrink-0 truncate text-[11.5px] text-subtle">{it.hint}</span>}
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
        <div className="flex h-8 items-center justify-between border-t border-border px-3 text-[11px] text-subtle">
          <span className="flex items-center gap-1">
            <Command size={11} /> Vardiya
          </span>
          <span className="flex items-center gap-1">
            <CornerDownLeft size={11} /> çalıştır · ↑↓ gez
          </span>
        </div>
      </div>
    </div>
  );
}
