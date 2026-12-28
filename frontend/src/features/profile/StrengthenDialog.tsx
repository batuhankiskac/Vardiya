import { useEffect, useMemo, useRef, useState } from "react";
import { Loader2, Wand2 } from "lucide-react";
import { ApplyService, ProfileService, type SaveResult, profile } from "../../lib/api";
import type { StrengthenProposal } from "../../../bindings/github.com/batuhankiskac/vardiya/services";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { useLocale, useT, whenLocaleSaved } from "../../i18n";
import { errText } from "../../lib/errors";
import { Flags } from "../applications/shared";
import { TextArea } from "./fields";

interface Props {
  open: boolean;
  /** The variant this dialog belongs to is the one in use; the others cannot be asked for. */
  active: boolean;
  onClose: () => void;
  onApplied: (res: SaveResult) => void;
  onOpenSettings: () => void;
}

type Step = "pick" | "ask" | "review";

/**
 * "Maddeleri güçlendir": short bullets get targeted questions; the improved
 * bullet is written ONLY from the typed answers (and the old text), checked by
 * the fabrication validator, and added as a NEW fact with the answers kept as
 * its evidence. The old bullet stays.
 */
export function StrengthenDialog({ open, active, onClose, onApplied, onOpenSettings }: Props) {
  const t = useT();
  const locale = useLocale();
  const [step, setStep] = useState<Step>("pick");
  const [weak, setWeak] = useState<profile.WeakBullet[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [questions, setQuestions] = useState<profile.BulletQuestions[]>([]);
  const [answers, setAnswers] = useState<Record<string, string[]>>({});
  const [proposals, setProposals] = useState<StrengthenProposal[]>([]);
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [accepted, setAccepted] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [noProvider, setNoProvider] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (step === "pick") setError("");
    ApplyService.Status()
      .then((s) => setNoProvider(!s.hasProvider))
      .catch(() => {});
    whenLocaleSaved() // the reasons are written by Go in the stored language
      .then(() => ProfileService.WeakBullets())
      .then((w) => {
        // Closing by accident must not throw the answers away: go on where it was
        // left, without the bullets that were deleted or rewritten meanwhile.
        const text = new Map((w ?? []).map((b) => [b.id, b.text]));
        const kept = questions.filter((q) => text.has(q.id) && text.get(q.id) === byId.get(q.id)?.text);
        const ids = new Set(kept.map((q) => q.id));
        const props = proposals.filter((p) => ids.has(p.bulletId));
        setWeak(w ?? []);
        setPicked((cur) => new Set([...cur].filter((id) => text.has(id))));
        setQuestions(kept);
        setProposals(props);
        setStep((cur) => (cur === "ask" && kept.length === 0 ? "pick" : cur === "review" && props.length === 0 ? (kept.length ? "ask" : "pick") : cur));
      })
      .catch((e) => setError(errText(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, locale]);

  const byId = useMemo(() => new Map(weak.map((w) => [w.id, w])), [weak]);

  /** The texts of the bullets as they are now: the user may have rewritten one while an answer was written. */
  const inUse = useRef(active);
  inUse.current = active;
  const current = async () => {
    const w = inUse.current ? ((await ProfileService.WeakBullets()) ?? []) : null;
    // Those of another variant say nothing about this one: checked when the dialog is opened.
    if (!w || !inUse.current) return new Map(weak.map((b) => [b.id, b.text]));
    setWeak(w);
    return new Map(w.map((b) => [b.id, b.text]));
  };

  const ask = () => {
    setBusy(true);
    setError("");
    ProfileService.StrengthenQuestions([...picked])
      .then(async (q) => {
        const texts = await current();
        const list = (q ?? []).filter((b) => texts.get(b.id) === byId.get(b.id)?.text);
        if (list.length === 0) return;
        // After "back" the same question keeps its answer.
        const before = new Map(questions.flatMap((b) => (b.questions ?? []).map((q, i) => [`${b.id}\n${q}`, answers[b.id]?.[i] ?? ""] as const)));
        setQuestions(list);
        setAnswers(Object.fromEntries(list.map((b) => [b.id, (b.questions ?? []).map((q) => before.get(`${b.id}\n${q}`) ?? "")])));
        setStep("ask");
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const answersOf = (id: string) => JSON.stringify([questions.find((b) => b.id === id)?.questions, answers[id]]);
  const askedWith = useRef(new Map<string, string>()); // bullet -> the answers its suggestion was written from

  const propose = () => {
    // A wording the user edited stays while its answers do.
    const edited = proposals.filter((p) => texts[p.bulletId] !== p.text && askedWith.current.get(p.bulletId) === answersOf(p.bulletId));
    if (edited.length > 0 && questions.every((b) => askedWith.current.get(b.id) === answersOf(b.id))) {
      setError("");
      setStep("review");
      return;
    }
    const sent = new Map(questions.map((b) => [b.id, answersOf(b.id)]));
    setBusy(true);
    setError("");
    const payload = questions.map((b) => ({
      id: b.id,
      answers: (b.questions ?? []).map((q, i) => ({ question: q, answer: answers[b.id]?.[i] ?? "" })),
    })) as profile.BulletAnswers[];
    ProfileService.StrengthenPropose(payload)
      .then(async (r) => {
        const kept = new Map(edited.map((p) => [p.bulletId, p]));
        const written = [...(r ?? []).filter((p) => !kept.has(p.bulletId)), ...edited];
        const now = await current();
        const list = written.filter((p) => now.get(p.bulletId) === p.old);
        if (written.length > 0 && list.length === 0) {
          setQuestions([]);
          setProposals([]);
          setStep("pick");
          return;
        }
        askedWith.current = sent;
        setProposals(list);
        setTexts(Object.fromEntries(list.map((p) => [p.bulletId, kept.has(p.bulletId) ? texts[p.bulletId] : p.text])));
        setAccepted(new Set(list.filter((p) => (kept.has(p.bulletId) ? accepted.has(p.bulletId) : !(p.flags ?? []).some((f) => f.severity === "error"))).map((p) => p.bulletId)));
        setStep("review");
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const save = () => {
    setBusy(true);
    setError("");
    const list = proposals.filter((p) => accepted.has(p.bulletId)).map((p) => ({ ...p, text: texts[p.bulletId] ?? p.text })) as profile.Strengthened[];
    ProfileService.StrengthenApply(list)
      .then((res) => {
        if (!res.ok) {
          setError(res.error || t("profile.import.invalid"));
          return;
        }
        onApplied(res);
        setStep("pick");
        setPicked(new Set());
        onClose();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const answered = Object.values(answers).some((a) => a.some((s) => s.trim() !== ""));

  const providerHint = (
    <p className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
      {t("profile.strengthen.noProvider")}{" "}
      <button
        type="button"
        className="cursor-default rounded-sm font-semibold text-lacivert underline"
        onClick={() => {
          onClose();
          onOpenSettings();
        }}
      >
        {t("profile.strengthen.openSettings")}
      </button>
    </p>
  );

  return (
    <Dialog open={open} onClose={onClose} title={t("profile.strengthen.title")} className="w-[780px]">
      {step === "pick" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            {t("profile.strengthen.intro")}
          </p>
          {noProvider && providerHint}
          <div className="scroll-thin max-h-[48vh] space-y-1.5 overflow-auto pr-1">
            {weak.length === 0 && <p className="text-[13px] text-subtle">{t("profile.strengthen.noneWeak")}</p>}
            {weak.map((w) => (
              <label key={w.id} className="flex cursor-default items-start gap-2 rounded-sm border border-grid bg-paper px-2.5 py-2">
                <input
                  type="checkbox"
                  className="mt-0.5"
                  checked={picked.has(w.id)}
                  onChange={(e) => {
                    const n = new Set(picked);
                    if (e.target.checked) n.add(w.id);
                    else n.delete(w.id);
                    setPicked(n);
                  }}
                />
                <span className="min-w-0 flex-1 text-[13px]">
                  <span className="flex items-center gap-1.5">
                    <span className="text-[12px] font-semibold text-muted">{w.item}</span>
                    <Badge tone="outline">{w.why}</Badge>
                  </span>
                  <span className="selectable block">{w.text}</span>
                </span>
              </label>
            ))}
          </div>
          {error && <div className="selectable text-[13px] text-risk">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button variant="primary" disabled={busy || noProvider || picked.size === 0} onClick={ask}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Wand2 size={13} />}
              {t("profile.strengthen.toQuestions", { count: picked.size })}
            </Button>
          </div>
        </div>
      )}

      {step === "ask" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">{t("profile.strengthen.askHint")}</p>
          {noProvider && providerHint}
          <div className="scroll-thin max-h-[54vh] space-y-4 overflow-auto pr-1">
            {questions.map((b) => (
              <section key={b.id} className="rounded-sm border border-grid bg-paper p-2.5">
                <div className="mb-1.5 text-[12px] font-semibold text-muted">{byId.get(b.id)?.item}</div>
                <p className="selectable mb-2 text-[13px] font-semibold">{byId.get(b.id)?.text}</p>
                <div className="space-y-2">
                  {(b.questions ?? []).map((q, i) => (
                    <label key={i} className="block">
                      <span className="selectable text-[12px] text-muted">{q}</span>
                      <TextArea
                        rows={1}
                        value={answers[b.id]?.[i] ?? ""}
                        onChange={(e) => setAnswers({ ...answers, [b.id]: (answers[b.id] ?? []).map((v, k) => (k === i ? e.target.value : v)) })}
                      />
                    </label>
                  ))}
                </div>
              </section>
            ))}
          </div>
          {error && <div className="selectable text-[13px] text-risk">{error}</div>}
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep("pick")}>
              {t("profile.import.back")}
            </Button>
            <Button variant="primary" disabled={busy || noProvider || !answered} onClick={propose}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Wand2 size={13} />}
              {t("profile.strengthen.write")}
            </Button>
          </div>
        </div>
      )}

      {step === "review" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">{t("profile.strengthen.reviewHint")}</p>
          <div className="scroll-thin max-h-[54vh] space-y-3 overflow-auto pr-1">
            {proposals.length === 0 && <p className="text-[13px] text-subtle">{t("profile.strengthen.noProposals")}</p>}
            {proposals.map((p) => (
              <div key={p.bulletId} className="rounded-sm border border-grid bg-paper p-2.5">
                <label className="mb-1.5 flex items-center gap-2 text-[12px] font-semibold text-muted">
                  <input
                    type="checkbox"
                    checked={accepted.has(p.bulletId)}
                    onChange={(e) => {
                      const n = new Set(accepted);
                      if (e.target.checked) n.add(p.bulletId);
                      else n.delete(p.bulletId);
                      setAccepted(n);
                    }}
                  />
                  {p.item}
                </label>
                <p className="selectable mb-1 text-[13px] text-risk line-through">{p.old}</p>
                <TextArea rows={2} aria-label={p.item} value={texts[p.bulletId] ?? ""} onChange={(e) => setTexts({ ...texts, [p.bulletId]: e.target.value })} />
                {(p.tech ?? []).length > 0 && (
                  <div className="mt-1 flex flex-wrap gap-1">
                    {(p.tech ?? []).map((x) => (
                      <Badge key={x} tone="outline">
                        {x}
                      </Badge>
                    ))}
                  </div>
                )}
                <Flags flags={p.flags} />
                <p className="selectable mt-1 text-[12px] text-subtle">{t("profile.strengthen.evidence", { text: p.evidence })}</p>
              </div>
            ))}
          </div>
          {error && <div className="selectable text-[13px] text-risk">{error}</div>}
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep("ask")}>
              {t("profile.import.back")}
            </Button>
            <Button variant="primary" disabled={busy || accepted.size === 0} onClick={save}>
              {busy && <Loader2 size={13} className="animate-spin" />}
              {t("profile.strengthen.addNew", { count: accepted.size })}
            </Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}
