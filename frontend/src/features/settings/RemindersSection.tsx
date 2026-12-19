import { useCallback, useEffect, useState } from "react";
import { RemindService, remind, type PermissionInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Badge } from "../../components/ui/badge";
import { BackgroundSetting } from "../tracker/BackgroundSetting";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";

const defaults: remind.Config = { interview: true, deadline: true, followUp: true, quietOn: true, quietStart: "22:00", quietEnd: "08:00" };

const kinds: Array<{ key: "interview" | "deadline" | "followUp"; title: string; hint: string }> = [
  { key: "interview", title: "Mülakat ve sonraki adım", hint: "Takipte \"Ne zaman\" girdiğin zaman: 1 gün ve 1 saat önce." },
  { key: "deadline", title: "Son başvuru tarihi", hint: "Kaydedilen ve hazırlanan ilanlar için: 3 gün ve 1 gün önce." },
  { key: "followUp", title: "Başvuru takibi", hint: "Başvurudan 7 ve 14 gün sonra yanıt yoksa, günü gelince bir kez." },
];

/** Settings → Hatırlatmalar: per-kind switches, quiet hours, notification permission and a test button. */
export function RemindersSection() {
  const [cfg, setCfg] = useState<remind.Config>(defaults);
  const [perm, setPerm] = useState<PermissionInfo | null>(null);
  const [error, setError] = useState("");

  const loadPerm = useCallback(() => {
    RemindService.Permission()
      .then(setPerm)
      .catch(() => {});
  }, []);
  useEffect(() => {
    RemindService.Config()
      .then(setCfg)
      .catch((e) => setError(errText(e)));
    loadPerm();
  }, [loadPerm]);

  const save = (next: remind.Config) => {
    const prev = cfg;
    setCfg(next);
    setError("");
    RemindService.SaveConfig(next).catch((e) => {
      setCfg(prev);
      setError(errText(e));
    });
  };

  return (
    <div className="border-y border-grid">
      {kinds.map((k) => (
        <label key={k.key} className="flex cursor-default items-start gap-2 border-b border-grid py-3 text-[13px]">
          <input type="checkbox" className="mt-0.5" checked={cfg[k.key]} onChange={(e) => save({ ...cfg, [k.key]: e.target.checked })} />
          <span>
            {k.title}
            <span className="block text-[12px] text-muted">{k.hint}</span>
          </span>
        </label>
      ))}

      <div className="border-b border-grid py-3 text-[13px]">
        <label className="flex cursor-default items-start gap-2">
          <input type="checkbox" className="mt-0.5" checked={cfg.quietOn} onChange={(e) => save({ ...cfg, quietOn: e.target.checked })} />
          <span>
            Sessiz saatler
            <span className="block text-[12px] text-muted">Bu saatlerde bildirim gelmez; hatırlatma silinmez, sessiz saat bitince gelir.</span>
          </span>
        </label>
        {cfg.quietOn && (
          <div className="mt-2 flex items-center gap-2 pl-6 text-[12px] text-muted">
            <Input
              type="time"
              className="w-[110px]"
              value={cfg.quietStart}
              onChange={(e) => e.target.value && save({ ...cfg, quietStart: e.target.value })}
              aria-label="Sessiz saat başlangıcı"
            />
            <span>ile</span>
            <Input
              type="time"
              className="w-[110px]"
              value={cfg.quietEnd}
              onChange={(e) => e.target.value && save({ ...cfg, quietEnd: e.target.value })}
              aria-label="Sessiz saat bitişi"
            />
            <span>arası</span>
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-3 border-b border-grid py-3 text-[13px]">
        <span className="font-semibold">Bildirim izni</span>
        {perm &&
          (!perm.supported ? <Badge tone="outline">Desteklenmiyor</Badge> : perm.granted ? <Badge tone="success">Verildi</Badge> : <Badge tone="warning">Yok</Badge>)}
        {perm?.supported && !perm.granted && (
          <Button
            variant="outline"
            onClick={() =>
              RemindService.RequestPermission()
                .then(setPerm)
                .catch((e) => {
                  setError(errText(e));
                  loadPerm();
                })
            }
          >
            İzin iste
          </Button>
        )}
        <Button
          variant="outline"
          onClick={() =>
            RemindService.SendTest().then(
              () => {
                setError("");
                toast("Deneme bildirimi gönderildi");
              },
              (e) => setError(errText(e)),
            )
          }
        >
          Deneme bildirimi gönder
        </Button>
        {perm && <span className="min-w-0 basis-full text-[12px] text-muted">{perm.message}</span>}
      </div>
      {error && <div className="py-2 text-[12px] text-risk selectable">{error}</div>}
      <BackgroundSetting />
    </div>
  );
}
