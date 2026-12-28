import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { Check, FileUp, Loader2 } from "lucide-react";
import { ProfileService, SettingsService, profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { ImportReview } from "../profile/ImportDialog";
import { MIN_CV_CHARS } from "../../lib/cvImport";
import { TextArea } from "../profile/fields";
import { t, tRich, useT } from "../../i18n";
import { ProviderSetup } from "./ProviderSetup";
import type { BeforeNext } from "./shared";

/** Reads a File as a data: URL (base64); Go strips the prefix. */
function readAsDataURL(f: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result ?? ""));
    r.onerror = () => reject(r.error ?? new Error(t("onboarding.cv.fileReadError")));
    r.readAsDataURL(f);
  });
}

const CV_ACCEPT = ".pdf,.docx,.txt,.md,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document,text/plain";
const MAX_CV_BYTES = 15 * 1024 * 1024;

export interface FoundCv {
  proposal: profile.ImportProposal;
  fileName: string;
}

/**
 * "CV'ni bırak": drop or pick a PDF/DOCX/TXT (paste stays as fallback), the
 * quality provider proposes profile facts with verbatim quotes, and one click
 * accepts them. Without a provider the step first offers a compact setup.
 */
export function CvStep({ draft, read: readText, found, setBeforeNext, onProviderChanged, onProfileSaved, onAccepted, onBusy }: { /** Pasted text, kept while the user goes back a step. */ draft: MutableRefObject<string>; /** The text the model has read; it is not read twice. */ read: MutableRefObject<string>; /** What the model read from the CV, kept the same way: it was paid for. */ found: MutableRefObject<FoundCv | null>; setBeforeNext: (f: BeforeNext | null) => void; onProviderChanged: () => void; onProfileSaved: () => void; onAccepted: () => void; onBusy: (busy: boolean) => void }) {
  const t = useT();
  const [routed, setRouted] = useState<string | null>(null); // provider name, "" = none, null = loading
  const [showSetup, setShowSetup] = useState(false);
  const [exists, setExists] = useState(false);
  const [phase, setPhase] = useState<"idle" | "reading" | "analysing" | "review">(found.current ? "review" : "idle");
  const [fileName, setFileName] = useState(found.current?.fileName ?? "");
  const [text, setText] = useState(draft.current);
  useEffect(() => void (draft.current = text), [draft, text]);
  const [showPaste, setShowPaste] = useState(!!draft.current);
  const [warning, setWarning] = useState("");
  const [error, setError] = useState("");
  const [prop, setProp] = useState<profile.ImportProposal | null>(found.current?.proposal ?? null);
  useEffect(() => void (found.current = prop && { proposal: prop, fileName }), [found, prop, fileName]);
  const [over, setOver] = useState(false);
  const [msg, setMsg] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const runReq = useLatestRequest(); // ignores results of an analysis the user abandoned

  const refresh = useCallback(() => {
    SettingsService.Snapshot()
      .then((s) => {
        const id = s.quality?.providerId || s.bulk?.providerId;
        setRouted((s.providers ?? []).find((p) => p.id === id)?.name ?? (id ? id : ""));
      })
      .catch(() => setRouted(""));
    ProfileService.Get()
      .then((d) => setExists(d.exists && !!d.profile && ((d.profile.experience ?? []).length > 0 || (d.profile.education ?? []).length > 0)))
      .catch(() => {});
  }, []);
  useEffect(refresh, [refresh]);

  const hasRoute = !!routed;

  const analyse = async (cv: string) => {
    const isLatest = runReq.begin();
    setPhase("analysing");
    setError("");
    try {
      const p = await ProfileService.ImportCV(cv);
      if (!isLatest()) return;
      readText.current = cv;
      setProp(p);
      setPhase("review");
    } catch (e) {
      if (!isLatest()) return;
      setError(errText(e));
      setPhase("idle");
      setShowPaste(true);
    }
  };

  const takeFile = async (f: File) => {
    setError("");
    setWarning("");
    setMsg("");
    if (f.size > MAX_CV_BYTES) {
      setError(t("onboarding.cv.tooBig", { mb: MAX_CV_BYTES / 1024 / 1024 }));
      return;
    }
    setFileName(f.name);
    setPhase("reading");
    try {
      const res = await ProfileService.CVTextFromFile(f.name, await readAsDataURL(f));
      setText(res.text);
      if (res.warning || res.text.trim().length < MIN_CV_CHARS) {
        setWarning(res.warning || t("onboarding.cv.tooLittleText"));
        setShowPaste(true);
        setPhase("idle");
        return;
      }
      await analyse(res.text);
    } catch (e) {
      setError(errText(e));
      setShowPaste(true);
      setPhase("idle");
    }
  };

  const onDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setOver(false);
    if (!hasRoute || phase === "reading" || phase === "analysing") return;
    const f = e.dataTransfer.files?.[0];
    if (f) takeFile(f);
  };

  const loadExample = async () => {
    setMsg("");
    try {
      // The example is saved over the profile, so it is only for people who have none.
      if ((await ProfileService.Get()).exists) {
        setMsg(t("onboarding.cv.profileExists"));
        return;
      }
      const ex = await ProfileService.Example();
      const res = await ProfileService.Save(ex.profile!);
      setMsg(res.ok ? t("onboarding.cv.exampleSaved") : res.error || t("onboarding.saveFailed"));
      if (res.ok) onProfileSaved();
    } catch (e) {
      setMsg(errText(e));
    } finally {
      refresh();
    }
  };

  const busy = phase === "reading" || phase === "analysing";
  useEffect(() => {
    onBusy(busy);
    return () => onBusy(false);
  }, [busy, onBusy]);

  // "Continue" stores a provider that was typed or tried, and reads a pasted CV first;
  // "Skip this step" goes past both.
  const unsavedProvider = useRef<(() => Promise<boolean>) | null>(null);
  useEffect(() => {
    if (phase !== "idle") return;
    const read = text.trim().length >= MIN_CV_CHARS && text !== readText.current;
    setBeforeNext(async () => {
      const store = unsavedProvider.current;
      if (store && !(await store())) return false;
      if (!read || !(hasRoute || store)) return true;
      void analyse(text);
      return false;
    });
    return () => setBeforeNext(null);
  });

  if (phase === "review" && prop) {
    return (
      <div>
        <h2 className="text-[18px] font-bold">{t("onboarding.cv.reviewTitle")}</h2>
        <p className="mt-1 mb-3 text-[13px] text-muted">
          {fileName ? `${t("onboarding.cv.fileRead", { name: fileName })} ` : ""}
          {t("onboarding.cv.reviewHint")}
        </p>
        <ImportReview
          proposal={prop}
          setApply={setBeforeNext}
          listClassName="space-y-4 pr-1"
          backLabel={t("onboarding.cv.pickAnother")}
          applyLabel={(n) => t("onboarding.cv.accept", { n })}
          onBack={() => {
            setProp(null);
            setPhase("idle");
          }}
          onApplied={() => {
            found.current = null;
            onAccepted();
          }}
        />
      </div>
    );
  }

  return (
    <div>
      <h2 className="text-[18px] font-bold">{t("onboarding.cv.title")}</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">
        {t("onboarding.cv.lead")}
      </p>

      {routed === "" || showSetup ? (
        <section className="mb-4">
          {routed === "" && (
            <p className="mb-2 max-w-[72ch] text-[13px] leading-relaxed">
              {t("onboarding.cv.needAi")}
            </p>
          )}
          <ProviderSetup
            unsaved={unsavedProvider}
            onChanged={(ok) => {
              onProviderChanged();
              setShowSetup(!ok);
              refresh();
            }}
          />
        </section>
      ) : (
        routed && (
          <div className="mb-3 flex items-center gap-2 text-[13px]">
            <Check size={13} className="text-ok" />
            <span>{tRich("onboarding.cv.aiIs", { name: <span className="font-semibold">{routed}</span> })}</span>
            <button type="button" className="cursor-default text-lacivert hover:underline" onClick={() => setShowSetup(true)}>
              {t("onboarding.cv.change")}
            </button>
          </div>
        )
      )}

      {exists && (
        <div className="mb-3 flex items-center gap-1.5 border-l-2 border-ok bg-ok/10 px-3 py-2 text-[13px] text-ok">
          <Check size={13} /> {t("onboarding.cv.profileExists")}
        </div>
      )}

      <div
        role="button"
        tabIndex={hasRoute && !busy ? 0 : -1}
        aria-disabled={!hasRoute || busy}
        onClick={() => hasRoute && !busy && input.current?.click()}
        onKeyDown={(e) => {
          if ((e.key === "Enter" || e.key === " ") && hasRoute && !busy) {
            e.preventDefault();
            input.current?.click();
          }
        }}
        onDragOver={(e) => {
          e.preventDefault();
          if (hasRoute && !busy) setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={onDrop}
        className={cn(
          "flex min-h-[148px] cursor-default flex-col items-center justify-center gap-1.5 border border-dashed px-6 py-6 text-center",
          over ? "border-lacivert bg-accent-soft" : "border-grid-strong bg-paper",
          !hasRoute && "opacity-60",
        )}
        style={{ borderRadius: 2 }}
      >
        {busy ? (
          <>
            <Loader2 size={18} className="animate-spin text-lacivert" />
            <div className="text-[13px] font-semibold">{phase === "reading" ? t("onboarding.cv.reading", { name: fileName }) : t("onboarding.cv.analysing")}</div>
            {phase === "analysing" && <div className="text-[12px] text-muted">{t("onboarding.cv.analysingHint")}</div>}
          </>
        ) : (
          <>
            <FileUp size={20} className="text-lacivert" />
            <div className="text-[15px] font-semibold">{t("onboarding.cv.drop")}</div>
            <div className="text-[12px] text-muted">{t("onboarding.cv.dropHint")}</div>
            {!hasRoute && routed !== null && <div className="mt-1 text-[12px] text-subtle">{t("onboarding.cv.connectFirst")}</div>}
          </>
        )}
      </div>
      <input
        ref={input}
        type="file"
        accept={CV_ACCEPT}
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f) takeFile(f);
        }}
      />
      {busy && phase === "analysing" && (
        <div className="mt-2 flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              runReq.invalidate();
              setPhase("idle");
            }}
          >
            {t("common.cancel")}
          </Button>
        </div>
      )}
      {warning && <div className="mt-2 text-[13px] text-warning">{warning}</div>}
      {error && <div className="selectable mt-2 text-[13px] text-risk">{error}</div>}

      <div className="mt-4 border-t border-grid pt-3">
        {!showPaste ? (
          <button type="button" className="cursor-default text-[13px] text-lacivert hover:underline" onClick={() => setShowPaste(true)}>
            {t("onboarding.cv.noFile")}
          </button>
        ) : (
          <div className="space-y-2">
            <div className="text-[13px] font-semibold">{t("onboarding.cv.paste")}</div>
            <TextArea rows={8} value={text} onChange={(e) => setText(e.target.value)} placeholder={t("onboarding.cv.pastePlaceholder")} spellCheck={false} />
            <Button variant="outline" disabled={!hasRoute || busy || text.trim().length < MIN_CV_CHARS} onClick={() => analyse(text)}>
              {t("onboarding.cv.analyse")}
            </Button>
          </div>
        )}
      </div>

      <p className="mt-4 text-[12px] text-subtle">
        {tRich("onboarding.cv.tryExample", {
          link: (
            <button type="button" className="cursor-default text-lacivert hover:underline" onClick={loadExample}>
              {t("onboarding.cv.exampleLink")}
            </button>
          ),
        })}
      </p>
      {msg && <div className="mt-2 text-[13px] text-muted">{msg}</div>}
    </div>
  );
}
