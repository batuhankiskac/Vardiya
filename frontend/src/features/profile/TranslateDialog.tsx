import { useEffect, useState } from "react";
import { Languages, Loader2 } from "lucide-react";
import { ProfileService, type SaveResult, profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { useT } from "../../i18n";
import { errText } from "../../lib/errors";

interface Props {
  open: boolean;
  onClose: () => void;
  onApplied: (res: SaveResult) => void;
}

/**
 * "Etiketleri çevir": the quality model translates LABELS only (school, field,
 * role, project and skill names ...). The user reviews, edits and confirms; only
 * then the variants are written to profile.yaml (school_en, role_en ...). Facts
 * (bullets) are never translated here.
 */
export function TranslateDialog({ open, onClose, onApplied }: Props) {
  const t = useT();
  const [lang, setLang] = useState<"en" | "tr">("en");
  const [status, setStatus] = useState<{ missingEn: number; missingTr: number } | null>(null);
  const [props, setProps] = useState<profile.LabelProposal[] | null>(null);
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    // Closing by accident must not throw the proposals and edits away.
    setProps((cur) => (cur?.length ? cur : null));
    ProfileService.LabelStatus()
      .then(setStatus)
      .catch((e) => setError(errText(e)));
    // Cleared on close, not on open: a call that fails while the dialog is closed is told on return.
    return () => setError("");
  }, [open]);

  const propose = () => {
    setBusy(true);
    setError("");
    ProfileService.TranslateLabels(lang)
      .then((r) => {
        const list = r ?? [];
        setProps(list);
        setTexts(Object.fromEntries(list.map((p) => [p.key, p.text])));
        setPicked(new Set(list.map((p) => p.key)));
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const apply = () => {
    setBusy(true);
    setError("");
    const edits = (props ?? []).filter((p) => picked.has(p.key)).map((p) => ({ key: p.key, text: texts[p.key] ?? p.text, base: p.base, missing: true }));
    ProfileService.ApplyLabels(lang, edits)
      .then((res) => {
        if (!res.ok) {
          setError(res.error || t("profile.import.invalid"));
          return;
        }
        setProps(null);
        onApplied(res);
        onClose();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const missing = lang === "en" ? status?.missingEn : status?.missingTr;

  return (
    <Dialog open={open} onClose={onClose} title={t("profile.translate.title")} className="w-[720px]">
      <div className="space-y-3">
        <p className="text-[12px] text-muted">
          {t("profile.translate.intro")}
        </p>
        {!props ? (
          <div className="flex items-end gap-3">
            <label className="flex flex-col gap-1">
              <span className="text-[12px] text-muted">{t("profile.translate.target")}</span>
              <select className="h-8 rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] focus:border-lacivert" value={lang} disabled={busy} onChange={(e) => setLang(e.target.value as "en" | "tr")}>
                <option value="en">{t("profile.translate.optEn")}</option>
                <option value="tr">{t("profile.translate.optTr")}</option>
              </select>
            </label>
            <span className="pb-1.5 text-[12px] text-subtle">{missing == null ? "" : missing === 0 ? t("profile.translate.noneMissing") : t("profile.translate.missing", { count: missing })}</span>
            <span className="flex-1" />
            <Button variant="primary" disabled={busy || missing === 0} onClick={propose}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Languages size={13} />}
              {t("profile.translate.propose")}
            </Button>
          </div>
        ) : (
          <>
            <div className="scroll-thin max-h-[50vh] space-y-1.5 overflow-auto pr-1">
              {props.length === 0 && <p className="text-[13px] text-subtle">{t("profile.translate.nothing")}</p>}
              {props.map((p) => (
                <label key={p.key} className="flex items-center gap-2 rounded-sm border border-grid bg-paper px-2.5 py-1.5">
                  <input
                    type="checkbox"
                    checked={picked.has(p.key)}
                    onChange={(e) => {
                      const n = new Set(picked);
                      if (e.target.checked) n.add(p.key);
                      else n.delete(p.key);
                      setPicked(n);
                    }}
                  />
                  <span className="w-[84px] shrink-0 text-[12px] text-subtle">{p.kind}</span>
                  <span className="selectable min-w-0 flex-1 truncate text-[13px]" title={p.base}>
                    {p.base}
                  </span>
                  <span className="text-subtle">→</span>
                  <Input className="min-w-0 flex-1" value={texts[p.key] ?? ""} onChange={(e) => setTexts({ ...texts, [p.key]: e.target.value })} />
                </label>
              ))}
            </div>
            {error && <div className="selectable text-[13px] text-risk">{error}</div>}
            <div className="flex justify-between">
              <Button variant="ghost" onClick={() => setProps(null)}>
                {t("profile.import.back")}
              </Button>
              <Button variant="primary" disabled={busy || picked.size === 0} onClick={apply}>
                {busy && <Loader2 size={13} className="animate-spin" />}
               {t("profile.translate.confirm", { count: picked.size })}
              </Button>
            </div>
          </>
        )}
        {!props && error && <div className="selectable text-[13px] text-risk">{error}</div>}
      </div>
    </Dialog>
  );
}
