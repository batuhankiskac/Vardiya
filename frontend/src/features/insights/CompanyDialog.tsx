import { useEffect, useState } from "react";
import { AlertCircle, ExternalLink, Loader2 } from "lucide-react";
import { InsightsService, SystemService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { label, stateLabels, typeLabels } from "../../lib/labels";

interface Props {
  jobId: number;
  open: boolean;
  onClose: () => void;
}

const historyRows: Array<[keyof insights.CompanyHistory, string]> = [
  ["saved", "Kaydedilen"],
  ["preparing", "Hazırlanan"],
  ["applied", "Başvurulan"],
  ["interview", "Mülakat"],
  ["offer", "Teklif"],
  ["rejected", "Reddedilen"],
];

/** Company card: every job of the company in the pool, the user's history and notes. */
export function CompanyDialog({ jobId, open, onClose }: Props) {
  const [card, setCard] = useState<insights.CompanyCard | null>(null);
  const [notes, setNotes] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [savedAt, setSavedAt] = useState(false);

  useEffect(() => {
    if (!open) return;
    setCard(null);
    setError("");
    setSavedAt(false);
    InsightsService.CompanyCardForJob(jobId)
      .then((c) => {
        setCard(c);
        setNotes(c.notes);
      })
      .catch((e) => setError(errText(e)));
  }, [open, jobId]);

  const saveNotes = () => {
    if (!card) return;
    setSaving(true);
    InsightsService.SaveCompanyNotes(card.slug, notes.trim())
      .then(() => {
        setCard({ ...card, notes: notes.trim() });
        setSavedAt(true);
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setSaving(false));
  };

  const jobs = card?.jobs ?? [];
  const history = card?.history;
  return (
    <Dialog open={open} title={card ? `Şirket: ${card.name}` : "Şirket"} onClose={onClose} className="w-[680px]">
      <div className="max-h-[68vh] space-y-3 overflow-y-auto pr-1">
        {error && (
          <div className="flex items-start gap-1.5 text-[12px] text-danger">
            <AlertCircle size={13} className="mt-0.5 shrink-0" />
            <span className="selectable">{error}</span>
          </div>
        )}
        {!card && !error && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-subtle">
            <Loader2 size={14} className="animate-spin" />
            Yükleniyor…
          </div>
        )}
        {card && history && (
          <>
            <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
              <Badge tone="accent">{card.open} açık ilan</Badge>
              <Badge tone="outline">{jobs.length} toplam</Badge>
              {historyRows
                .filter(([k]) => history[k] > 0)
                .map(([k, l]) => (
                  <Badge key={k} tone={k === "rejected" ? "danger" : k === "offer" ? "success" : "neutral"}>
                    {l}: {history[k]}
                  </Badge>
                ))}
              {card.website && (
                <Button size="sm" variant="ghost" className="ml-auto" onClick={() => SystemService.OpenURL(card.website).catch(() => {})}>
                  <ExternalLink size={12} />
                  Kariyer sayfası
                </Button>
              )}
            </div>
            <section>
              <h3 className="mb-1 text-[13px] font-bold">Havuzdaki ilanları</h3>
              <ul className="border-t border-grid text-[13px]">
                {jobs.map((j) => (
                  <li key={j.id} className={"flex items-center gap-2 border-b border-grid px-2 py-1.5" + (j.id === jobId ? " bg-selected" : "")}>
                    <span className="flex min-w-0 flex-1 gap-3 truncate">
                      <span className="truncate">{j.title}</span>
                      {j.city && <span className="shrink-0 text-muted">{j.city}</span>}
                      <span className="shrink-0 text-muted">{label(typeLabels, j.employmentType)}</span>
                    </span>
                    {j.matchStatus === "ranked" && <Badge tone="outline">{Math.round(j.matchScore)}</Badge>}
                    {j.closed && <Badge tone="danger">Kapandı</Badge>}
                    {j.userState !== "new" && <Badge tone={j.userState === "rejected" ? "danger" : "accent"}>{label(stateLabels, j.userState)}</Badge>}
                    <span className="shrink-0 text-[12px] text-subtle">{formatDate(j.firstSeenAt)}</span>
                  </li>
                ))}
              </ul>
            </section>
            <section>
              <h3 className="mb-1 text-[13px] font-bold">Notlarım</h3>
              <TextArea rows={4} value={notes} placeholder="Bu şirket hakkında notların: kültür, tanıdıklar, mülakat deneyimi…" onChange={(e) => { setNotes(e.target.value); setSavedAt(false); }} />
              <div className="mt-1.5 flex items-center gap-2">
                <Button size="sm" variant="outline" disabled={saving || notes.trim() === card.notes} onClick={saveNotes}>
                  {saving && <Loader2 size={12} className="animate-spin" />}
                  Notu kaydet
                </Button>
                {savedAt && <span className="text-[12px] text-success">Kaydedildi</span>}
              </div>
            </section>
          </>
        )}
      </div>
    </Dialog>
  );
}
