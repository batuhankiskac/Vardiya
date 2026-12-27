import { useEffect, useRef, useState } from "react";
import { SourceService, model } from "../../lib/api";
import { errText } from "../../lib/errors";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { isCustomSource, label, queryLabels, sourceLabels } from "../../lib/labels";
import { useT } from "../../i18n";

interface Props {
  source: model.SourceStatus | null;
  onClose: () => void;
  onSaved: () => void;
}

const areaClass =
  "w-full rounded-sm border border-grid-strong/70 bg-field px-2 py-1.5 text-[13px] text-fg select-text focus:border-lacivert";

const toLines = (s: string) => s.split(/[\n,]/).map((l) => l.trim()).filter(Boolean);

/** Per-source keyword filter and sub-queries. */
export function SourceConfigDialog({ source, onClose, onSaved }: Props) {
  const t = useT();
  const [keywords, setKeywords] = useState("");
  const [queries, setQueries] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  // Typed but not saved, per source: Escape or a click beside the dialog keeps it, Cancel drops it.
  const drafts = useRef(new Map<string, { keywords: string; queries: string }>());
  const shown = useRef(source);
  shown.current = source;

  useEffect(() => {
    if (!source) return;
    const draft = drafts.current.get(source.company.slug);
    setKeywords(draft?.keywords ?? (source.company.keywords ?? []).join("\n"));
    setQueries(draft?.queries ?? (source.company.queries ?? []).join("\n"));
    setError("");
  }, [source]);

  if (!source) return null;
  const q = queryLabels[source.company.ats] ?? (isCustomSource(source.company.ats) ? queryLabels.custom : undefined);

  const slug = source.company.slug;
  const type = (k: string, qs: string) => {
    setKeywords(k);
    setQueries(qs);
    drafts.current.set(slug, { keywords: k, queries: qs });
  };
  const cancel = () => {
    drafts.current.delete(slug);
    onClose();
  };

  const save = () => {
    const sent = drafts.current.get(slug);
    setSaving(true);
    SourceService.SetSourceConfig(slug, toLines(keywords), q ? toLines(queries) : (source.company.queries ?? []))
      .then(() => {
        if (drafts.current.get(slug) === sent) drafts.current.delete(slug);
        onSaved();
        if (shown.current?.company.slug === slug) onClose();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setSaving(false));
  };

  return (
    <Dialog open title={t("sources.config.title", { name: source.company.name })} onClose={onClose} className="w-[560px]">
      <div className="space-y-3 text-[13px]">
        <p className="text-muted">
          {t("sources.config.intro", { source: label(sourceLabels, source.company.ats) })}
        </p>
        <div>
          <div className="mb-1 font-semibold">{t("sources.config.keywords")}</div>
          <textarea className={areaClass} aria-label={t("sources.config.keywords")} rows={6} value={keywords} onChange={(e) => type(e.target.value, queries)} placeholder={t("sources.config.keywordsPlaceholder")} />
          <div className="mt-1 text-[12px] text-subtle">{t("sources.config.keywordsHint")}</div>
        </div>
        {q && (
          <div>
            <div className="mb-1 font-semibold">{q.title}</div>
            <textarea className={areaClass} aria-label={q.title} rows={4} value={queries} onChange={(e) => type(keywords, e.target.value)} />
            <div className="mt-1 text-[12px] text-subtle">{t("sources.config.queriesHint", { hint: q.hint })}</div>
          </div>
        )}
        {error && <div className="text-danger">{error}</div>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={cancel}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" disabled={saving} onClick={save}>
            {t("common.save")}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
