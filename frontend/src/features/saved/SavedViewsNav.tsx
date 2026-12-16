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
      <div className="mt-0.5 flex flex-col gap-0.5 pl-3">
        {views.map((v) => (
          <div
            key={v.id}
            className={cn(
              "group flex h-6 items-center rounded-md pr-1 text-[12.5px]",
              activeId === v.id ? "bg-selected text-fg font-medium" : "text-muted hover:bg-hover hover:text-fg",
            )}
          >
            <button type="button" onClick={() => onOpen(v)} className="flex min-w-0 flex-1 items-center gap-1.5 pl-1.5 text-left cursor-default" title={v.name}>
              <Bookmark size={11} strokeWidth={1.8} className="shrink-0" />
              <span className="min-w-0 flex-1 truncate">{v.name}</span>
            </button>
            <span className="hidden shrink-0 items-center group-hover:flex">
              <button type="button" aria-label="Yeniden adlandır" className="cursor-default p-0.5 text-subtle hover:text-fg" onClick={() => setRenaming(v)}>
                <Pencil size={11} />
              </button>
              <button type="button" aria-label="Sil" className="cursor-default p-0.5 text-subtle hover:text-danger" onClick={() => setDeleting(v)}>
                <Trash2 size={11} />
              </button>
            </span>
            <span className="flex shrink-0 items-center gap-1 group-hover:hidden">
              {v.new > 0 && (
                <span className="rounded bg-accent px-1 text-[10.5px] leading-[15px] font-semibold text-accent-fg tabular-nums" title={`Son bakışından beri ${v.new} yeni ilan`}>
                  +{v.new}
                </span>
              )}
              <span className="text-[11px] text-subtle tabular-nums">{v.total}</span>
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
