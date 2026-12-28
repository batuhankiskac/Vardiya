import { useEffect, useState } from "react";
import { InsightsService, MatchService, SettingsService, insights, matchModels, type ProviderView } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { useT, type MessageKey } from "../../i18n";
import { errText } from "../../lib/errors";
import { Field } from "./fields";

type Settings = matchModels.Settings;
type Scoring = matchModels.ScoringConfig;
type ScoringText = Record<keyof Scoring, string>;

const defaultScoring: Scoring = { must: 3, should: 2, nice: 1, met: 1, partial: 0.5, unknown: 0.3, notMet: 0, cap: 60 };

function scoringToText(c: Scoring): ScoringText {
  return {
    must: String(c.must),
    should: String(c.should),
    nice: String(c.nice),
    met: String(c.met),
    partial: String(c.partial),
    unknown: String(c.unknown),
    notMet: String(c.notMet),
    cap: String(c.cap),
  };
}

function scoringFromText(txt: ScoringText): { ok: true; value: Scoring } | { ok: false; error: MessageKey } {
  const parse = (raw: string): number | null => {
    const text = raw.trim();
    if (text === "") return null;
    const n = Number(text);
    return Number.isFinite(n) ? n : null;
  };
  const must = parse(txt.must);
  const should = parse(txt.should);
  const nice = parse(txt.nice);
  if (must === null || should === null || nice === null || must <= 0 || should <= 0 || nice <= 0) {
    return { ok: false, error: "profile.match.errWeights" };
  }
  const met = parse(txt.met);
  const partial = parse(txt.partial);
  const unknown = parse(txt.unknown);
  const notMet = parse(txt.notMet);
  if (
    met === null || met < 0 || met > 1 ||
    partial === null || partial < 0 || partial > 1 ||
    unknown === null || unknown < 0 || unknown > 1 ||
    notMet === null || notMet < 0 || notMet > 1
  ) {
    return { ok: false, error: "profile.match.errStates" };
  }
  const cap = parse(txt.cap);
  if (cap === null || !Number.isInteger(cap) || cap < 1 || cap > 100) {
    return { ok: false, error: "profile.match.errCap" };
  }
  return { ok: true, value: { must, should, nice, met, partial, unknown, notMet, cap } };
}

