import { useEffect, useMemo, useState } from "react";
import { Loader2, Sparkles } from "lucide-react";
import { ProfileService, type SaveResult, profile } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { fmtNumber, tDynamic, useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { MIN_CV_CHARS } from "../../lib/cvImport";
import { TextArea } from "./fields";

const sectionOrder = ["basics", "education", "experience", "bullet", "projects", "skills", "languages", "certifications", "licences"];

interface Props {
  open: boolean;
  onClose: () => void;
  onApplied: (res: SaveResult) => void;
}

/**
 * "CV metninden içe aktar": paste text, the quality model proposes facts with
 * verbatim source quotes (unverified ones are dropped in Go), the user
 * reviews them and accepts per item. Nothing is saved before "Uygula".
 */
export function ImportDialog({ open, onClose, onApplied }: Props) {
  const t = useT();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [prop, setProp] = useState<profile.ImportProposal | null>(null);

  const analyse = () => {
    setBusy(true);
    setError("");
    ProfileService.ImportCV(text)
      .then(setProp)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <Dialog open={open} onClose={onClose} title={t("profile.import.title")} className="w-[780px]">
      {!prop ? (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            {t("profile.import.intro")}
          </p>
          <TextArea rows={14} value={text} onChange={(e) => setText(e.target.value)} placeholder={t("profile.import.placeholder")} spellCheck={false} />
          {error && <div className="text-[13px] text-risk selectable">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button variant="primary" disabled={busy || text.trim().length < MIN_CV_CHARS} onClick={analyse}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
              {t("profile.import.analyse")}
            </Button>
          </div>
        </div>
      ) : (
        <ImportReview
          proposal={prop}
          onBack={() => setProp(null)}
          onApplied={(res) => {
            onApplied(res);
            setProp(null);
            setText("");
            onClose();
          }}
        />
      )}
    </Dialog>
  );
}

interface ReviewProps {
  proposal: profile.ImportProposal;
  onBack: () => void;
  onApplied: (res: SaveResult) => void;
  backLabel?: string;
  applyLabel?: (n: number) => string;
  /** Hands the apply action to the parent (the wizard's own Continue button). */
  setApply?: (f: (() => Promise<boolean>) | null) => void;
  /** Max height of the scrolling list; the onboarding page has more room than the dialog. */
  listClassName?: string;
}

/** What was ticked in a proposal (at first all but what is there already and what would
 * replace a value of the user): it outlives the dialog, as the proposal does. */
const picks = new WeakMap<profile.ImportProposal, Set<string>>();

/**
 * Review of a CV import proposal: grouped changes, "zaten var" ones
 * unticked, and one button that applies the ticked ones and saves the
 * profile. Shared by ImportDialog and the onboarding "CV'n" step.
 */
export function ImportReview({ proposal, onBack, onApplied, backLabel, applyLabel, listClassName, setApply }: ReviewProps) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const changes = proposal.changes ?? [];
  const [picked, setPicked] = useState<Set<string>>(() => picks.get(proposal) ?? new Set(changes.filter((c) => !c.duplicate && !c.old).map((c) => c.key)));

  const grouped = useMemo(() => {
    const by = new Map<string, profile.ImportChange[]>();
    for (const c of changes) by.set(c.section, [...(by.get(c.section) ?? []), c]);
    // Known sections in order, then any section the UI has no label for yet (never hide a proposal).
    const order = [...sectionOrder.filter((s) => by.has(s)), ...[...by.keys()].filter((s) => !sectionOrder.includes(s))];
    return order.map((s) => [s, by.get(s)!] as const);
  }, [changes]);

  /** Resolves to true when nothing is left to apply. */
  const apply = (): Promise<boolean> => {
    if (busy) return Promise.resolve(false);
    if (picked.size === 0) return Promise.resolve(true);
    setBusy(true);
    setError("");
    return ProfileService.ApplyImport(changes.filter((c) => picked.has(c.key)))
      .then((res) => {
        if (!res.ok) {
          setError(res.error || t("profile.import.invalid"));
          return false;
        }
        onApplied(res);
        return true;
      })
      .catch((e) => {
        setError(errText(e));
        return false;
      })
      .finally(() => setBusy(false));
  };
  useEffect(() => {
    setApply?.(apply);
    return () => setApply?.(null);
  });

  return (
    <div className="space-y-3">
      <div className="text-[12px] text-muted">
        {t("profile.import.summary", { count: changes.length })}
        {proposal.dropped > 0 && ` ${t("profile.import.dropped", { count: proposal.dropped })}`} {t("profile.import.pickHint")}
      </div>
      {proposal.readChars > 0 && (
        <div className="rounded-sm bg-warning/10 px-2.5 py-2 text-[13px] text-warning">
          {t("profile.import.cut", { n: fmtNumber(proposal.readChars) })}
        </div>
      )}
      <div className={listClassName ?? "scroll-thin max-h-[52vh] space-y-4 overflow-auto pr-1"}>
        {grouped.map(([section, list]) => (
          <section key={section}>
            <h3 className="mb-1 text-[13px] font-bold">{tDynamic(`profile.import.sections.${section}`, undefined, section)}</h3>
            <div className="space-y-1.5">
              {list.map((c) => (
                <label key={c.key} className="flex cursor-default items-start gap-2 rounded-sm border border-grid bg-paper px-2.5 py-2">
                  <input
                    type="checkbox"
                    className="mt-0.5"
                    checked={picked.has(c.key)}
                    onChange={(e) => {
                      const n = new Set(picked);
                      if (e.target.checked) n.add(c.key);
                      else n.delete(c.key);
                      setPicked(n);
                      picks.set(proposal, n);
                    }}
                  />
                  <span className="min-w-0 flex-1 text-[13px]">
                    <span className="flex flex-wrap items-center gap-1.5">
                      <span className="font-semibold">{c.title}</span>
                      {c.op === "update" && <Badge tone="warning">{t("profile.import.changing")}</Badge>}
                      {c.op === "fill" && <Badge tone="success">{t("profile.import.new")}</Badge>}
                      {c.duplicate && <Badge tone="outline">{t("profile.import.exists")}</Badge>}
                    </span>
                    {c.old && <span className="block text-danger line-through">{c.old}</span>}
                    {(c.lines ?? []).map((l, i) => (
                      <span key={i} className="selectable block text-muted">
                        {l}
                      </span>
                    ))}
                    {c.quote && c.section !== "basics" && !(c.section === "bullet" && (c.lines ?? []).includes(`• ${c.quote}`)) && (
                      <span className="selectable mt-0.5 block text-[12px] text-subtle">
                        {t("profile.import.inCv")} <q>{c.quote}</q>
                      </span>
                    )}
                  </span>
                </label>
              ))}
            </div>
          </section>
        ))}
        {changes.length === 0 && <p className="text-[13px] text-subtle">{t("profile.import.nothing")}</p>}
      </div>
      {error && <div className="text-[13px] text-risk selectable">{error}</div>}
      <div className="flex justify-between">
        <Button variant="ghost" onClick={onBack}>
          {backLabel ?? t("profile.import.back")}
        </Button>
        <Button variant="primary" disabled={busy || picked.size === 0} onClick={apply}>
          {busy && <Loader2 size={13} className="animate-spin" />}
          {applyLabel ? applyLabel(picked.size) : t("profile.import.applyPicked", { count: picked.size })}
        </Button>
      </div>
    </div>
  );
}
