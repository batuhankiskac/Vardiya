import { useCallback, useEffect, useRef, useState } from "react";
import { Check, FileUp, Loader2, X } from "lucide-react";
import {
  AppService,
  MatchService,
  OnboardingService,
  ProfileService,
  SettingsService,
  model,
  profile,
  type FirstJobsStatus,
  type ProviderView,
  type SettingsSnapshot,
} from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { RolePicker } from "../../components/RolePicker";
import { careerStageHints, careerStageLabels, seniorityLabels, seniorityOrder, typeLabels } from "../../lib/labels";
import { defaultSeniority, type Stage } from "../../lib/stage";
import { dragStyle, isMac } from "../../lib/platform";
import { useModalFocus } from "../../lib/modalFocus";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { useMatchProgress } from "../../lib/useMatchProgress";
import { ProviderForm } from "../settings/ProviderForm";
import { ImportReview } from "../profile/ImportDialog";
import { MIN_CV_CHARS } from "../../lib/cvImport";
import { Field, TagsInput, TextArea } from "../profile/fields";
import { fmtNumber, t, tRich, useT, type MessageKey } from "../../i18n";

const steps: MessageKey[] = ["onboarding.steps.welcome", "onboarding.steps.cv", "onboarding.steps.prefs", "onboarding.steps.firstJobs"];
const typeOrder = ["internship", "new_grad", "full_time", "part_time", "contract"];
const stageOrder: Stage[] = ["student", "new_grad", "experienced", "career_change"];
/** Jobs the first run sends to the provider (services.DefaultFirstJobsTopN). */
const FIRST_TOP_N = 10;

const emptySnap: SettingsSnapshot = {
  providers: [],
  presets: [],
  clis: [],
  bulk: { providerId: "", model: "" },
  quality: { providerId: "", model: "" },
  subscriptionNotice: "",
};

interface Props {
  open: boolean;
  fetch: model.FetchProgress;
  /**
   * Called when the wizard closes; changed = profile or providers were
   * touched, landToday = the user finished the "first jobs" step and should
   * see Bugün.
   */
  onClose: (changed: boolean, landToday?: boolean) => void;
}

/** What the preferences step edits; the home country is part of the basics. */
type PrefsDraft = Partial<profile.Preferences> & { country?: string };

/** A step can veto/await "Devam" (e.g. save its form first); false keeps the step. */
type BeforeNext = () => Promise<boolean>;

/**
 * First-run wizard, built for the "first 5 minutes": drop a CV, accept the
 * proposed profile, check the prefilled preferences, and the last step
 * fetches and scores the first ~10 jobs. Every step can be skipped, the whole
 * wizard can be dismissed at any time, and closing it (finished or skipped) is
 * persisted so it does not return; Settings can reopen it.
 */
