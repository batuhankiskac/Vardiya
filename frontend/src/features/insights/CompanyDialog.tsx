import { useEffect, useState } from "react";
import { AlertCircle, ExternalLink, Loader2 } from "lucide-react";
import { InsightsService, SystemService, insights } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { errText } from "../../lib/errors";
import { formatDate, formatDateTime, relativeTime } from "../../lib/format";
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

function stateTone(state: string): BadgeTone {
  if (state === "rejected") return "danger";
  if (state === "offer" || state === "interview") return "success";
  if (state === "saved" || state === "preparing" || state === "applied") return "accent";
  return "neutral";
}

function nowISO(): string {
  return new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
}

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
    if (!card || saving) return;
    const text = notes.trim();
    setSaving(true);
    setError("");
    InsightsService.SaveCompanyNotes(card.slug, text)
      .then(() => {
        setCard((c) => (c ? { ...c, notes: text, notesUpdatedAt: text ? nowISO() : "" } : c));
        setSavedAt(true);
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setSaving(false));
  };

  const jobs = card?.jobs ?? [];
  const history = card?.history;
  const reached = card?.reached;
  const outcomes = card?.outcomes ?? { applied: 0, interview: 0, offer: 0, rejected: 0 };
  const transitions = card?.transitions ?? [];
  const notesDirty = !!card && notes.trim() !== card.notes;
  return (
    <Dialog open={open} title={card ? `Şirket: ${card.name}` : "Şirket"} onClose={onClose} className="w-[680px]">
      <div className="max-h-[68vh] space-y-3 overflow-y-auto pr-1">
        {error && (
          <div className="flex items-start gap-1.5 text-[13px] text-risk">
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
              <div className="mb-1 flex flex-wrap items-baseline gap-2">
                <h3 className="text-[13px] font-bold">Süreç özeti</h3>
                <span className="text-[12px] text-subtle">Aşamalara en az bir kez ulaşan ilan sayısı</span>
              </div>
              <div className="grid grid-cols-3 gap-1.5 sm:grid-cols-6">
                {historyRows.map(([k, l]) => (
                  <div key={k} className="rounded-sm border border-grid bg-paper px-2 py-1">
                    <div className="truncate text-[12px] text-muted">{l}</div>
                    <div className="text-[15px] leading-tight font-bold tabular-nums">{reached?.[k] ?? 0}</div>
                  </div>
                ))}
              </div>
              <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[12px]">
                <span className="text-muted">Sonuçlar:</span>
                <Badge tone="accent">Başvuru: {outcomes.applied}</Badge>
                <Badge tone="accent">Mülakat: {outcomes.interview}</Badge>
                <Badge tone="success">Teklif: {outcomes.offer}</Badge>
                <Badge tone="danger">Red: {outcomes.rejected}</Badge>
              </div>
            </section>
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
              <div className="mb-1 flex flex-wrap items-baseline gap-2">
                <h3 className="text-[13px] font-bold">Son hareketler</h3>
                <span className="text-[12px] text-subtle">Kaydedilen durum değişiklikleri</span>
              </div>
              {transitions.length === 0 ? (
                <p className="text-[12px] text-muted">Henüz kayıtlı durum değişikliği yok.</p>
              ) : (
                <ul className="border-t border-grid text-[13px]">
                  {transitions.map((t, i) => (
                    <li key={`${t.jobId}-${t.at}-${i}`} className="flex items-center gap-2 border-b border-grid px-2 py-1.5">
                      <span className="min-w-0 flex-1 truncate">{t.jobTitle}</span>
                      <Badge tone={stateTone(t.from)}>{label(stateLabels, t.from)}</Badge>
                      <span className="text-muted">→</span>
                      <Badge tone={stateTone(t.to)}>{label(stateLabels, t.to)}</Badge>
                      <span className="shrink-0 text-[12px] text-subtle" title={formatDateTime(t.at)}>
                        {formatDate(t.at)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section>
              <h3 className="mb-1 text-[13px] font-bold">Notlarım</h3>
              <TextArea
                rows={4}
                value={notes}
                placeholder="Bu şirket hakkında notların: kültür, tanıdıklar, mülakat deneyimi…"
                onChange={(e) => {
                  setNotes(e.target.value);
                  setSavedAt(false);
                }}
                onKeyDown={(e) => {
                  if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                    e.preventDefault();
                    if (!saving && notesDirty) saveNotes();
                  }
                }}
              />
              <div className="mt-1.5 flex flex-wrap items-center gap-2">
                <Button size="sm" variant="outline" disabled={saving || !notesDirty} onClick={saveNotes}>
                  {saving && <Loader2 size={12} className="animate-spin" />}
                  Notu kaydet
                </Button>
                <span className="text-[12px] text-subtle">Cmd/Ctrl + Enter ile kaydet</span>
                {savedAt && <span className="text-[12px] text-success">Kaydedildi</span>}
              </div>
              <p className="mt-1 text-[12px] text-subtle">
                {card.notesUpdatedAt
                  ? `Son güncelleme: ${formatDateTime(card.notesUpdatedAt)} (${relativeTime(card.notesUpdatedAt)})`
                  : "Henüz kayıtlı not yok."}{" "}
                Şirket notların mülakat hazırlığındaki sorulara eklenir.
              </p>
            </section>
          </>
        )}
      </div>
    </Dialog>
  );
}
