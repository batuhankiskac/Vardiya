import { useCallback, useEffect, useState } from "react";
import { FileUp, Loader2, Mail, Server } from "lucide-react";
import { EmailService, emailimport, type EmailAddSummary, type EmailPreview } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { label, sourceLabels } from "../../lib/labels";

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

/**
 * "E-posta ile ekle": job-alert e-mails (LinkedIn, Kariyer.net, Youthall,
 * Indeed, Glassdoor) are read from dropped .eml/.mbox files, pasted text or a
 * read-only IMAP folder. Nothing is added before the user ticks jobs in the
 * preview.
 */
export function EmailImportDialog({ open, onClose, onAdded }: Props) {
  const [tab, setTab] = useState<"file" | "imap">("file");
  const [busy, setBusy] = useState<"" | "read" | "add">("");
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<EmailPreview | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [result, setResult] = useState<EmailAddSummary | null>(null);

  const reset = useCallback(() => {
    setPreview(null);
    setPicked(new Set());
    setResult(null);
    setError("");
  }, []);

  const close = () => {
    reset();
    onClose();
  };

  const show = (p: EmailPreview) => {
    if (p.cancelled) return;
    setPreview(p);
    setPicked(new Set((p.candidates ?? []).filter((c) => !c.exists).map((c) => c.key)));
    setError("");
  };

  const read = (job: Promise<EmailPreview>) => {
    setBusy("read");
    setError("");
    job.then(show)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(""));
  };

  const add = () => {
    if (!preview) return;
    const items = (preview.candidates ?? []).filter((c) => picked.has(c.key));
    if (items.length === 0) return;
    setBusy("add");
    setError("");
    EmailService.AddCandidates(items)
      .then((r) => {
        setResult(r);
        if (r.created > 0) onAdded();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(""));
  };

  const candidates = preview?.candidates ?? [];
  const selectable = candidates.filter((c) => !c.exists);

  return (
    <Dialog open={open} title="E-posta ile ekle" onClose={close} className="w-[760px]">
      {result ? (
        <ResultView result={result} onDone={close} />
      ) : (
        <div className="space-y-3">
          <div className="flex gap-1.5">
            <Button size="sm" variant="outline" active={tab === "file"} onClick={() => setTab("file")}>
              <FileUp size={12} />
              Dosya / yapıştır
            </Button>
            <Button size="sm" variant="outline" active={tab === "imap"} onClick={() => setTab("imap")}>
              <Server size={12} />
              IMAP
            </Button>
          </div>

          {tab === "file" ? (
            <FileTab busy={busy === "read"} onRead={read} onError={setError} />
          ) : (
            <ImapTab busy={busy === "read"} onRead={read} onError={setError} />
          )}

          {error && <div className="selectable text-[12px] text-danger">{error}</div>}

          {preview && (
            <div className="space-y-2">
              <div className="flex flex-wrap items-center gap-2 text-[12px] text-muted">
                <span>
                  {preview.messages} e-posta okundu, {candidates.length} ilan bulundu
                  {preview.skipped > 0 && `, ${preview.skipped} büyük e-posta atlandı`}.
                </span>
                {preview.more && <span className="text-warning">Daha fazla yeni e-posta var; tekrar kontrol et.</span>}
                {selectable.length > 0 && (
                  <button
                    type="button"
                    className="ml-auto cursor-default text-accent hover:underline"
                    onClick={() => setPicked(picked.size === selectable.length ? new Set() : new Set(selectable.map((c) => c.key)))}
                  >
                    {picked.size === selectable.length ? "Seçimi kaldır" : "Tümünü seç"}
                  </button>
                )}
              </div>
              {candidates.length === 0 ? (
                <p className="rounded-md border border-border px-3 py-4 text-center text-[12.5px] text-subtle">
                  Bu e-postalarda tanınan bir ilan bağlantısı bulunamadı. Desteklenenler: LinkedIn, Kariyer.net, Youthall, Indeed, Glassdoor.
                </p>
              ) : (
                <ul className="scroll-thin max-h-[300px] divide-y divide-border/60 overflow-auto rounded-md border border-border">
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
                <span className="text-[11.5px] text-subtle">
                  LinkedIn, Indeed ve Glassdoor sayfaları indirilmez: yalnızca e-postadaki bilgiler ve bağlantı saklanır.
                </span>
                <div className="flex gap-2">
                  <Button variant="ghost" onClick={close}>
                    Vazgeç
                  </Button>
                  <Button variant="primary" disabled={busy !== "" || picked.size === 0} onClick={add}>
                    {busy === "add" && <Loader2 size={13} className="animate-spin" />}
                    Seçilenleri ekle ({picked.size})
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
  return (
    <li className={cn("flex items-center gap-2 px-2.5 py-1.5", c.exists && "opacity-60")}>
      <input type="checkbox" className="shrink-0" checked={checked} disabled={c.exists} onChange={(e) => onChange(e.target.checked)} aria-label={c.title || c.url} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-[13px] font-medium">{c.title || c.url}</div>
        <div className="truncate text-[12px] text-muted">{[c.company, c.location].filter(Boolean).join(" · ") || "Şirket/konum e-postada yok"}</div>
      </div>
      <Badge tone="outline">{label(sourceLabels, c.source)}</Badge>
      {c.fetchPage && !c.exists && <Badge tone="neutral" title="Ekleyince ilan sayfası (robots.txt'e uyularak) indirilir">sayfa indirilir</Badge>}
      {c.exists && <Badge tone="success">Havuzda</Badge>}
    </li>
  );
}

function FileTab({ busy, onRead, onError }: { busy: boolean; onRead: (p: Promise<EmailPreview>) => void; onError: (m: string) => void }) {
  const [text, setText] = useState("");
  const [over, setOver] = useState(false);

  const readFiles = async (files: File[]) => {
    const ok = files.filter((f) => f.size <= MAX_FILE);
    if (ok.length === 0) return onError("Dosya 32 MB sınırını aşıyor (Dosya seç düğmesi 64 MB'a kadar okur).");
    onRead(Promise.all(ok.map(fileToBase64)).then((b) => EmailService.ParseFiles(b)));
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
          "flex flex-col items-center gap-1.5 rounded-md border border-dashed px-4 py-5 text-center text-[12.5px] text-muted",
          over ? "border-accent bg-accent-soft" : "border-border",
        )}
      >
        <Mail size={18} className="text-subtle" />
        <span>.eml veya .mbox dosyalarını buraya bırak (Gmail, Apple Mail, Outlook'tan dışa aktarılmış)</span>
        <Button size="sm" variant="outline" disabled={busy} onClick={() => onRead(EmailService.PickFiles())}>
          <FileUp size={12} />
          Dosya seç…
        </Button>
      </div>
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={5}
        spellCheck={false}
        placeholder="Ya da e-postanın tamamını (kaynağı) ya da yalnızca metnini buraya yapıştır…"
        className="selectable w-full resize-y rounded-md border border-border bg-elevated px-2 py-1.5 text-[12.5px] text-fg outline-none placeholder:text-subtle focus:border-accent focus:ring-2 focus:ring-accent/20"
      />
      <div className="flex justify-end">
        <Button variant="outline" disabled={busy || !text.trim()} onClick={() => onRead(EmailService.ParseText(text))}>
          {busy && <Loader2 size={13} className="animate-spin" />}
          Oku
        </Button>
      </div>
    </div>
  );
}

function ImapTab({ busy, onRead, onError }: { busy: boolean; onRead: (p: Promise<EmailPreview>) => void; onError: (m: string) => void }) {
  const [cfg, setCfg] = useState<emailimport.IMAPConfig | null>(null);
  const [hasPw, setHasPw] = useState(false);
  const [lastCheck, setLastCheck] = useState("");
  const [password, setPassword] = useState("");
  const [senders, setSenders] = useState("");
  const [saved, setSaved] = useState("");

  useEffect(() => {
    EmailService.GetIMAP()
      .then((s) => {
        setCfg(s.config);
        setSenders((s.config.senders ?? []).join(", "));
        setHasPw(s.hasPassword);
        setLastCheck(s.lastCheck);
      })
      .catch((e) => onError(errText(e)));
  }, [onError]);

  if (!cfg) return <div className="text-[12px] text-subtle">Yükleniyor…</div>;
  const set = (patch: Partial<emailimport.IMAPConfig>) => setCfg({ ...cfg, ...patch } as emailimport.IMAPConfig);

  const current = (): emailimport.IMAPConfig => ({ ...cfg, senders: senders.split(",").map((s) => s.trim()).filter(Boolean) });

  const save = async (): Promise<boolean> => {
    try {
      await EmailService.SaveIMAP(current(), password, false);
      if (password) setHasPw(true);
      setPassword("");
      setSaved("Kaydedildi");
      setTimeout(() => setSaved(""), 3000);
      return true;
    } catch (e) {
      onError(errText(e));
      return false;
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
        Vardiya posta kutunu yalnızca okur: ileti silmez, okundu işaretlemez, taşımaz. Gmail/Outlook için normal şifren değil, "uygulama şifresi" gerekir; şifre işletim sisteminin anahtar
        zincirinde saklanır. Yalnızca son kontrolden sonra gelen e-postalar alınır (ilk kontrol: son 30 gün).
      </p>
      <div className="grid grid-cols-[1fr_96px_140px] gap-2">
        <Field label="Sunucu">
          <Input value={cfg.host} onChange={(e) => set({ host: e.target.value })} placeholder="imap.gmail.com" spellCheck={false} />
        </Field>
        <Field label="Port">
          <Input type="number" value={cfg.port} onChange={(e) => set({ port: Number(e.target.value) })} />
        </Field>
        <Field label="Güvenlik">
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
        <Field label="Kullanıcı adı">
          <Input value={cfg.username} onChange={(e) => set({ username: e.target.value })} placeholder="ad@gmail.com" spellCheck={false} autoComplete="off" />
        </Field>
        <Field label="Uygulama şifresi">
          <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder={hasPw ? "Kayıtlı (değiştirmek için yaz)" : "Uygulama şifresi"} autoComplete="new-password" />
        </Field>
        <Field label="Klasör / etiket">
          <Input value={cfg.folder} onChange={(e) => set({ folder: e.target.value })} placeholder="INBOX" spellCheck={false} />
        </Field>
        <Field label="Gönderen filtresi (virgülle)">
          <Input value={senders} onChange={(e) => setSenders(e.target.value)} placeholder="boş: LinkedIn, Kariyer.net, Youthall, Indeed, Glassdoor" spellCheck={false} />
        </Field>
      </div>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11.5px] text-subtle">
          {saved || (lastCheck ? `Son kontrol: ${formatDate(lastCheck)}` : "Henüz kontrol edilmedi")}
          {hasPw && !saved && " · şifre kayıtlı"}
        </span>
        <div className="flex gap-2">
          <Button variant="ghost" disabled={busy} onClick={() => void save()}>
            Kaydet
          </Button>
          <Button variant="primary" disabled={busy || !cfg.host || !cfg.username} onClick={() => void check()}>
            {busy && <Loader2 size={13} className="animate-spin" />}
            Şimdi kontrol et
          </Button>
        </div>
      </div>
    </div>
  );
}

function Field({ label: text, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="text-[11px] text-subtle">{text}</span>
      {children}
    </label>
  );
}

function ResultView({ result, onDone }: { result: EmailAddSummary; onDone: () => void }) {
  const problems = (result.items ?? []).filter((i) => i.error || i.warning);
  return (
    <div className="space-y-3 text-[13px]">
      <ul className="list-disc space-y-0.5 pl-4 text-[12.5px]">
        <li>{result.created} ilan havuza eklendi</li>
        {result.existing > 0 && <li>{result.existing} ilan zaten havuzdaydı</li>}
        {result.failed > 0 && <li className="text-danger">{result.failed} ilan eklenemedi</li>}
      </ul>
      {problems.length > 0 && (
        <ul className="selectable scroll-thin max-h-[160px] space-y-1 overflow-auto text-[12px] text-muted">
          {problems.map((i) => (
            <li key={i.key} className={i.error ? "text-danger" : "text-warning"}>
              {i.key}: {i.error || i.warning}
            </li>
          ))}
        </ul>
      )}
      <div className="flex justify-end">
        <Button variant="primary" onClick={onDone}>
          Tamam
        </Button>
      </div>
    </div>
  );
}
