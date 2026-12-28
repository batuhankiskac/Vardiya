import { useCallback, useEffect, useState, type MutableRefObject } from "react";
import { ArrowDown, ArrowUp, Loader2, Plus, RotateCcw, Trash2, Undo2 } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { ScrollArea } from "../../components/ui/scroll-area";
import { keepFocus, TextArea } from "../profile/fields";
import { wordDiff } from "../../lib/diff";
import { useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { useSwitches } from "../../lib/useQueue";
import { useDebouncedSave } from "../../lib/useDebouncedSave";
import { ConfirmButton, Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  /** The server returned a fresh view after a save (flags updated). */
  onView: (v: apply.View) => void;
  onRegenerate: () => void;
  busy: boolean;
  /** Changes when the screen is opened again. */
  visit: number;
  /** See LetterTab. */
  pending: MutableRefObject<Map<string, () => Promise<unknown>>>;
}

type Draft = Array<{ factId: string; text: string }>;

const toDraft = (v: apply.View): Draft => (v.bulletViews ?? []).map((b) => ({ factId: b.factId, text: b.text }));

function Diff({ master, text }: { master: string; text: string }) {
  const parts = wordDiff(master, text);
  return (
    <p className="selectable text-[12px] leading-relaxed">
      {parts.map((p, i) => (
        <span key={i} className={cn(p.kind === "add" && "rounded-xs bg-ok/15 text-ok", p.kind === "del" && "text-danger line-through", "mr-1")}>
          {p.text}
        </span>
      ))}
    </p>
  );
}

export function CvTab({ jobId, view, onView, onRegenerate, busy, visit, pending }: Props) {
  const t = useT();
  const [draft, setDraft] = useState<Draft>(() => toDraft(view));
  const [images, setImages] = useState<string[]>([]);
  const [pages, setPages] = useState(0);
  const [warning, setWarning] = useState("");
  const [previewErr, setPreviewErr] = useState("");
  const [rendering, setRendering] = useState(false);
  const [adding, setAdding] = useState("");
  const previewReq = useLatestRequest();

  const refreshPreview = useCallback(() => {
    const isLatest = previewReq.begin();
    setRendering(true);
    ApplyService.Preview(jobId)
      .then((r) => {
        if (!isLatest()) return;
        setImages(r.images ?? []);
        setPages(r.pages);
        setWarning(r.warning);
        setPreviewErr("");
      })
      .catch((e) => isLatest() && setPreviewErr(errText(e)))
      .finally(() => isLatest() && setRendering(false));
  }, [jobId, previewReq]);

  // Save edits (debounced), then re-render the preview from the saved state.
  const { saving, error, setError, dirty } = useDebouncedSave<apply.View, Draft>({
    value: draft,
    snapshot: JSON.stringify(draft),
    save: (d) => ApplyService.SaveCV(jobId, d as apply.BulletEdit[]),
    delay: 700,
    slot: "cv",
    pending,
    onSaved: (v) => {
      onView(v);
      refreshPreview();
    },
    deps: [jobId, refreshPreview],
  });

  // First render of the preview (the parent remounts this tab, via key, after a regeneration),
  // and again on the way back from the profile or the settings.
  useEffect(() => {
    const timer = setTimeout(refreshPreview, 150);
    return () => clearTimeout(timer);
  }, [refreshPreview, visit]);

  const bvById = new Map((view.bulletViews ?? []).map((b) => [b.factId, b]));
  const setText = (i: number, text: string) => setDraft((d) => d.map((b, k) => (k === i ? { ...b, text } : b)));
  const move = (i: number, dir: -1 | 1) =>
    setDraft((d) => {
      const j = i + dir;
      if (j < 0 || j >= d.length) return d;
      const n = [...d];
      [n[i], n[j]] = [n[j], n[i]];
      return n;
    });
  const remove = (i: number) => setDraft((d) => d.filter((_, k) => k !== i));
  const addable = (view.addable ?? []).filter((a) => !draft.some((d) => d.factId === a.factId));
  const items = useSwitches((id, on) =>
    ApplyService.SetItem(jobId, id, on).then((v) => {
      if (v) onView(v);
      refreshPreview();
    }),
  );
  const setItem = (id: string, on: boolean) =>
    items.change(id, on).catch((err) => setError(errText(err)));
  const anyEdited = !!view.selection?.edited || (view.bulletViews ?? []).some((b) => b.edited) || dirty;

  return (
    <div className="flex min-h-0 min-w-0 flex-1 gap-0">
      <ScrollArea className="min-w-0 flex-1 border-r border-border">
        <div className="space-y-3 px-5 py-4">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-[18px] font-bold">{t("applications.cv.title")}</h2>
            {saving && <Loader2 size={12} className="animate-spin text-subtle" />}
            <span className="flex-1" />
            <ConfirmButton
              needsConfirm={anyEdited}
              disabled={busy}
              warn={t("applications.shared.editsLost")}
              title={t("applications.cv.regenTitle")}
              onConfirm={onRegenerate}
            >
              <RotateCcw size={12} />
              {t("applications.cv.regen")}
            </ConfirmButton>
          </div>
          {view.selection?.rationale && <p className="selectable text-[12px] text-muted">{view.selection.rationale}</p>}
          {(view.emphasized ?? []).length > 0 && (
            <div className="flex flex-wrap items-center gap-1">
              <span className="text-[12px] text-subtle">{t("applications.cv.emphasized")}</span>
              {(view.emphasized ?? []).map((s) => (
                <Badge key={s} tone="accent">
                  {s}
                </Badge>
              ))}
            </div>
          )}
          {(view.selection?.dropped ?? []).length > 0 && (
            <p className="text-[12px] text-warning">{t("applications.cv.dropped", { count: (view.selection.dropped ?? []).length, ids: (view.selection.dropped ?? []).join(", ") })}</p>
          )}
          {error && <p className="selectable text-[13px] text-risk">{error}</p>}

          <div data-entries className="space-y-3">
            {draft.map((d, i) => {
              const bv = bvById.get(d.factId);
              const prev = draft[i - 1] ? bvById.get(draft[i - 1].factId) : undefined;
              const master = bv?.master ?? "";
              const changed = master !== "" && d.text !== master;
              const flags = bv?.flags ?? [];
              const err = flags.some((f) => f.severity === "error");
              return (
                <div key={d.factId}>
                  {bv && bv.item !== prev?.item && <div className="mt-2 mb-1 text-[12px] font-semibold text-muted">{bv.item}</div>}
                  <div className={cn("rounded-sm border bg-paper p-2.5", err ? "border-danger/60" : flags.length ? "border-warning/50" : "border-border")}>
                    <div className="mb-1 flex flex-wrap items-center gap-1.5">
                      <code className="rounded-xs bg-hover px-1 text-[12px] text-muted">{d.factId}</code>
                      {bv?.generated && !bv.edited && <Badge tone="outline">{t("applications.cv.rewritten")}</Badge>}
                      {bv?.edited && <Badge tone="neutral">{t("applications.shared.edited")}</Badge>}
                      {!changed && !bv?.generated && <Badge tone="outline">{t("applications.cv.master")}</Badge>}
                      <span className="flex-1" />
                      {changed && (
                        <Button size="sm" variant="ghost" title={t("applications.cv.revertTitle")} onClick={() => setText(i, master)}>
                          <Undo2 size={12} />
                          {t("applications.cv.revert")}
                        </Button>
                      )}
                      <span data-toolbar className="flex items-center gap-1.5" onClickCapture={(e) => keepFocus(e.currentTarget)}>
                        <Button size="icon" variant="ghost" className="h-6 w-6" title={t("applications.cv.up")} disabled={i === 0} onClick={() => move(i, -1)}>
                          <ArrowUp size={12} />
                        </Button>
                        <Button size="icon" variant="ghost" className="h-6 w-6" title={t("applications.cv.down")} disabled={i === draft.length - 1} onClick={() => move(i, 1)}>
                          <ArrowDown size={12} />
                        </Button>
                        <Button size="icon" variant="ghost" className="h-6 w-6" title={t("applications.cv.remove")} onClick={() => remove(i)}>
                          <Trash2 size={12} />
                        </Button>
                      </span>
                    </div>
                    <TextArea
                      rows={2}
                      aria-label={`${bv?.item ?? ""} ${d.factId}`.trim()}
                      value={d.text}
                      onChange={(e) => setText(i, e.target.value)}
                      // An empty text is stored as the profile's: show what the CV says.
                      onBlur={() => !d.text.trim() && master && setText(i, master)}
                    />
                    <Flags flags={flags} />
                    {changed && (
                      <details className="mt-1.5">
                        <summary className="cursor-default text-[12px] text-muted hover:text-fg">{t("applications.cv.diff")}</summary>
                        <div className="mt-1 space-y-1 border-l-2 border-grid py-1 pl-2">
                          <Diff master={master} text={d.text} />
                          <p className="selectable text-[12px] text-subtle">{t("applications.cv.masterText", { text: master })}</p>
                        </div>
                      </details>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
          {draft.length === 0 && <p className="text-[13px] text-subtle">{t("applications.cv.empty")}</p>}

          {(view.items ?? []).length > 0 && (
            <fieldset className="space-y-1 pt-1">
              <legend className="mb-1 text-[12px] font-semibold text-muted">{t("applications.cv.items")}</legend>
              {(view.items ?? []).map((it) => (
                <Checkbox key={it.id} checked={items.want[it.id] ?? it.on} disabled={busy} onChange={(on) => setItem(it.id, on)} label={it.name} />
              ))}
            </fieldset>
          )}

          {addable.length > 0 && (
            <div className="flex items-center gap-2 pt-1">
              <select
                aria-label={t("applications.cv.addFromProfile")}
                className="h-7 min-w-0 flex-1 rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] focus:border-lacivert"
                value={adding}
                onChange={(e) => setAdding(e.target.value)}
              >
                <option value="">{t("applications.cv.addFromProfile")}</option>
                {addable.map((a) => (
                  <option key={a.factId} value={a.factId}>
                    {a.item}: {a.text.slice(0, 80)}
                  </option>
                ))}
              </select>
              <Button
                size="sm"
                variant="outline"
                disabled={!adding}
                onClick={() => {
                  const a = addable.find((x) => x.factId === adding);
                  if (a) setDraft((d) => [...d, { factId: a.factId, text: a.text }]);
                  setAdding("");
                }}
              >
                <Plus size={12} />
                {t("common.add")}
              </Button>
            </div>
          )}
        </div>
      </ScrollArea>

      <ScrollArea className="w-[44%] max-w-[560px] shrink-0 bg-paper">
        <div className="space-y-2 p-4">
          <div className="flex items-center gap-2 text-[12px] text-subtle">
            <span>{t("applications.cv.preview")}</span>
            <select
              className="h-6 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[12px] text-ink focus:border-lacivert"
              value={view.template || "classic"}
              title={t("applications.cv.templateTitle")}
              onChange={(e) =>
                ApplyService.SetTemplate(jobId, e.target.value)
                  .then((v) => {
                    if (v) onView(v);
                    refreshPreview();
                  })
                  .catch((err) => setError(errText(err)))
              }
            >
              <option value="classic">{t("applications.cv.classic")}</option>
              <option value="modern">{t("applications.cv.modern")}</option>
            </select>
            {rendering && <Loader2 size={12} className="animate-spin" />}
            {pages > 1 && <Badge tone="danger">{t("applications.cv.pages", { count: pages })}</Badge>}
          </div>
          {warning && <p className="text-[12px] text-warning">{warning}</p>}
          {previewErr && <p className="selectable text-[13px] text-risk">{previewErr}</p>}
          {images.map((src, i) => (
            <img key={i} src={src} alt={t("applications.cv.pageAlt", { n: i + 1 })} className="w-full rounded-xs border border-grid bg-white" draggable={false} />
          ))}
        </div>
      </ScrollArea>
    </div>
  );
}
