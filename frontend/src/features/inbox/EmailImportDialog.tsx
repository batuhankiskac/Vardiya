import { useCallback, useEffect, useRef, useState } from "react";
import { FileUp, Loader2, Mail } from "lucide-react";
import { EmailService, emailimport, type EmailAddSummary, type EmailPreview } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Tabs } from "../../components/ui/tabs";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { confirmAction } from "../../lib/confirm";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { formatDate } from "../../lib/format";
import { label, sourceLabels } from "../../lib/labels";
import { useT } from "../../i18n";

interface Props {
  open: boolean;
  onClose: () => void;
  /** Jobs were added: the inbox list refetches. */
  onAdded: () => void;
}

const MAX_FILE = 32 * 1024 * 1024;

async function fileToBase64(f: File): Promise<string> {
  const bytes = new Uint8Array(await f.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}

/** Adds the jobs of next to prev; a job that both have is listed once. */
function mergePreviews(prev: EmailPreview, next: EmailPreview): EmailPreview {
  const have = new Set((prev.candidates ?? []).map((c) => c.key));
  return {
    ...next,
    messages: prev.messages + next.messages,
    skipped: prev.skipped + next.skipped,
    candidates: [...(prev.candidates ?? []), ...(next.candidates ?? []).filter((c) => !have.has(c.key))],
  } as EmailPreview;
}

/**
 * "Add from email": job-alert e-mails (LinkedIn, Kariyer.net, Youthall,
 * Indeed, Glassdoor) are read from dropped .eml/.mbox files, pasted text or a
 * read-only IMAP folder. Nothing is added before the user ticks jobs in the
 * preview.
 */
export function EmailImportDialog({ open, onClose, onAdded }: Props) {
  const t = useT();
  const [tab, setTab] = useState<"file" | "imap">("file");
  const [busy, setBusy] = useState<"" | "read" | "add">("");
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<EmailPreview | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [result, setResult] = useState<EmailAddSummary | null>(null);
  const [text, setText] = useState(""); // pasted mail; survives a look at the other tab
  // A mailbox check that ended after the dialog was closed: the mailbox position
  // has moved on, so this is the only time these jobs are offered.
  const [late, setLate] = useState<EmailPreview | null>(null);
  const unticked = useRef(new Set<string>()); // jobs of it the user took out
  const fromMailbox = useRef(false); // the preview has jobs of a mailbox check
  const [seenImap, setSeenImap] = useState(false); // keeps the settings typed there while the other tab shows
  const req = useLatestRequest(); // ignores the result of a cancelled request

  const reset = useCallback(() => {
    fromMailbox.current = false;
    setPreview(null);
    setPicked(new Set());
    setResult(null);
    setError("");
  }, []);

  // Escape or a click beside the dialog may be an accident: jobs of a mailbox
  // check come only once, so they are shown again. "Cancel" drops them.
  const dismiss = () => {
    if (fromMailbox.current && preview && !result && busy !== "add" && (preview.candidates ?? []).length > 0) {
      for (const c of preview.candidates ?? []) if (picked.has(c.key)) unticked.current.delete(c.key);
        else unticked.current.add(c.key);
      setLate((l) => (l ? mergePreviews(l, preview) : preview));
    }
    close();
  };

  const close = () => {
    req.invalidate();
    setBusy("");
    setText("");
    setSeenImap(tab === "imap");
    reset();
    onClose();
  };

  const show = (p: EmailPreview, mailbox = false, without = new Set<string>()) => {
    if (p.cancelled) return;
    // The mailbox position has moved on: the next read adds to these jobs.
    const prev = fromMailbox.current ? preview : null;
    const have = new Set((prev?.candidates ?? []).map((c) => c.key));
    const fresh = (p.candidates ?? []).filter((c) => !c.exists && !have.has(c.key) && !without.has(c.key)).map((c) => c.key);
    setPreview(prev ? { ...mergePreviews(prev, p), more: mailbox ? p.more : prev.more } : p);
    setPicked((cur) => new Set([...(prev ? cur : []), ...fresh]));
    fromMailbox.current = mailbox || prev !== null;
    setError("");
  };

  useEffect(() => {
    if (!open || !late || preview || result || busy) return;
    show(late, true, unticked.current);
    unticked.current = new Set();
    setLate(null);
  }, [open, late, preview, result, busy]);

  const readMailbox = (job: Promise<EmailPreview>) => {
    const my = req.version() + 1; // this check's number once read() claims it
    read(job, true);
    job.then((p) => my !== req.version() && (p.candidates ?? []).length > 0 && setLate((l) => (l ? mergePreviews(l, p) : p))).catch(() => {});
  };

  const read = (job: Promise<EmailPreview>, mailbox = false) => {
    const isLatest = req.begin();
    setBusy("read");
    setError("");
    job.then((p) => isLatest() && show(p, mailbox))
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(""));
  };

  const add = () => {
    if (!preview) return;
    const items = (preview.candidates ?? []).filter((c) => picked.has(c.key));
    if (items.length === 0) return;
    const isLatest = req.begin();
    setBusy("add");
    setError("");
    EmailService.AddCandidates(items)
      .then((r) => {
        if (r.created > 0) onAdded();
        if (isLatest()) setResult(r);
      })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(""));
  };

  const candidates = preview?.candidates ?? [];
  const selectable = candidates.filter((c) => !c.exists);

  return (
    <Dialog open={open} title={t("inbox.email.title")} onClose={dismiss} className="w-[760px]">
      {result ? (
        <ResultView result={result} candidates={candidates} onDone={close} />
      ) : (
        <div className="space-y-3">
          <Tabs
            value={tab}
            onChange={(id) => {
              setTab(id);
              if (id === "imap") setSeenImap(true);
            }}
            items={[
              { id: "file", label: t("inbox.email.tabFile") },
              { id: "imap", label: t("inbox.email.tabImap") },
            ]}
          />

          {tab === "file" && (
            <FileTab text={text} setText={setText} busy={busy === "read"} onRead={(p) => read(p)} onError={setError} />
          )}
          {(seenImap || tab === "imap") && (
            <div hidden={tab !== "imap"}>
              <ImapTab busy={busy === "read"} onRead={readMailbox} onError={setError} />
            </div>
          )}

          {error && <div className="selectable text-[13px] text-risk">{error}</div>}

          {preview && (
            <div className="space-y-2">
              <div className="flex flex-wrap items-center gap-2 text-[12px] text-muted">
                <span>
                  {t("inbox.email.summary", {
                    read: t("inbox.email.emailsRead", { count: preview.messages }),
                    found: t("inbox.email.jobsFound", { count: candidates.length }),
                    skipped: preview.skipped > 0 ? t("inbox.email.skipped", { count: preview.skipped }) : "",
                  })}
                </span>
                {preview.more && <span className="text-warning">{t("inbox.email.more")}</span>}
                {selectable.length > 0 && (
                  <button
                    type="button"
                    className="ml-auto cursor-default rounded-sm font-semibold text-lacivert hover:underline"
                    onClick={() => setPicked(picked.size === selectable.length ? new Set() : new Set(selectable.map((c) => c.key)))}
                  >
                    {picked.size === selectable.length ? t("inbox.email.deselect") : t("inbox.email.selectAll")}
                  </button>
                )}
              </div>
              {candidates.length === 0 ? (
                <p className="border-y border-grid py-4 text-[13px] text-muted">
                  {t("inbox.email.noneFound")}
                </p>
              ) : (
                <ul className="scroll-thin max-h-[300px] divide-y divide-grid overflow-auto border-y border-grid">
                  {candidates.map((c) => (
                    <CandidateRow
                      key={c.key}
                      c={c}
                      checked={picked.has(c.key)}
                      onChange={(on) => {
                        const next = new Set(picked);
                        if (on) next.add(c.key);
                        else next.delete(c.key);
                        setPicked(next);
                      }}
                    />
                  ))}
                </ul>
              )}
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12px] text-subtle">
                  {t("inbox.email.noDownload")}
                </span>
                <div className="flex gap-2">
                  <Button variant="ghost" onClick={close}>
                    {t("common.cancel")}
                  </Button>
                  <Button variant="primary" disabled={busy !== "" || picked.size === 0} onClick={add}>
                    {busy === "add" && <Loader2 size={13} className="animate-spin" />}
                    {t("inbox.email.addSelected", { n: picked.size })}
                  </Button>
                </div>
              </div>
            </div>
          )}
        </div>
      )}
    </Dialog>
  );
}

