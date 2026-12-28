import { useEffect, useState } from "react";
import { AlertCircle, ExternalLink, Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { formatDate, formatDateTime, relativeTime } from "../../lib/format";
import { label, stateLabels, typeLabels } from "../../lib/labels";
import { useT } from "../../i18n";

interface Props {
  jobId: number;
  open: boolean;
  onClose: () => void;
}

const historyKeys = ["saved", "preparing", "applied", "interview", "offer", "rejected"] as const;

function stateTone(state: string): BadgeTone {
  if (state === "rejected") return "danger";
  if (state === "offer" || state === "interview") return "success";
  if (state === "saved" || state === "preparing" || state === "applied") return "accent";
  return "neutral";
}

function nowISO(): string {
  return new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
}

/** Unsaved notes by company, kept when the dialog is closed by accident. */
const drafts = new Map<string, string>();

/** Company card: every job of the company in the pool, the user's history and notes. */
export function CompanyDialog({ jobId, open, onClose }: Props) {
  const t = useT();
  const historyRows = historyKeys.map((k) => [k, t(`insights.company.history.${k}`)] as const);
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
        setNotes(drafts.get(c.slug) ?? c.notes);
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
        if (drafts.get(card.slug)?.trim() === text) drafts.delete(card.slug);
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
    <Dialog open={open} title={card ? t("insights.company.titleNamed", { name: card.name }) : t("insights.company.title")} onClose={onClose} className="w-[680px]">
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
            {t("common.loading")}
          </div>
        )}
        {card && history && (
          <>
            <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
              <Badge tone="accent">{t("insights.company.openJobs", { count: card.open })}</Badge>
              <Badge tone="outline">{t("insights.company.total", { count: jobs.length })}</Badge>
              {historyRows
                .filter(([k]) => history[k] > 0)
                .map(([k, l]) => (
                  <Badge key={k} tone={k === "rejected" ? "danger" : k === "offer" ? "success" : "neutral"}>
                    {l}: {history[k]}
                  </Badge>
                ))}
              {card.website && (
                <Button size="sm" variant="ghost" className="ml-auto" onClick={() => openExternal(card.website)}>
                  <ExternalLink size={12} />
                  {t("insights.company.careerPage")}
                </Button>
              )}
            </div>
            <section>
              <div className="mb-1 flex flex-wrap items-baseline gap-2">
                <h3 className="text-[13px] font-bold">{t("insights.company.process.title")}</h3>
                <span className="text-[12px] text-subtle">{t("insights.company.process.hint")}</span>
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
                <span className="text-muted">{t("insights.company.outcomes.title")}</span>
                <Badge tone="accent">{t("insights.company.outcomes.applied", { n: outcomes.applied })}</Badge>
                <Badge tone="accent">{t("insights.company.outcomes.interview", { n: outcomes.interview })}</Badge>
                <Badge tone="success">{t("insights.company.outcomes.offer", { n: outcomes.offer })}</Badge>
                <Badge tone="danger">{t("insights.company.outcomes.rejected", { n: outcomes.rejected })}</Badge>
              </div>
            </section>
            <section>
              <h3 className="mb-1 text-[13px] font-bold">{t("insights.company.jobs.title")}</h3>
              <ul className="border-t border-grid text-[13px]">
                {jobs.map((j) => (
                  <li key={j.id} className={"flex items-center gap-2 border-b border-grid px-2 py-1.5" + (j.id === jobId ? " bg-selected" : "")}>
                    <span className="flex min-w-0 flex-1 gap-3 truncate">
                      <span className="truncate">{j.title}</span>
                      {j.city && <span className="shrink-0 text-muted">{j.city}</span>}
                      <span className="shrink-0 text-muted">{label(typeLabels, j.employmentType)}</span>
                    </span>
                    {j.matchStatus === "ranked" && <Badge tone="outline">{Math.round(j.matchScore)}</Badge>}
                    {j.closed && <Badge tone="danger">{t("insights.company.jobs.closed")}</Badge>}
                    {j.userState !== "new" && <Badge tone={j.userState === "rejected" ? "danger" : "accent"}>{label(stateLabels, j.userState)}</Badge>}
                    <span className="shrink-0 text-[12px] text-subtle">{formatDate(j.firstSeenAt)}</span>
                  </li>
                ))}
              </ul>
            </section>
            <section>
              <div className="mb-1 flex flex-wrap items-baseline gap-2">
                <h3 className="text-[13px] font-bold">{t("insights.company.moves.title")}</h3>
                <span className="text-[12px] text-subtle">{t("insights.company.moves.hint")}</span>
              </div>
              {transitions.length === 0 ? (
                <p className="text-[12px] text-muted">{t("insights.company.moves.none")}</p>
              ) : (
                <ul className="border-t border-grid text-[13px]">
                  {transitions.map((tx, i) => (
                    <li key={`${tx.jobId}-${tx.at}-${i}`} className="flex items-center gap-2 border-b border-grid px-2 py-1.5">
                      <span className="min-w-0 flex-1 truncate">{tx.jobTitle}</span>
                      <Badge tone={stateTone(tx.from)}>{label(stateLabels, tx.from)}</Badge>
                      <span className="text-muted">→</span>
                      <Badge tone={stateTone(tx.to)}>{label(stateLabels, tx.to)}</Badge>
                      <span className="shrink-0 text-[12px] text-subtle" title={formatDateTime(tx.at)}>
                        {formatDate(tx.at)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section>
              <h3 className="mb-1 text-[13px] font-bold">{t("insights.company.notes.title")}</h3>
              <TextArea
                rows={4}
                value={notes}
                placeholder={t("insights.company.notes.placeholder")}
                onChange={(e) => {
                  setNotes(e.target.value);
                  drafts.set(card.slug, e.target.value);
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
                  {t("insights.company.notes.save")}
                </Button>
                <span className="text-[12px] text-subtle">{t("insights.company.notes.shortcut")}</span>
                {savedAt && <span className="text-[12px] text-success">{t("common.saved")}</span>}
              </div>
              <p className="mt-1 text-[12px] text-subtle">
                {card.notesUpdatedAt
                  ? t("insights.company.notes.updated", { date: formatDateTime(card.notesUpdatedAt), ago: relativeTime(card.notesUpdatedAt) })
                  : t("insights.company.notes.none")}{" "}
                {t("insights.company.notes.usedInPrep")}
              </p>
              {card.sourceNotes && (
                <p className="mt-2 text-[12px] whitespace-pre-wrap text-muted selectable">
                  {t("insights.company.notes.ofSource", { name: card.name })} {card.sourceNotes}
                </p>
              )}
              {card.mergedNotes && (
                <p className="mt-2 text-[12px] whitespace-pre-wrap text-muted selectable">
                  {t("insights.company.notes.ofMerged")} {card.mergedNotes}
                </p>
              )}
            </section>
          </>
        )}
      </div>
    </Dialog>
  );
}
