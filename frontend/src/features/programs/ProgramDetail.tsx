import { useEffect, useState } from "react";
import { Bell, BellOff, ExternalLink, RefreshCw, Trash2, X } from "lucide-react";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { dragStyle, isMac, noDragStyle } from "../../lib/platform";
import { toast } from "../../lib/toast";
import { openExternal } from "../inbox/JobDetail";
import { ProgramsService, typeLabels, type ProgramView } from "./api";
import { dayLabel } from "./dates";
import { EligibilityBadge, StatusBadge, windowText } from "./ListView";

const leadOptions = [7, 14, 21, 30, 60].map((d) => ({ value: String(d), label: `${d} gün önce hatırlat` }));

/** Side panel: facts, window, tracking controls and the "Açıldı mı?" check. */
export function ProgramDetail({ it, onClose, onChanged }: { it: ProgramView; onClose: () => void; onChanged: () => void }) {
  const p = it.program;
  const year = it.window.year || new Date().getFullYear();
  const [lead, setLead] = useState(String(it.tracking.leadDays || 14));
  const [open, setOpen] = useState(it.window.confidence === "verified" ? it.window.open : "");
  const [close, setClose] = useState(it.window.confidence === "verified" ? it.window.close : "");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setLead(String(it.tracking.leadDays || 14));
    setOpen(it.window.confidence === "verified" ? it.window.open : "");
    setClose(it.window.confidence === "verified" ? it.window.close : "");
  }, [it.program.id, it.tracking.leadDays, it.window.open, it.window.close, it.window.confidence]);

  const run = (fn: () => Promise<unknown>, ok?: string) => {
    setBusy(true);
    fn()
      .then(() => ok && toast(ok, "success"))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => {
        setBusy(false);
        onChanged();
      });
  };

  return (
    <aside className="flex w-[360px] shrink-0 flex-col border-l border-border bg-panel">
      <div className={cn("flex shrink-0 items-start gap-2 px-4 pb-2", isMac ? "min-h-12 pt-3" : "min-h-10 pt-2")} style={dragStyle}>
        <div className="min-w-0 flex-1" style={noDragStyle}>
          <div className="truncate text-[12px] text-muted">{p.company}</div>
          <div className="text-[14px] leading-snug font-semibold">{p.name}</div>
        </div>
        <Button size="icon" variant="ghost" style={noDragStyle} onClick={onClose} title="Kapat">
          <X size={14} />
        </Button>
      </div>
      <ScrollArea className="flex-1">
        <div className="space-y-4 px-4 pt-2 pb-6 text-[13px]">
          <div className="flex flex-wrap gap-1.5">
            <Badge tone="outline">{typeLabels[p.type] ?? p.type}</Badge>
            <StatusBadge it={it} />
            <EligibilityBadge it={it} />
            {p.source === "youthall" && <Badge tone="outline">Youthall</Badge>}
            {p.source === "user" && <Badge tone="outline">Eklediğin</Badge>}
          </div>

          <section>
            <h3 className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Başvuru dönemi</h3>
            <div>{windowText(it)}</div>
            {it.window.confidence !== "verified" && it.window.source && (
              <p className="mt-0.5 text-[12px] text-muted">Kaynak: {it.window.source}. Resmi duyuru çıkınca kesin tarihi aşağıdan gir.</p>
            )}
            <div className="mt-2 flex items-center gap-2">
              <Input type="date" value={open} onChange={(e) => setOpen(e.target.value)} aria-label="Açılış" className="w-[140px]" />
              <span className="text-muted">–</span>
              <Input type="date" value={close} onChange={(e) => setClose(e.target.value)} aria-label="Son başvuru" className="w-[140px]" />
            </div>
            <div className="mt-1.5 flex gap-2">
              <Button size="sm" variant="outline" disabled={busy || (!open && !close && it.window.confidence !== "verified")} onClick={() => run(() => ProgramsService.SetWindow(p.id, year, open, close), "Tarih kaydedildi")}>
                {open || close ? `${year} tarihini kaydet` : `${year} tarihini sil`}
              </Button>
            </div>
          </section>

          <section className="space-y-1">
            <h3 className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Koşullar</h3>
            {p.location && <div>Yer: {p.location}</div>}
            {p.classes && p.classes.length > 0 && <div>Sınıf: {p.classes.join(", ")}{p.newGradOk ? " ve yeni mezun" : ""}</div>}
            {(!p.classes || p.classes.length === 0) && p.newGradOk && <div>Yeni mezunlara açık</div>}
            {p.departments && p.departments.length > 0 && <div>Bölüm: {p.departments.join(", ")}</div>}
            {p.minGpa > 0 && <div>En az ortalama: {p.minGpa}</div>}
            <ul className="list-disc pl-4 text-[12px] text-muted">
              {(it.eligibility.reasons ?? []).map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
            {p.notes && <p className="text-[12px] text-muted">{p.notes}</p>}
          </section>

          <section className="space-y-2">
            <h3 className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Takip</h3>
            {it.tracking.tracked ? (
              <>
                <Select value={lead} onValueChange={setLead} options={leadOptions} />
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => run(() => ProgramsService.Track(p.id, Number(lead)), "Hatırlatma güncellendi")}>
                    Güncelle
                  </Button>
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => run(() => ProgramsService.Untrack(p.id))}>
                    <BellOff size={13} /> Takibi bırak
                  </Button>
                  <Button size="sm" variant="outline" disabled={busy || !p.url} onClick={() => run(() => ProgramsService.CheckNow(p.id), "Sayfa kontrol edildi")}>
                    <RefreshCw size={13} className={busy ? "animate-spin" : ""} /> Açıldı mı?
                  </Button>
                </div>
                {it.tracking.checkedAt && <p className="text-[12px] text-muted">Son kontrol: {dayLabel(it.tracking.checkedAt.slice(0, 10), true)}</p>}
                {it.tracking.status === "open" && it.tracking.applyUrl && (
                  <Button size="sm" variant="primary" onClick={() => openExternal(it.tracking.applyUrl)}>
                    Başvuruya git <ExternalLink size={12} />
                  </Button>
                )}
              </>
            ) : (
              <>
                <Select value={lead} onValueChange={setLead} options={leadOptions} />
                <Button size="sm" variant="primary" disabled={busy} onClick={() => run(() => ProgramsService.Track(p.id, Number(lead)), "Takip ediliyor")}>
                  <Bell size={13} /> Takip et
                </Button>
                <p className="text-[12px] text-muted">Açılışa az kala, açılınca ve kapanmadan önce bildirim gelir. Sayfa günde en fazla bir kez kontrol edilir.</p>
              </>
            )}
          </section>

          <div className="flex flex-wrap gap-2">
            {p.url && (
              <Button size="sm" variant="outline" onClick={() => openExternal(p.url)}>
                Program sayfası <ExternalLink size={12} />
              </Button>
            )}
            {p.source !== "seed" && (
              <Button
                size="sm"
                variant="danger"
                disabled={busy}
                onClick={() => run(() => ProgramsService.Delete(p.id).then(onClose))}
              >
                <Trash2 size={13} /> Sil
              </Button>
            )}
          </div>
        </div>
      </ScrollArea>
    </aside>
  );
}