function CandidateRow({ c, checked, onChange }: { c: emailimport.Candidate; checked: boolean; onChange: (on: boolean) => void }) {
  const t = useT();
  return (
    <li className={cn("flex items-center gap-2 px-2.5 py-1.5", c.exists && "text-muted")}>
      <input type="checkbox" className="shrink-0" checked={checked} disabled={c.exists} onChange={(e) => onChange(e.target.checked)} aria-label={c.title || c.url} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-[13px] font-semibold">{c.title || c.url}</div>
        <div className="truncate text-[12px] text-muted">{[c.company, c.location].filter(Boolean).join(", ") || t("inbox.email.noCompany")}</div>
      </div>
      <Badge tone="outline">{label(sourceLabels, c.source)}</Badge>
      {c.fetchPage && !c.exists && <Badge tone="neutral" title={t("inbox.email.pageFetchedTitle")}>{t("inbox.email.pageFetched")}</Badge>}
      {c.exists && <Badge tone="success">{t("inbox.email.inPool")}</Badge>}
    </li>
  );
}

function FileTab({ text, setText, busy, onRead, onError }: { text: string; setText: (s: string) => void; busy: boolean; onRead: (p: Promise<EmailPreview>) => void; onError: (m: string) => void }) {
  const t = useT();
  const [over, setOver] = useState(false);
  const [tooBig, setTooBig] = useState<string[]>([]); // files left out of the last drop

  const read = (p: Promise<EmailPreview>) => {
    setTooBig([]);
    onRead(p);
  };

  const readFiles = async (files: File[]) => {
    const ok = files.filter((f) => f.size <= MAX_FILE);
    if (ok.length === 0) return onError(t("inbox.email.tooBig"));
    read(Promise.all(ok.map(fileToBase64)).then((b) => EmailService.ParseFiles(b)));
    setTooBig(files.filter((f) => f.size > MAX_FILE).map((f) => f.name));
  };

  return (
    <div className="space-y-2.5">
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(e) => {
          e.preventDefault();
          setOver(false);
          void readFiles(Array.from(e.dataTransfer.files));
        }}
        className={cn(
          "flex flex-col items-center gap-1.5 rounded-sm border border-dashed px-4 py-5 text-center text-[13px] text-muted",
          over ? "border-accent bg-accent-soft" : "border-border",
        )}
      >
        <Mail size={18} className="text-subtle" />
        <span>{t("inbox.email.drop")}</span>
        <Button size="sm" variant="outline" disabled={busy} onClick={() => read(EmailService.PickFiles())}>
          <FileUp size={12} />
          {t("inbox.email.pickFile")}
        </Button>
      </div>
      {tooBig.length > 0 && (
        <div className="text-[13px] text-warning">
          {tooBig.join(", ")}: {t("inbox.email.tooBig")}
        </div>
      )}
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={5}
        spellCheck={false}
        placeholder={t("inbox.email.pastePlaceholder")}
        className="selectable w-full resize-y rounded-sm border border-grid-strong/70 bg-field px-2 py-1.5 text-[13px] text-fg placeholder:text-subtle focus:border-lacivert"
      />
      <div className="flex justify-end">
        <Button variant="outline" disabled={busy || !text.trim()} onClick={() => read(EmailService.ParseText(text))}>
          {busy && <Loader2 size={13} className="animate-spin" />}
          {t("inbox.email.read")}
        </Button>
      </div>
    </div>
  );
}

