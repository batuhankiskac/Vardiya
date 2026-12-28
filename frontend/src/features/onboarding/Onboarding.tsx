import { useCallback, useEffect, useRef, useState } from "react";
import { Loader2, X } from "lucide-react";
import { AppService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { cn } from "../../lib/cn";
import { confirmAction } from "../../lib/confirm";
import { dragStyle, isMac } from "../../lib/platform";
import { useModalFocus } from "../../lib/modalFocus";
import { useT, type MessageKey } from "../../i18n";
import { Welcome } from "./WelcomeStep";
import { CvStep, type FoundCv } from "./CvStep";
import { PrefsStep } from "./PreferencesStep";
import { FirstJobsStep } from "./FirstJobsStep";
import type { BeforeNext, PrefsDraft } from "./shared";

const steps: MessageKey[] = ["onboarding.steps.welcome", "onboarding.steps.cv", "onboarding.steps.prefs", "onboarding.steps.firstJobs"];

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
  // Continue and Back during the reading of the CV would leave the step without its result ("Skip" does).
  const [readingCv, setReadingCv] = useState(false);
  // Preferences picked but not saved yet: going back a step keeps them.
  const prefsDraft = useRef<PrefsDraft>({});
  const cvDraft = useRef("");
  const cvRead = useRef("");
  const cvFound = useRef<FoundCv | null>(null);
  const panel = useRef<HTMLDivElement>(null);
  useModalFocus(panel, open);

  useEffect(() => {
    if (open) {
      setStep(0);
      setChanged(false);
      setAutoStart(false);
      prefsDraft.current = {};
      cvDraft.current = "";
      cvRead.current = "";
      cvFound.current = null;
    }
  }, [open]);

  const finish = useCallback(
    (landToday = false) => {
      AppService.SetOnboardingDone(true).catch(() => {});
      onClose(changed, landToday);
    },
    [onClose, changed],
  );

  const close = async () => {
    // The model's reading was paid for, and preferences left with "Skip" were given up.
    const lost = readingCv ? "onboarding.closeReading" : cvFound.current ? "onboarding.closeUnsaved" : step <= 2 && Object.keys(prefsDraft.current).length > 0 ? "onboarding.closePrefs" : null;
    if (lost && !(await confirmAction(t(lost), t("onboarding.closeWizard")))) return;
    finish(step === steps.length - 1);
  };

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
    if (last) {
      // Skipped behind a CV that was read: the reading was paid for.
      if (cvFound.current && !(await confirmAction(t("onboarding.closeUnsaved"), t("onboarding.closeWizard")))) return;
      return finish(true);
    }
    if (beforeNext.current) {
      setAdvancing(true);
      const ok = await beforeNext.current().finally(() => setAdvancing(false));
      if (!ok) return;
    }
    goStep(step + 1);
  };

  return (
    <div ref={panel} role="dialog" aria-modal="true" aria-label={t("onboarding.title")} tabIndex={-1} className="anim-fade fixed inset-0 z-40 flex flex-col bg-sheet focus-visible:shadow-none focus-visible:outline-none">
      <div className={cn("flex shrink-0 items-center justify-between px-5", isMac ? "h-12 pt-3" : "h-10")} style={dragStyle}>
        <div className="text-[15px] font-[750] tracking-tight">{t("onboarding.title")}</div>
        <button
          type="button"
          onClick={close}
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
              draft={cvDraft}
              read={cvRead}
              found={cvFound}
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
          <Button variant="ghost" disabled={step === 0 || readingCv} onClick={() => goStep(step - 1)}>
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
