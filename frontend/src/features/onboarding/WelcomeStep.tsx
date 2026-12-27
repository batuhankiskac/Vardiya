import { useT } from "../../i18n";
import { FIRST_TOP_N } from "./shared";

export function Welcome() {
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