function ImapTab({ busy, onRead, onError }: { busy: boolean; onRead: (p: Promise<EmailPreview>) => void; onError: (m: string) => void }) {
  const t = useT();
  const [cfg, setCfg] = useState<emailimport.IMAPConfig | null>(null);
  const [hasPw, setHasPw] = useState(false);
  const [configured, setConfigured] = useState(false);
  const [lastCheck, setLastCheck] = useState("");
  const [password, setPassword] = useState("");
  const [senders, setSenders] = useState("");
  // Whether the "saved" confirmation is showing (the text itself is translated at render time).
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    EmailService.GetIMAP()
      .then((s) => {
        setCfg(s.config);
        setSenders((s.config.senders ?? []).join(", "));
        setHasPw(s.hasPassword);
        setConfigured(s.configured);
        setLastCheck(s.lastCheck);
      })
      .catch((e) => onError(errText(e)));
  }, [onError]);

  if (!cfg) return <div className="text-[12px] text-subtle">{t("common.loading")}</div>;
  const set = (patch: Partial<emailimport.IMAPConfig>) => setCfg({ ...cfg, ...patch } as emailimport.IMAPConfig);

  const current = (): emailimport.IMAPConfig => ({ ...cfg, senders: senders.split(",").map((s) => s.trim()).filter(Boolean) });

  const save = async (): Promise<boolean> => {
    try {
      await EmailService.SaveIMAP(current(), password, false);
      onError("");
      setPassword("");
      // The password belongs to its server: after a change of the host it is gone.
      setHasPw((await EmailService.GetIMAP()).hasPassword);
      setConfigured(true);
      setSaved(true);
      setTimeout(() => setSaved(false), 3000);
      return true;
    } catch (e) {
      onError(errText(e));
      return false;
    }
  };

  const remove = async () => {
    if (!(await confirmAction(t("inbox.email.confirmRemoveMailbox"), t("inbox.email.removeMailbox")))) return;
    try {
      await EmailService.RemoveIMAP();
      const s = await EmailService.GetIMAP();
      onError("");
      setCfg(s.config);
      setSenders("");
      setPassword("");
      setHasPw(s.hasPassword);
      setLastCheck(s.lastCheck);
      setConfigured(s.configured);
      setSaved(false);
    } catch (e) {
      onError(errText(e));
    }
  };

  const check = async () => {
    if (!(await save())) return;
    onRead(
      EmailService.CheckIMAP().then((p) => {
        EmailService.GetIMAP().then((s) => setLastCheck(s.lastCheck)).catch(() => {});
        return p;
      }),
    );
  };

  return (
    <div className="space-y-2.5">
      <p className="text-[12px] text-muted">
        {t("inbox.email.imapHint")}
      </p>
      <div className="grid grid-cols-[1fr_96px_140px] gap-2">
        <Field label={t("inbox.email.host")}>
          <Input value={cfg.host} onChange={(e) => set({ host: e.target.value })} placeholder="imap.gmail.com" spellCheck={false} />
        </Field>
        <Field label={t("inbox.email.port")}>
          <Input type="number" value={cfg.port} onChange={(e) => set({ port: Math.round(Number(e.target.value)) })} />
        </Field>
        <Field label={t("inbox.email.security")}>
          <Select
            value={cfg.security}
            onValueChange={(v) => set({ security: v, port: v === "starttls" ? 143 : 993 })}
            options={[
              { value: "tls", label: "TLS (993)" },
              { value: "starttls", label: "STARTTLS (143)" },
            ]}
          />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <Field label={t("inbox.email.username")}>
          <Input value={cfg.username} onChange={(e) => set({ username: e.target.value })} placeholder="ad@gmail.com" spellCheck={false} autoComplete="off" />
        </Field>
        <Field label={t("inbox.email.password")}>
          <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder={hasPw ? t("inbox.email.passwordSaved") : t("inbox.email.password")} autoComplete="new-password" />
        </Field>
        <Field label={t("inbox.email.folder")}>
          <Input value={cfg.folder} onChange={(e) => set({ folder: e.target.value })} placeholder="INBOX" spellCheck={false} />
        </Field>
        <Field label={t("inbox.email.senders")}>
          <Input value={senders} onChange={(e) => setSenders(e.target.value)} placeholder={t("inbox.email.sendersPlaceholder")} spellCheck={false} />
        </Field>
      </div>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12px] text-subtle">
          {saved ? t("common.saved") : lastCheck ? t("inbox.email.lastCheck", { date: formatDate(lastCheck) }) : t("inbox.email.neverChecked")}
          {hasPw && !saved && <span className="ml-3">{t("inbox.email.passwordSavedNote")}</span>}
        </span>
        <div className="flex gap-2">
          {configured && (
            <Button variant="ghost" disabled={busy} onClick={() => void remove()}>
              {t("inbox.email.removeMailbox")}
            </Button>
          )}
          <Button variant="ghost" disabled={busy} onClick={() => void save()}>
            {t("common.save")}
          </Button>
          <Button variant="primary" disabled={busy || !cfg.host || !cfg.username} onClick={() => void check()}>
            {busy && <Loader2 size={13} className="animate-spin" />}
            {t("inbox.email.checkNow")}
          </Button>
        </div>
      </div>
    </div>
  );
}

