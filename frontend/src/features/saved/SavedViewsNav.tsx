import { useState } from "react";
import { Bookmark, Pencil, Trash2 } from "lucide-react";
import { SavedSearchService, model } from "../../lib/api";
import { cn } from "../../lib/cn";
import { emitCommand } from "../../lib/commands";
import { DeleteViewDialog, NameDialog } from "./ViewDialogs";

interface Props {
  views: model.SavedSearch[];
  activeId: number | null;
  onOpen: (v: model.SavedSearch) => void;
  onDeleted: (id: number) => void;
}

/** Saved inbox views, nested under "Gelen Kutusu" in the left nav. */
export function SavedViewsNav({ views, activeId, onOpen, onDeleted }: Props) {
  const [renaming, setRenaming] = useState<model.SavedSearch | null>(null);
  const [deleting, setDeleting] = useState<model.SavedSearch | null>(null);
  if (views.length === 0) return null;

  return (
    <>
      <div className="flex flex-col pb-1">
        {views.map((v) => (
          <div
            key={v.id}
            className={cn(
              "group relative flex h-7 items-center pr-3 pl-7 text-[13px]",
              activeId === v.id ? "font-semibold text-lacivert" : "text-muted hover:bg-hover hover:text-ink",
            )}
          >
            {activeId === v.id && <span aria-hidden className="absolute inset-y-1 left-0 w-[3px] bg-hivis" />}
            <button type="button" onClick={() => onOpen(v)} className="flex min-w-0 flex-1 items-center gap-1.5 text-left cursor-default" title={v.name}>
              <Bookmark size={11} strokeWidth={1.8} className="shrink-0" />
              <span className="min-w-0 flex-1 truncate">{v.name}</span>
            </button>
            <span className="hidden shrink-0 items-center group-focus-within:flex group-hover:flex">
              <button type="button" aria-label="Yeniden adlandır" className="cursor-default rounded-sm p-0.5 text-subtle hover:text-ink" onClick={() => setRenaming(v)}>
                <Pencil size={11} />
              </button>
              <button type="button" aria-label="Sil" className="cursor-default rounded-sm p-0.5 text-subtle hover:text-risk" onClick={() => setDeleting(v)}>
                <Trash2 size={11} />
              </button>
            </span>
            <span className="flex shrink-0 items-center gap-1.5 group-focus-within:hidden group-hover:hidden">
              {v.new > 0 && (
                <span className="rounded-xs bg-hivis px-1 text-[11px] leading-[15px] font-semibold text-hivis-ink" title={`Son bakışından beri ${v.new} yeni ilan`}>
                  +{v.new}
                </span>
              )}
              <span className="text-[12px] text-subtle tabular-nums">{v.total}</span>
            </span>
          </div>
        ))}
      </div>
      <NameDialog
        open={renaming !== null}
        title="Görünümü yeniden adlandır"
        initial={renaming?.name ?? ""}
        submitLabel="Kaydet"
        onClose={() => setRenaming(null)}
        onSubmit={async (name) => {
          if (!renaming) return;
          await SavedSearchService.Rename(renaming.id, name);
          emitCommand("saved-searches-changed");
        }}
      />
      <DeleteViewDialog
        view={deleting}
        onClose={() => setDeleting(null)}
        onDeleted={(id) => {
          onDeleted(id);
          emitCommand("saved-searches-changed");
        }}
      />
    </>
  );
}
