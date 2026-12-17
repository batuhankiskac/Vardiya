import { useEffect, useState } from "react";
import { Loader2, Target, X } from "lucide-react";
import { MatchService, model, type MatchStatus } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { errText } from "../../lib/errors";
import { useCommand } from "../../lib/commands";

interface Props {
  filter: model.JobFilter;
  setFilter: (f: model.JobFilter) => void;
  progress: model.MatchProgress;
  selectedId: number | null;
  onOpenProfile: () => void;
  /** Called after a run was started or finished so the list refetches. */
  onChanged: () => void;
}

/**
 * Matching controls of the inbox: run on the filtered list or the selected
 * job (with a confirmation that states what is sent to the provider), the
 * "Sadece bana uygun" quick filter, progress, and the stale-profile banner.
 */
export function MatchBar({ filter, setFilter, progress, selectedId, onOpenProfile, onChanged }: Props) {
  const [status, setStatus] = useState<MatchStatus | null>(null);
  const [confirm, setConfirm] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);

  // Refresh the counts when a run ends or the profile might have changed.
  useEffect(() => {
    if (!progress.active) MatchService.Status().then(setStatus).catch(() => {});
  }, [progress.active, progress.summary]);

  const report = (t: string) => {
    setMsg(t);
    setTimeout(() => setMsg(""), 7000);
  };

  const ask = () => {
    setBusy(true);
    MatchService.CountFiltered(filter)
      .then((n) => (n === 0 ? report("Listede ilan yok") : setConfirm(n)))
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const run = (force: boolean) => {
    setConfirm(null);
    setBusy(true);
    MatchService.StartFiltered(filter, force)
      .then(() => onChanged())
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const runSelected = () => {
    if (selectedId == null) return;
    setBusy(true);
    MatchService.Start([selectedId], true, true)
      .then(() => onChanged())
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const noProfile = status && !status.hasProfile;
  // Palette: "Eşleştir" runs the same confirm flow as the button.
  useCommand("match-filtered", () => (noProfile ? report("Eşleştirmek için önce profilini doldur") : ask()));
  const threshold = status?.settings.threshold ?? 60;
  const topN = status?.settings.topN ?? 40;

  return (
    <div className="shrink-0 border-b border-grid bg-paper px-3 py-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <Button size="sm" variant="outline" disabled={busy || progress.active || !!noProfile} onClick={ask} title="Listedeki ilanları profile göre eşleştir">
          <Target size={12} />
          Eşleştir
        </Button>
        <Button size="sm" variant="outline" disabled={busy || progress.active || selectedId == null || !!noProfile} onClick={runSelected} title="Seçili ilanı LLM ile puanla (sert filtreye takılsa da)">
          <Target size={12} />
          Seçiliyi puanla
        </Button>
        {progress.active && (
          <>
            <span className="flex items-center gap-1.5 text-[12px] text-muted tabular-nums">
              <Loader2 size={11} className="animate-spin" />
              {progress.phase === "rerank" ? `Puanlanıyor ${progress.reranked}/${progress.toRerank}` : progress.phase === "prefilter" ? "Ön eleme…" : "Filtreleniyor…"}
            </span>
            <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => MatchService.Cancel()} title="Durdur">
              <X size={12} />
            </Button>
          </>
        )}
      </div>
      {noProfile && (
        <div className="mt-1.5 text-[13px] text-muted">
          Eşleştirmek için önce{" "}
          <button type="button" className="cursor-default rounded-sm font-semibold text-lacivert hover:underline" onClick={onOpenProfile}>
            profilini doldur
          </button>
          .
        </div>
      )}
      {status && status.stale > 0 && !progress.active && (
        <div className="mt-1.5 flex flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1 text-[13px]">
          <span>Profil değişti: {status.stale} sonuç eski.</span>
          <Button size="sm" variant="primary" disabled={busy} onClick={ask}>
            Yeniden eşleştir
          </Button>
        </div>
      )}
      {confirm !== null && (
        <div className="mt-1.5 flex flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>
            {confirm.toLocaleString("tr-TR")} ilan elenip ön elemeden geçirilecek (yerel, ücretsiz); en iyi {topN} aday seçili sağlayıcıyla puanlanacak (kota/maliyet kullanır).
          </span>
          <Button size="sm" variant="primary" onClick={() => run(false)}>
            Onayla
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(null)}>
            Vazgeç
          </Button>
        </div>
      )}
      <div className="mt-0.5 flex flex-wrap items-center gap-x-3">
        <Checkbox
          checked={(filter.minScore ?? 0) > 0}
          onChange={(on) => setFilter({ ...filter, minScore: on ? threshold : 0 } as model.JobFilter)}
          label={`Sadece bana uygun (≥ ${threshold})`}
        />
        <Checkbox checked={!!filter.hideFilteredOut} onChange={(on) => setFilter({ ...filter, hideFilteredOut: on } as model.JobFilter)} label="Elenenleri gizle" />
      </div>
      {(msg || (!progress.active && progress.summary)) && <div className="px-1.5 pb-0.5 text-[12px] text-muted selectable">{msg || progress.summary}</div>}
      {!progress.active && progress.lastError && !msg && <div className="px-1.5 pb-0.5 text-[12px] text-risk selectable">{progress.lastError}</div>}
    </div>
  );
}