function Field({ label: text, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="text-[12px] text-subtle">{text}</span>
      {children}
    </label>
  );
}

function ResultView({ result, candidates, onDone }: { result: EmailAddSummary; candidates: NonNullable<EmailPreview["candidates"]>; onDone: () => void }) {
  const t = useT();
  const name = (key: string) => {
    const c = candidates.find((x) => x.key === key);
    return [c?.title, c?.company].filter(Boolean).join(", ") || key;
  };
  const problems = (result.items ?? []).filter((i) => i.error || i.warning);
  return (
    <div className="space-y-3 text-[13px]">
      <ul className="list-disc space-y-0.5 pl-4 text-[13px]">
        <li>{t("inbox.email.resultCreated", { count: result.created })}</li>
        {result.existing > 0 && <li>{t("inbox.email.resultExisting", { count: result.existing })}</li>}
        {result.failed > 0 && <li className="text-risk">{t("inbox.email.resultFailed", { count: result.failed })}</li>}
      </ul>
      {problems.length > 0 && (
        <ul className="selectable scroll-thin max-h-[160px] space-y-1 overflow-auto text-[12px] text-muted">
          {problems.map((i) => (
            <li key={i.key} className={i.error ? "text-risk" : "text-warning"}>
              {name(i.key)}: {i.error || i.warning}
            </li>
          ))}
        </ul>
      )}
      <div className="flex justify-end">
        <Button variant="primary" onClick={onDone}>
          {t("inbox.email.done")}
        </Button>
      </div>
    </div>
  );
}