/** Matching knobs: threshold, rerank budget, provider class, embeddings and score calibration. */
export function MatchSettings({ active }: { active: boolean }) {
  const t = useT();
  const [s, setS] = useState<Settings | null>(null);
  const [limits, setLimits] = useState({ threshold: "", topN: "" }); // as typed, read on save
  const [scoringText, setScoringText] = useState<ScoringText | null>(null);
  const [providers, setProviders] = useState<ProviderView[]>([]);
  const [msg, setMsg] = useState("");
  const [msgError, setMsgError] = useState(false);
  const [busy, setBusy] = useState(false);
  const [funnel, setFunnel] = useState<insights.FunnelReport | null>(null);
  const [funnelError, setFunnelError] = useState("");

  const refreshFunnel = () =>
    InsightsService.Funnel()
      .then((r) => {
        setFunnel(r);
        setFunnelError("");
      })
      .catch((e) => setFunnelError(errText(e)));

  useEffect(() => {
    MatchService.GetSettings()
      .then((v) => {
        setS(v);
        setLimits({ threshold: String(v.threshold), topN: String(v.topN) });
        setScoringText(scoringToText(v.scoring ?? defaultScoring));
      })
      .catch((e) => setMsg(errText(e)));
  }, []);

  // Stays mounted: providers and tracked answers may have changed meanwhile.
  useEffect(() => {
    if (!active) return;
    SettingsService.Snapshot()
      .then(async (snap) => {
        const all = snap.providers ?? [];
        setProviders(all.filter((p) => p.kind === "openai"));
        // Deleting the chosen provider reset the stored choice: show that one.
        const stored = await MatchService.GetSettings();
        setS((cur) => (cur?.embedding.providerId && !all.some((p) => p.id === cur.embedding.providerId) ? { ...cur, embedding: stored.embedding } : cur));
      })
      .catch(() => {});
    refreshFunnel();
  }, [active]);

  if (!s || !scoringText) return <div className="text-[12px] text-muted">{msg || t("common.loading")}</div>;

  const num = (v: string, fallback: number) => (v === "" || Number.isNaN(Number(v)) ? fallback : Math.round(Number(v)));
  const setScoring = (key: keyof Scoring, value: string) => setScoringText({ ...scoringText, [key]: value });
  const resetScoring = () => {
    setScoringText(scoringToText(defaultScoring));
    setMsg(t("profile.match.defaultsLoaded"));
    setMsgError(false);
  };

  const save = async () => {
    const parsed = scoringFromText(scoringText);
    if (!parsed.ok) {
      setMsg(t(parsed.error));
      setMsgError(true);
      return;
    }
    setBusy(true);
    setMsg("");
    setMsgError(false);
    const scoring = parsed.value;
    const next: Settings = { ...s, scoring, threshold: num(limits.threshold, 60), topN: num(limits.topN, 40) };
    try {
      await MatchService.SaveSettings(next);
    } catch (e) {
      setMsg(errText(e));
      setMsgError(true);
      setBusy(false);
      return;
    }
    setS(next);
    setLimits({ threshold: String(next.threshold), topN: String(next.topN) });
    setScoringText(scoringToText(scoring));
    try {
      const res = await MatchService.RescoreRanked();
      const parts = [t("profile.match.rescored", { count: res.updated })];
      if (res.skipped) parts.push(t("profile.match.skipped", { count: res.skipped }));
      if (res.failed) parts.push(t("profile.match.failed", { count: res.failed }));
      setMsg(t("profile.match.savedParts", { parts: parts.join(", ") }));
      setMsgError(false);
    } catch (e) {
      setMsg(t("profile.match.rescoreFailed", { error: errText(e) }));
      setMsgError(true);
    }
    await refreshFunnel();
    setBusy(false);
  };

  const advice = funnel?.thresholdAdvice;
  const recommended = advice?.recommended;

  return (
    <div className="max-w-[560px] space-y-4">
      <h2 className="text-[18px] font-bold">{t("profile.match.title")}</h2>
      <div className="grid grid-cols-2 gap-3">
        <Field label={t("profile.match.threshold")}>
          <Input type="number" min={0} max={100} value={limits.threshold} onChange={(e) => setLimits({ ...limits, threshold: e.target.value })} />
        </Field>
        <Field label={t("profile.match.topN")} hint={t("profile.match.topNHint")}>
          <Input type="number" min={1} max={500} value={limits.topN} onChange={(e) => setLimits({ ...limits, topN: e.target.value })} />
        </Field>
      </div>
      <Field label={t("profile.match.rerank")} hint={t("profile.match.rerankHint")}>
        <Select
          value={s.rerankClass}
          onValueChange={(v) => setS({ ...s, rerankClass: v })}
          options={[
            { value: "bulk", label: t("profile.match.classBulk") },
            { value: "quality", label: t("profile.match.classQuality") },
          ]}
        />
      </Field>
      <div className="space-y-2 border-y border-grid py-3">
        <div className="text-[13px] font-semibold">{t("profile.match.prefilter")}</div>
        <p className="text-[12px] text-muted">
          {t("profile.match.prefilterHint")}
        </p>
        <Field label={t("profile.match.mode")}>
          <Select
            value={s.embedding.mode}
            onValueChange={(v) => setS({ ...s, embedding: { ...s.embedding, mode: v } })}
            options={[
              { value: "auto", label: t("profile.match.modeAuto") },
              { value: "provider", label: t("profile.match.modeProvider") },
              { value: "off", label: t("profile.match.modeOff") },
            ]}
          />
        </Field>
        {s.embedding.mode === "provider" && (
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("profile.match.provider")}>
              <Select
                value={s.embedding.providerId}
                onValueChange={(v) => setS({ ...s, embedding: { ...s.embedding, providerId: v } })}
                options={[{ value: "", label: t("profile.match.notSelected") }, ...providers.map((p) => ({ value: p.id, label: p.name }))]}
              />
            </Field>
            <Field label={t("profile.match.embedModel")}>
              <Input value={s.embedding.model} placeholder="text-embedding-3-small" spellCheck={false} onChange={(e) => setS({ ...s, embedding: { ...s.embedding, model: e.target.value } })} />
            </Field>
          </div>
        )}
      </div>

      <div className="space-y-3 border-t border-grid pt-4">
        <div>
          <h3 className="text-[15px] font-bold">{t("profile.match.calibration")}</h3>
          <p className="text-[12px] text-muted">
            {t("profile.match.calibrationHint")}
          </p>
        </div>
        <div className="grid grid-cols-3 gap-3">
          <Field label={t("profile.match.wMust")}>
            <Input type="number" min={0.1} step={0.1} value={scoringText.must} onChange={(e) => setScoring("must", e.target.value)} />
          </Field>
          <Field label={t("profile.match.wShould")}>
            <Input type="number" min={0.1} step={0.1} value={scoringText.should} onChange={(e) => setScoring("should", e.target.value)} />
          </Field>
          <Field label={t("profile.match.wNice")}>
            <Input type="number" min={0.1} step={0.1} value={scoringText.nice} onChange={(e) => setScoring("nice", e.target.value)} />
          </Field>
        </div>
        <div className="grid grid-cols-4 gap-3">
          <Field label={t("profile.match.sMet")}>
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.met} onChange={(e) => setScoring("met", e.target.value)} />
          </Field>
          <Field label={t("profile.match.sPartial")}>
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.partial} onChange={(e) => setScoring("partial", e.target.value)} />
          </Field>
          <Field label={t("profile.match.sUnknown")}>
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.unknown} onChange={(e) => setScoring("unknown", e.target.value)} />
          </Field>
          <Field label={t("profile.match.sNotMet")}>
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.notMet} onChange={(e) => setScoring("notMet", e.target.value)} />
          </Field>
        </div>
        <div className="grid grid-cols-2 items-end gap-3">
          <Field label={t("profile.match.cap")} hint={t("profile.match.capHint")}>
            <Input type="number" min={1} max={100} step={1} value={scoringText.cap} onChange={(e) => setScoring("cap", e.target.value)} />
          </Field>
          <div>
            <Button variant="outline" disabled={busy} onClick={resetScoring}>
              {t("profile.match.resetDefaults")}
            </Button>
          </div>
        </div>
      </div>

      <div className="space-y-2 border-t border-grid pt-4">
        <h3 className="text-[15px] font-bold">{t("profile.match.funnelTitle")}</h3>
        {funnelError && <p className="selectable text-[12px] text-risk">{t("profile.match.funnelError", { error: funnelError })}</p>}
        {!funnel && !funnelError && <p className="text-[12px] text-muted">{t("common.loading")}</p>}
        {funnel && !funnel.hasData && (
          <p className="text-[13px] text-muted">{t("profile.match.noData")}</p>
        )}
        {funnel && funnel.hasData && (
          <>
            <p className="selectable text-[13px] text-muted">{advice?.reason}</p>
            {recommended !== null && recommended !== undefined && (
              <div className="flex items-center gap-2">
                <Badge tone="accent">{t("profile.match.recommended", { value: recommended })}</Badge>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy || String(recommended) === limits.threshold}
                  onClick={() => setLimits({ ...limits, threshold: String(recommended) })}
                >
                  {t("profile.match.applyThreshold")}
                </Button>
              </div>
            )}
            <table className="w-full text-left text-[12px]">
              <thead>
                <tr className="text-muted">
                  <th className="border-b border-grid py-1.5 pr-3 font-semibold">{t("profile.match.colRange")}</th>
                  <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("profile.match.colApplied")}</th>
                  <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("profile.match.colInterview")}</th>
                  <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("profile.match.colRejected")}</th>
                  <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">{t("profile.match.colOffer")}</th>
                </tr>
              </thead>
              <tbody>
                {(funnel.scoreBuckets ?? []).map((b) => (
                  <tr key={b.label} className="border-b border-grid">
                    <td className="num py-1.5 pr-3">{b.label}</td>
                    <td className="num px-2 py-1.5 text-right">{b.applied}</td>
                    <td className="num px-2 py-1.5 text-right">{b.interviewOrOffer}</td>
                    <td className="num px-2 py-1.5 text-right">{b.rejected}</td>
                    <td className="num py-1.5 pl-2 text-right">{b.offer}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
        <p className="text-[12px] text-subtle">{t("profile.match.funnelMore")}</p>
      </div>

      <div className="flex items-center gap-3">
        <Button variant="primary" disabled={busy} onClick={save}>
          {busy ? t("profile.match.saving") : t("common.save")}
        </Button>
        {msg && <span className={msgError ? "selectable text-[12px] text-risk" : "text-[12px] text-muted"}>{msg}</span>}
      </div>
    </div>
  );
}
