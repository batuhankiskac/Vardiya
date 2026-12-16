import { useEffect, useState, type MouseEvent } from "react";
import { EyeOff, ExternalLink, Send, Star, Eye } from "lucide-react";
import { JobService, SystemService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Kbd } from "../../components/ui/kbd";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { formatDate, relativeTime } from "../../lib/format";
import { countryLabel, label, remoteLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { dragStyle, headerClass } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { placeText } from "./JobList";

interface Props {
  jobId: number | null;
  /** Bumped by the parent after a state change so the detail refetches. */
  version: number;
  onSetState: (id: number, state: model.UserState) => void;
}

export function openExternal(url: string) {
  if (url) SystemService.OpenURL(url).catch((e) => console.error(e));
}

/**
 * Links inside the description must open in the system browser: letting the
 * webview navigate would replace the app with the remote page.
 */
function interceptLinks(e: MouseEvent<HTMLDivElement>) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  openExternal(a.getAttribute("href") ?? "");
}

export function JobDetail({ jobId, version, onSetState }: Props) {
  const [job, setJob] = useState<model.Job | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (jobId == null) {
      setJob(null);
      return;
    }
    let alive = true;
    JobService.GetJob(jobId)
      .then((j) => {
        if (!alive) return;
        setJob(j);
        setError("");
      })
      .catch((e) => alive && setError(String(e)));
    return () => {
      alive = false;
    };
  }, [jobId, version]);

  const header = <div className={cn("shrink-0", headerClass)} style={dragStyle} />;

  if (jobId == null || !job) {
    return (
      <div className="flex min-w-0 flex-1 flex-col bg-bg">
        {header}
        <div className="flex flex-1 flex-col items-center justify-center gap-2 text-[13px] text-subtle">
          {error ? (
            <span className="text-danger">{error}</span>
          ) : (
            <>
              <span>Ayrıntıları görmek için bir ilan seçin</span>
              <span className="flex items-center gap-1 text-[12px]">
                <Kbd>j</Kbd>
                <Kbd>k</Kbd> gezin · <Kbd>/</Kbd> ara
              </span>
            </>
          )}
        </div>
      </div>
    );
  }

  const saved = job.userState === "saved";
  const hidden = job.userState === "hidden";
  const extraPostings = (job.postings ?? []).filter((p) => p.url !== job.url);

  return (
    <div className="flex min-w-0 flex-1 flex-col bg-bg">
      {header}
      <ScrollArea className="flex-1">
        <div className="mx-auto max-w-[760px] px-6 pb-10">
          <div className="selectable">
            <div className="text-[12px] text-muted">
              <span className="font-medium text-fg/80">{job.company}</span>
              {job.department && <span> · {job.department}</span>}
            </div>
            <h1 className="mt-1 text-[19px] leading-snug font-semibold tracking-tight">{job.title}</h1>
            <div className="mt-1 text-[12.5px] text-muted">{placeText(job)}</div>
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-1.5">
            <Badge tone={job.employmentType === "internship" ? "accent" : job.employmentType === "new_grad" ? "success" : "neutral"}>
              {label(typeLabels, job.employmentType)}
            </Badge>
            <Badge tone={job.remote === "remote" ? "warning" : "outline"}>{label(remoteLabels, job.remote)}</Badge>
            {job.country && <Badge tone="outline">{countryLabel(job.country)}</Badge>}
            {job.seniority && job.seniority !== "intern" && <Badge tone="outline">{job.seniority}</Badge>}
            <Badge tone="outline">{label(sourceLabels, job.source)}</Badge>
            {job.closed && <Badge tone="danger">Kapandı</Badge>}
            {saved && <Badge tone="warning">Kaydedildi</Badge>}
            {hidden && <Badge tone="neutral">Gizlendi</Badge>}
          </div>

          <div className="mt-4 flex flex-wrap items-center gap-2">
            <Button variant="primary" onClick={() => openExternal(job.url)}>
              <ExternalLink size={14} />
              İlana git
            </Button>
            {job.applyUrl && job.applyUrl !== job.url && (
              <Button variant="outline" onClick={() => openExternal(job.applyUrl)}>
                <Send size={14} />
                Başvuru sayfası
              </Button>
            )}
            <Separator vertical className="mx-1 h-5" />
            <Button
              variant="outline"
              active={saved}
              onClick={() => onSetState(job.id, saved ? model.UserState.StateNew : model.UserState.StateSaved)}
              title="Kaydet (s)"
            >
              <Star size={14} className={cn(saved && "fill-current")} />
              {saved ? "Kaydedildi" : "Kaydet"}
            </Button>
            <Button
              variant="outline"
              active={hidden}
              onClick={() => onSetState(job.id, hidden ? model.UserState.StateNew : model.UserState.StateHidden)}
              title="Gizle (h)"
            >
              {hidden ? <Eye size={14} /> : <EyeOff size={14} />}
              {hidden ? "Göster" : "Gizle"}
            </Button>
          </div>

          <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[12px]">
            {job.postedAt && (
              <>
                <dt className="text-subtle">Yayın</dt>
                <dd>
                  {formatDate(job.postedAt)} <span className="text-subtle">({relativeTime(job.postedAt)})</span>
                </dd>
              </>
            )}
            <dt className="text-subtle">İlk görülme</dt>
            <dd>{formatDate(job.firstSeenAt)}</dd>
            {job.deadlineAt && (
              <>
                <dt className="text-subtle">Son başvuru</dt>
                <dd>{formatDate(job.deadlineAt)}</dd>
              </>
            )}
            {job.salaryText && (
              <>
                <dt className="text-subtle">Ücret</dt>
                <dd className="selectable">{job.salaryText}</dd>
              </>
            )}
          </dl>

          <Separator className="my-5" />

          {job.descriptionHtml ? (
            <div
              className="job-html selectable"
              onClick={interceptLinks}
              // Sanitized in Go (collect.SanitizeHTML): no scripts, styles, images or event handlers.
              dangerouslySetInnerHTML={{ __html: job.descriptionHtml }}
            />
          ) : (
            <p className="text-[13px] text-subtle">Bu ilan için açıklama yok. Ayrıntılar için ilana gidin.</p>
          )}

          {extraPostings.length > 0 && (
            <div className="mt-6">
              <h3 className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Aynı ilanın diğer bağlantıları</h3>
              <ul className="space-y-0.5 text-[12px]">
                {extraPostings.map((p) => (
                  <li key={p.source + p.sourceId}>
                    <button
                      type="button"
                      className={cn("text-accent hover:underline cursor-default", !p.active && "line-through opacity-60")}
                      onClick={() => openExternal(p.url)}
                    >
                      {p.url}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </ScrollArea>
    </div>
  );
}
