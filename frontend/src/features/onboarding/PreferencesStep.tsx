import { useEffect, useRef, useState } from "react";
import { AppService, ProfileService, profile } from "../../lib/api";
import { Checkbox } from "../../components/ui/checkbox";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { RolePicker } from "../../components/RolePicker";
import { careerStageHints, careerStageLabels, seniorityLabels, seniorityOrder, typeLabels } from "../../lib/labels";
import { defaultSeniority, offeredEmploymentTypes, type Stage } from "../../lib/stage";
import { careerStages, studentStages } from "../../lib/vocab.generated";
import { CountryField, TagsInput } from "../profile/fields";
import { useT, type MessageKey } from "../../i18n";
import type { BeforeNext, PrefsDraft } from "./shared";

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-4 border-t border-grid pt-3">
      <h3 className="mb-1.5 text-[15px] font-bold">{title}</h3>
      {children}
    </section>
  );
}

/** The suggestions of the last time the step was saved: a field that is empty since then was emptied by the user. */
const OFFERED_KEY = "ui.onboardingOffered";
type Offered = { targetRoles?: string[]; cities?: string[]; country?: string };
const readOffered = () =>
  AppService.GetUIState(OFFERED_KEY)
    .then((v) => (JSON.parse(v || "{}") ?? {}) as Offered)
    .catch((): Offered => ({}));

/**
 * "Ne arıyorsun?": prefilled from the saved profile (career stage, recent
 * roles, city) where the user has not chosen yet; saved on "Devam".
 */
export function PrefsStep({ draft, setBeforeNext, onSaved }: { draft: { current: PrefsDraft }; setBeforeNext: (f: BeforeNext | null) => void; onSaved: () => void }) {
  const t = useT();
  const [prefs, setPrefs] = useState<(profile.Preferences & { country: string }) | null>(null);
  // Keys, translated at render so a language switch updates the note.
  const [prefilled, setPrefilled] = useState<MessageKey[]>([]);
  const [msg, setMsg] = useState("");
  const offered = useRef<Offered>({});

  useEffect(() => {
    Promise.all([ProfileService.Get(), ProfileService.SuggestPrefs().catch(() => null), readOffered()])
      .then(([d, sug, before]) => {
        const p = { ...(d.profile?.preferences ?? ({} as profile.Preferences)), country: d.profile?.basics?.country ?? "" };
        const filled: MessageKey[] = [];
        if (sug) {
          offered.current = { targetRoles: sug.targetRoles ?? [], cities: sug.cities ?? [], country: sug.country };
          const isNew = (k: keyof Offered) => JSON.stringify(before[k]) !== JSON.stringify(offered.current[k]);
          if (!p.careerStage && sug.careerStage) {
            p.careerStage = sug.careerStage;
            if (!(p.seniorityLevels ?? []).length) p.seniorityLevels = defaultSeniority(sug.careerStage as Stage);
            filled.push("onboarding.prefs.filledStage");
          }
          if (!(p.targetRoles ?? []).length && (sug.targetRoles ?? []).length && isNew("targetRoles")) {
            p.targetRoles = sug.targetRoles;
            filled.push("onboarding.prefs.filledRoles");
          }
          if (!(p.cities ?? []).length && (sug.cities ?? []).length && isNew("cities")) {
            p.cities = sug.cities;
            filled.push("onboarding.prefs.filledCity");
          }
          if (!p.country && sug.country && isNew("country")) {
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
      setMsg("");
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
        await AppService.SetUIState(OFFERED_KEY, JSON.stringify(offered.current)).catch(() => {});
        onSaved();
        return true;
      } catch (e) {
        setMsg(errText(e));
        return false;
      }
    });
    return () => setBeforeNext(null);
  }, [setBeforeNext, onSaved, draft]);

  // The message stands at the end of a long step.
  const why = useRef<HTMLDivElement>(null);
  useEffect(() => void (msg && why.current?.scrollIntoView({ block: "nearest" })), [msg]);

  if (!prefs) return <div className="text-[13px] text-muted">{msg || t("common.loading")}</div>;
  const edit = (patch: PrefsDraft) => {
    draft.current = { ...draft.current, ...patch };
    setPrefs({ ...prefs, ...patch });
  };
  const stage = (prefs.careerStage || "") as Stage | "";
  const studentLike = studentStages.includes(stage);
  const toggle = (key: "seniorityLevels" | "employmentTypes", v: string, on: boolean) => {
    const cur = prefs[key] ?? [];
    edit({ [key]: on ? [...cur, v] : cur.filter((x) => x !== v) });
  };
  const pickStage = (st: Stage) => edit({ careerStage: st, seniorityLevels: defaultSeniority(st) });

  const types = offeredEmploymentTypes(studentLike, prefs.employmentTypes);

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
          {careerStages.map((st) => (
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
        <CountryField className="mt-2 w-[280px]" label={t("profile.basics.country")} hint={t("onboarding.prefs.countryHint")} value={prefs.country} onChange={(v) => edit({ country: v })} />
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
      {msg && (
        <div ref={why} role="alert" className="text-[13px] text-risk">
          {msg}
        </div>
      )}
    </div>
  );
}