export function Onboarding({ open, fetch, onClose }: Props) {
  const t = useT();
  const [step, setStep] = useState(0);
  const [changed, setChanged] = useState(false);
  // The profile was saved in this wizard session: the last step then starts
  // the first-jobs run by itself (once).
  const [autoStart, setAutoStart] = useState(false);
  const [firstActive, setFirstActive] = useState(false);
  const beforeNext = useRef<BeforeNext | null>(null);
  const [advancing, setAdvancing] = useState(false);
  // Continue during the reading of the CV would leave the step without its result ("Skip" does).
  const [readingCv, setReadingCv] = useState(false);
  // Preferences picked but not saved yet: going back a step keeps them.
  const prefsDraft = useRef<PrefsDraft>({});
  const panel = useRef<HTMLDivElement>(null);
  useModalFocus(panel, open);

  useEffect(() => {
    if (open) {
      setStep(0);
      setChanged(false);
      setAutoStart(false);
      prefsDraft.current = {};
    }
  }, [open]);

  const finish = useCallback(
    (landToday = false) => {
      AppService.SetOnboardingDone(true).catch(() => {});
      onClose(changed, landToday);
    },
    [onClose, changed],
  );

  const goStep = (n: number) => {
    beforeNext.current = null;
    setStep(n);
  };
  const profileSaved = () => {
    setChanged(true);
    setAutoStart(true);
  };

  if (!open) return null;
  const last = step === steps.length - 1;
  const next = async () => {
    if (last) return finish(true);
    if (beforeNext.current) {
      setAdvancing(true);
      const ok = await beforeNext.current().finally(() => setAdvancing(false));
      if (!ok) return;
    }
    goStep(step + 1);
  };

  return (
    <div ref={panel} tabIndex={-1} className="anim-fade fixed inset-0 z-40 flex flex-col bg-sheet focus-visible:shadow-none focus-visible:outline-none">
      <div className={cn("flex shrink-0 items-center justify-between px-5", isMac ? "h-12 pt-3" : "h-10")} style={dragStyle}>
        <div className="text-[15px] font-[750] tracking-tight">{t("onboarding.title")}</div>
        <button
          type="button"
          onClick={() => finish(last)}
          className="flex cursor-default items-center gap-1 rounded-sm text-[13px] text-muted hover:text-ink"
          style={{ "--wails-draggable": "no-drag" } as React.CSSProperties}
        >
          <X size={13} /> {t("onboarding.closeWizard")}
        </button>
      </div>
      <div className="mx-auto flex w-full max-w-[680px] min-h-0 flex-1 flex-col px-6 pb-6">
        <ol className="mb-6 flex items-center gap-1">
          {steps.map((s, i) => (
            <li key={s} className="flex flex-1 flex-col gap-1">
              <div className={cn("h-1", i <= step ? "bg-lacivert" : "bg-grid")} />
              <span aria-current={i === step ? "step" : undefined} className={cn("text-[12px]", i === step ? "font-semibold text-ink" : "text-muted")}>
                {t(s)}
              </span>
            </li>
          ))}
        </ol>
        <div className="min-h-0 flex-1 overflow-y-auto pr-1 scroll-thin">
          {step === 0 && <Welcome />}
          {step === 1 && (
            <CvStep
              onProviderChanged={() => setChanged(true)}
              onProfileSaved={profileSaved}
              onBusy={setReadingCv}
              setBeforeNext={(f) => (beforeNext.current = f)}
              onAccepted={() => {
                profileSaved();
                goStep(2);
              }}
            />
          )}
          {step === 2 && <PrefsStep draft={prefsDraft} setBeforeNext={(f) => (beforeNext.current = f)} onSaved={profileSaved} />}
          {step === 3 && <FirstJobsStep fetch={fetch} autoStart={autoStart} onStarted={() => setAutoStart(false)} onActive={setFirstActive} />}
        </div>
        <div className="mt-4 flex shrink-0 items-center justify-between border-t border-grid pt-3">
          <Button variant="ghost" disabled={step === 0} onClick={() => goStep(step - 1)}>
            {t("onboarding.back")}
          </Button>
          <div className="flex items-center gap-2">
            {!last && step > 0 && (
              <Button variant="ghost" onClick={() => goStep(step + 1)}>
                {t("onboarding.skipStep")}
              </Button>
            )}
            <Button variant="primary" disabled={advancing || readingCv} onClick={next}>
              {advancing && <Loader2 size={13} className="animate-spin" />}
              {step === 0 ? t("onboarding.start") : last ? (firstActive ? t("onboarding.continueInBackground") : t("onboarding.goToday")) : t("common.continue")}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-4 border-t border-grid pt-3">
      <h3 className="mb-1.5 text-[15px] font-bold">{title}</h3>
      {children}
    </section>
  );
}

function Welcome() {
  const t = useT();
  return (
    <div>
      <h1 className="text-[24px] leading-tight font-[750] tracking-tight">{t("onboarding.welcome.title")}</h1>
      <p className="mt-2 max-w-[72ch] text-[15px] leading-[1.55] text-muted">
        {t("onboarding.welcome.lead")}
      </p>
      <ol className="mt-4 space-y-1.5 text-[13px]">
        <li>
          <span className="font-semibold">{t("onboarding.welcome.step1")}</span> <span className="text-muted">{t("onboarding.welcome.step1Hint")}</span>
        </li>
        <li>
          <span className="font-semibold">{t("onboarding.welcome.step2")}</span> <span className="text-muted">{t("onboarding.welcome.step2Hint")}</span>
        </li>
        <li>
          <span className="font-semibold">{t("onboarding.welcome.step3")}</span> <span className="text-muted">{t("onboarding.welcome.step3Hint", { n: FIRST_TOP_N })}</span>
        </li>
      </ol>
      <div className="mt-4 border-l-2 border-lacivert bg-accent-soft px-4 py-3 text-[13px] leading-relaxed">
        <span className="font-semibold">{t("onboarding.welcome.youApply")}</span> {t("onboarding.welcome.youApplyHint")}
      </div>
      <ul className="mt-4 space-y-1.5 text-[13px] text-muted">
        <li>{t("onboarding.welcome.local")}</li>
        <li>{t("onboarding.welcome.ownAi")}</li>
        <li>{t("onboarding.welcome.skippable")}</li>
      </ul>
    </div>
  );
}

/** Provider setup: subscription CLIs first, else an API key form. Routes both bulk and quality tasks to the choice. */
function ProviderSetup({ onChanged }: { onChanged: (ok: boolean) => void }) {
  const t = useT();
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [adding, setAdding] = useState("");
  const [busy, setBusy] = useState("");
  const [note, setNote] = useState("");
  // Providers added in this setup by preset: another try edits the same one.
  const added = useRef<Record<string, string>>({});

  const load = useCallback(
    () =>
      SettingsService.Snapshot()
        .then((s) => {
          setSnap({ ...s, providers: s.providers ?? [], presets: s.presets ?? [], clis: s.clis ?? [] });
          return s;
        })
        .catch((e) => {
          setNote(errText(e));
          return emptySnap;
        }),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  const route = async (id: string, modelName: string) => {
    await SettingsService.SetRoute("bulk", id, modelName);
    await SettingsService.SetRoute("quality", id, modelName);
    await load();
  };

  const useCli = async (preset: string) => {
    setBusy(preset);
    setNote("");
    try {
      let p: ProviderView | undefined = (await load()).providers?.find((x) => x.preset === preset);
      if (!p) {
        const pr = (snap.presets ?? []).find((x) => x.id === preset);
        if (!pr) throw new Error(t("onboarding.provider.notFound"));
        const saved = await SettingsService.SaveProvider({ id: "", name: pr.name, kind: pr.kind, preset: pr.id, baseUrl: "", model: pr.defaultModel, cliPath: "", maxConcurrency: 0 }, "");
        p = (await load()).providers?.find((x) => x.id === saved.id);
      }
      if (!p) throw new Error(t("onboarding.provider.addFailed"));
      await route(p.id, p.model);
      // The panel closes only after a good test, so that a failure stays readable.
      const r = await SettingsService.TestProvider(p.id, p.model).catch((e) => ({ ok: false, message: errText(e) }));
      setNote(r.ok ? t("onboarding.provider.ready", { name: p.name, message: r.message }) : t("onboarding.provider.testFailed", { name: p.name, message: r.message }));
      onChanged(r.ok);
    } catch (e) {
      setNote(errText(e));
    } finally {
      setBusy("");
    }
  };

  const addPreset = (snap.presets ?? []).find((p) => p.id === adding);
  const cliPresets = (snap.clis ?? []).filter((c) => c.found);

  return (
    <div className="border border-grid bg-paper px-4 py-3" style={{ borderRadius: 6 }}>
      {cliPresets.length > 0 && (
        <div className="mb-3">
          <div className="mb-1 text-[13px] font-semibold">{t("onboarding.provider.useSubscription")}</div>
          {cliPresets.map((c) => (
            <div key={c.binary} className="flex items-center gap-3 border-t border-grid py-2 first:border-0">
              <span className="w-[120px] text-[13px] font-semibold">{c.name}</span>
              <Badge tone="success">{t("settings.providers.installed")}</Badge>
              <span className="min-w-0 flex-1 truncate text-[12px] text-subtle" title={c.path}>
                {c.path}
              </span>
              <Button size="sm" variant="primary" disabled={busy !== ""} onClick={() => useCli(c.preset)}>
                {busy === c.preset ? <Loader2 size={12} className="animate-spin" /> : null}
                {t("onboarding.provider.useThis")}
              </Button>
            </div>
          ))}
          {snap.subscriptionNotice && <p className="mt-1 text-[12px] leading-relaxed text-muted">{snap.subscriptionNotice}</p>}
        </div>
      )}
      <div className="text-[13px] font-semibold">{cliPresets.length > 0 ? t("onboarding.provider.orAddKey") : t("onboarding.provider.addKey")}</div>
      <p className="mb-2 text-[12px] text-muted">{t("onboarding.provider.keyNote")}</p>
      <Select
        className="w-[280px]"
        value={adding}
        onValueChange={setAdding}
        options={[{ value: "", label: t("settings.providers.pickKind") }, ...(snap.presets ?? []).filter((p) => !p.id.startsWith("cli_")).map((p) => ({ value: p.id, label: p.name }))]}
      />
      {addPreset && (
        <div className="mt-3">
          <ProviderForm
            key={addPreset.id}
            provider={snap.providers?.find((p) => p.id === added.current[addPreset.id]) ?? null}
            preset={addPreset}
            notice={snap.subscriptionNotice}
            onSaved={async (id, test) => {
              added.current[addPreset.id] = id;
              const s = await load();
              const p = s.providers?.find((x) => x.id === id);
              setAdding("");
              if (!p) return;
              try {
                await route(p.id, p.model);
              } catch (e) {
                setNote(errText(e));
                return;
              }
              if (test) setNote(t(test.ok ? "onboarding.provider.ready" : "onboarding.provider.testFailed", { name: p.name, message: test.message }));
              onChanged(test?.ok ?? true);
            }}
            onDeleted={() => load().then(() => setAdding(""))}
            onCancel={() => setAdding("")}
          />
        </div>
      )}
      {note && <div className="mt-2 text-[13px] text-muted">{note}</div>}
    </div>
  );
}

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

/**
 * "CV'ni bırak": drop or pick a PDF/DOCX/TXT (paste stays as fallback), the
 * quality provider proposes profile facts with verbatim quotes, and one click
 * accepts them. Without a provider the step first offers a compact setup.
 */
function CvStep({ setBeforeNext, onProviderChanged, onProfileSaved, onAccepted, onBusy }: { setBeforeNext: (f: BeforeNext | null) => void; onProviderChanged: () => void; onProfileSaved: () => void; onAccepted: () => void; onBusy: (busy: boolean) => void }) {
  const t = useT();
  const [routed, setRouted] = useState<string | null>(null); // provider name, "" = none, null = loading
  const [showSetup, setShowSetup] = useState(false);
  const [exists, setExists] = useState(false);
  const [phase, setPhase] = useState<"idle" | "reading" | "analysing" | "review">("idle");
  const [fileName, setFileName] = useState("");
  const [text, setText] = useState("");
  const [showPaste, setShowPaste] = useState(false);
  const [warning, setWarning] = useState("");
  const [error, setError] = useState("");
  const [prop, setProp] = useState<profile.ImportProposal | null>(null);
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
          onApplied={() => onAccepted()}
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

/**
 * "Ne arıyorsun?": prefilled from the saved profile (career stage, recent
 * roles, city) where the user has not chosen yet; saved on "Devam".
 */
function PrefsStep({ draft, setBeforeNext, onSaved }: { draft: { current: PrefsDraft }; setBeforeNext: (f: BeforeNext | null) => void; onSaved: () => void }) {
  const t = useT();
  const [prefs, setPrefs] = useState<(profile.Preferences & { country: string }) | null>(null);
  // Keys, translated at render so a language switch updates the note.
  const [prefilled, setPrefilled] = useState<MessageKey[]>([]);
  const [msg, setMsg] = useState("");

  useEffect(() => {
    Promise.all([ProfileService.Get(), ProfileService.SuggestPrefs().catch(() => null)])
      .then(([d, sug]) => {
        const p = { ...(d.profile?.preferences ?? ({} as profile.Preferences)), country: d.profile?.basics?.country ?? "" };
        const filled: MessageKey[] = [];
        if (sug) {
          if (!p.careerStage && sug.careerStage) {
            p.careerStage = sug.careerStage;
            if (!(p.seniorityLevels ?? []).length) p.seniorityLevels = defaultSeniority(sug.careerStage as Stage);
            filled.push("onboarding.prefs.filledStage");
          }
          if (!(p.targetRoles ?? []).length && (sug.targetRoles ?? []).length) {
            p.targetRoles = sug.targetRoles;
            filled.push("onboarding.prefs.filledRoles");
          }
          if (!(p.cities ?? []).length && (sug.cities ?? []).length) {
            p.cities = sug.cities;
            filled.push("onboarding.prefs.filledCity");
          }
          if (!p.country && sug.country) {
            p.country = sug.country;
            filled.push("onboarding.prefs.filledCountry");
          }
        }
        setPrefs({ ...p, ...draft.current });
        setPrefilled(filled);
      })
      .catch((e) => setMsg(errText(e)));
  }, [draft]);

  // Save on "Devam" so nobody has to find a separate save button.
  const latest = useRef(prefs);
  latest.current = prefs;
  useEffect(() => {
    setBeforeNext(async () => {
      const cur = latest.current;
      if (!cur) return true;
      try {
        // Re-read so edits made in the previous step are not overwritten.
        const doc = await ProfileService.Get();
        const p = doc.profile;
        if (!p) {
          setMsg(doc.loadError || t("onboarding.saveFailed"));
          return false;
        }
        const { country, ...rest } = cur;
        p.preferences = { ...p.preferences, ...rest };
        p.basics = { ...p.basics, country };
        const res = await ProfileService.Save(p);
        if (!res.ok) {
          setMsg(res.error || t("onboarding.saveFailed"));
          return false;
        }
        draft.current = {};
        onSaved();
        return true;
      } catch (e) {
        setMsg(errText(e));
        return false;
      }
    });
    return () => setBeforeNext(null);
  }, [setBeforeNext, onSaved, draft]);

  if (!prefs) return <div className="text-[13px] text-muted">{msg || t("common.loading")}</div>;
  const edit = (patch: PrefsDraft) => {
    draft.current = { ...draft.current, ...patch };
    setPrefs({ ...prefs, ...patch });
  };
  const stage = (prefs.careerStage || "") as Stage | "";
  const studentLike = stage === "student" || stage === "new_grad";
  const toggle = (key: "seniorityLevels" | "employmentTypes", v: string, on: boolean) => {
    const cur = prefs[key] ?? [];
    edit({ [key]: on ? [...cur, v] : cur.filter((x) => x !== v) });
  };
  const pickStage = (st: Stage) => edit({ careerStage: st, seniorityLevels: defaultSeniority(st) });

  const types = typeOrder.filter((ty) => studentLike || (ty !== "internship" && ty !== "new_grad") || (prefs.employmentTypes ?? []).includes(ty));

  return (
    <div>
      <h2 className="text-[18px] font-bold">{t("onboarding.prefs.title")}</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">{t("onboarding.prefs.lead")}</p>
      {prefilled.length > 0 && (
        <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[13px]">
          {t("onboarding.prefs.prefilled", { fields: prefilled.map((k) => t(k)).join(", ") })}
        </div>
      )}
      <Card title={t("onboarding.prefs.stage")}>
        <div className="grid grid-cols-2 gap-2">
          {stageOrder.map((st) => (
            <button
              key={st}
              type="button"
              aria-pressed={stage === st}
              onClick={() => pickStage(st)}
              className={cn("cursor-default border px-3 py-2 text-left hover:bg-hover", stage === st ? "border-lacivert bg-accent-soft" : "border-grid")}
            >
              <div className="text-[13px] font-semibold">{careerStageLabels[st]}</div>
              <div className="text-[12px] text-muted">{careerStageHints[st]}</div>
            </button>
          ))}
        </div>
      </Card>
      <Card title={t("onboarding.prefs.roles")}>
        <TagsInput value={prefs.targetRoles ?? []} onChange={(v) => edit({ targetRoles: v })} placeholder={t("onboarding.prefs.rolesPlaceholder")} />
      </Card>
      <Card title={t("onboarding.prefs.cities")}>
        <TagsInput value={prefs.cities ?? []} onChange={(v) => edit({ cities: v })} placeholder={t("onboarding.prefs.citiesPlaceholder")} />
        <div className="mt-2">
          <Checkbox checked={prefs.remoteOk} onChange={(on) => edit({ remoteOk: on })} label={t("onboarding.prefs.remoteOk")} />
        </div>
        <Field className="mt-2 w-[280px]" label={t("profile.basics.country")} hint={t("onboarding.prefs.countryHint")}>
          <Input value={prefs.country} placeholder="TR" maxLength={2} spellCheck={false} onChange={(e) => edit({ country: e.target.value.toUpperCase() })} />
        </Field>
      </Card>
      <Card title={t("onboarding.prefs.fields")}>
        <RolePicker value={prefs.roleCategories ?? []} onChange={(v) => edit({ roleCategories: v })} />
      </Card>
      <div className="grid grid-cols-2 gap-3">
        <Card title={t("onboarding.prefs.seniority")}>
          {seniorityOrder.map((k) => (
            <Checkbox key={k} checked={(prefs.seniorityLevels ?? []).includes(k)} onChange={(on) => toggle("seniorityLevels", k, on)} label={seniorityLabels[k]} />
          ))}
        </Card>
        <Card title={t("onboarding.prefs.types")}>
          {types.map((ty) => (
            <Checkbox key={ty} checked={(prefs.employmentTypes ?? []).includes(ty)} onChange={(on) => toggle("employmentTypes", ty, on)} label={typeLabels[ty]} />
          ))}
        </Card>
      </div>
      {msg && <div className="text-[13px] text-risk">{msg}</div>}
    </div>
  );
}

/** One roster row of the first-jobs screen: status mark | what | detail. */
function RunRow({ state, title, children }: { state: "wait" | "run" | "ok" | "skip"; title: string; children?: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[20px_minmax(0,1fr)] gap-x-3 border-b border-grid py-3">
      <div className="pt-0.5">
        {state === "run" ? (
          <Loader2 size={14} className="animate-spin text-lacivert" />
        ) : state === "ok" ? (
          <Check size={14} className="text-ok" />
        ) : (
          <span className="mt-1 block h-2.5 w-2.5 rounded-full border border-grid-strong" />
        )}
      </div>
      <div className="min-w-0">
        <div className={cn("text-[13px] font-semibold", (state === "wait" || state === "skip") && "text-muted")}>{title}</div>
        {children}
      </div>
    </div>
  );
}

function Bar({ value, total }: { value: number; total: number }) {
  const pct = total > 0 ? Math.min(100, Math.round((value / total) * 100)) : 0;
  return (
    <div className="mt-1.5 h-1.5 overflow-hidden bg-grid">
      <div className="h-full bg-lacivert transition-[width]" style={{ width: `${pct}%` }} />
    </div>
  );
}

/**
 * "İlk ilanların hazırlanıyor": the backend fetches (or waits for the
 * first-launch fetch), then scores the best 10 eligible jobs. The user can
 * leave at any time; the run continues and Bugün shows the result.
 */
function FirstJobsStep({
  fetch,
  autoStart,
  onStarted,
  onActive,
}: {
  fetch: model.FetchProgress;
  autoStart: boolean;
  onStarted: () => void;
  onActive: (active: boolean) => void;
}) {
  const t = useT();
  const [st, setSt] = useState<FirstJobsStatus | null>(null);
  const [ready, setReady] = useState<{ profile: boolean; provider: boolean } | null>(null);
  const [err, setErr] = useState("");
  const matching = useMatchProgress();
  const started = useRef(false);

  const poll = useCallback(
    () =>
      OnboardingService.FirstJobs()
        .then((s) => {
          setSt(s);
          onActive(s.active);
          return s;
        })
        .catch(() => null),
    [onActive],
  );

  const start = useCallback(
    async (r: { profile: boolean; provider: boolean }) => {
      setErr("");
      try {
        await OnboardingService.StartFirstJobs(r.profile && r.provider ? FIRST_TOP_N : 0);
        onStarted();
        await poll();
      } catch (e) {
        setErr(errText(e));
      }
    },
    [onStarted, poll],
  );

  useEffect(() => {
    let alive = true;
    Promise.all([poll(), AppService.Onboarding(), MatchService.Status()])
      .then(([s, o, m]) => {
        if (!alive) return;
        const r = { profile: m.hasProfile, provider: o.hasProvider };
        setReady(r);
        if (autoStart && !started.current && !s?.active) {
          started.current = true;
          start(r);
        }
      })
      .catch((e) => alive && setErr(errText(e)));
    return () => {
      alive = false;
    };
    // Run once on entering the step; autoStart is consumed via onStarted.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const active = !!st?.active;
  useEffect(() => {
    const id = setInterval(poll, active ? 700 : 3000);
    return () => clearInterval(id);
  }, [poll, active]);
  useEffect(() => () => onActive(false), [onActive]);

  const phase = st?.phase ?? "";
  const topN = st?.topN ?? 0;
  const canScore = !!ready?.profile && !!ready?.provider;
  const neverStarted = phase === "" && !active;
  const fetchState = phase === "fetch" ? "run" : neverStarted ? "wait" : "ok";
  const scoreState = phase === "score" ? "run" : phase === "done" && topN > 0 ? "ok" : topN === 0 && !neverStarted ? "skip" : "wait";
  const toRerank = matching.toRerank || topN;
  // Nothing to look forward to after a fetch-only run or when every call failed.
  const scoredAny = topN > 0 && !(matching.failed > 0 && matching.failed >= matching.reranked);

  return (
    <div>
      <h2 className="text-[18px] font-bold">{phase === "done" ? t("onboarding.first.titleDone") : t("onboarding.first.title")}</h2>
      <p className="mt-1 mb-3 max-w-[72ch] text-[13px] text-muted">
        {t("onboarding.first.lead", { n: FIRST_TOP_N })}
      </p>

      <div className="border-t border-grid">
        <RunRow state={fetchState} title={t("onboarding.first.collecting")}>
          {phase === "fetch" && fetch.running ? (
            <>
              <div className="mt-0.5 flex gap-4 text-[12px] text-muted">
                <span>
                  {tRich("onboarding.first.sources", { done: <span className="num">{fetch.done}</span>, total: <span className="num">{fetch.total}</span> }, fetch.total)}
                </span>
                <span>{tRich("onboarding.first.newJobs", { n: <span className="num">{fmtNumber(fetch.newJobs)}</span> }, fetch.newJobs)}</span>
                {st?.waitingFetch && <span>{t("onboarding.first.waitingFetch")}</span>}
              </div>
              <Bar value={fetch.done} total={fetch.total} />
            </>
          ) : phase === "fetch" ? (
            <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.preparing")}</div>
          ) : fetchState === "ok" ? (
            <div className="mt-0.5 text-[12px] text-muted">
              {t("onboarding.first.done")}
              {fetch.finishedAt && fetch.total > 0
                ? ` ${t("onboarding.first.lastFetch", { count: fetch.newJobs })}${fetch.failed > 0 ? t("common.toast.fetchFailedSources", { count: fetch.failed }) : ""}.`
                : ""}
            </div>
          ) : null}
        </RunRow>
        <RunRow state={scoreState} title={t("onboarding.first.scoring", { n: FIRST_TOP_N })}>
          {phase === "score" &&
            (matching.active && matching.phase === "rerank" ? (
              <>
                <div className="mt-0.5 text-[12px] text-muted">
                  {tRich("onboarding.first.scored", { done: <span className="num">{matching.reranked}</span>, total: <span className="num">{toRerank}</span> }, toRerank)}
                  {matching.failed > 0 ? t("common.toast.errorsSuffix", { count: matching.failed }) : ""}
                </div>
                <Bar value={matching.reranked} total={toRerank} />
              </>
            ) : (
              <div className="mt-0.5 text-[12px] text-muted">{matching.active ? t("onboarding.first.filtering") : t("onboarding.first.queued")}</div>
            ))}
          {scoreState === "skip" && <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.skipped")}</div>}
          {scoreState === "wait" && !canScore && ready && <div className="mt-0.5 text-[12px] text-muted">{t("onboarding.first.needs")}</div>}
        </RunRow>
      </div>

      <p className="mt-3 text-[12px] text-subtle">{t("onboarding.first.quota", { n: FIRST_TOP_N })}</p>

      <div className="mt-4 flex flex-wrap items-center gap-3">
        {neverStarted && ready && (
          <Button variant="primary" onClick={() => start(ready)}>
            {canScore ? t("onboarding.first.prepare") : t("onboarding.first.collect")}
          </Button>
        )}
        {active && (
          <Button variant="outline" onClick={() => OnboardingService.CancelFirstJobs().then(poll)}>
            {t("onboarding.first.stop")}
          </Button>
        )}
        {!active && (phase === "cancelled" || phase === "error") && ready && (
          <Button variant="ghost" onClick={() => ready && start(ready)}>
            {t("onboarding.first.retry")}
          </Button>
        )}
      </div>
      {phase === "done" && (
        <div className="mt-3 flex items-center gap-1.5 text-[13px] text-ok">
          <Check size={13} /> {st?.message || t("onboarding.first.ready")} {scoredAny && t("onboarding.first.waitingToday")}
        </div>
      )}
      {phase === "cancelled" && (
        <div className="mt-3 text-[13px] text-muted">{t("onboarding.first.cancelled")}</div>
      )}
      {(phase === "error" || err) && <div className="selectable mt-3 text-[13px] text-risk">{st?.error || err}</div>}
    </div>
  );
}
