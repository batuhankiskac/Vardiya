import { useCallback, useEffect, useState } from "react";
import { Download, FolderOpen, RotateCcw, Trash2, Upload, Wand2 } from "lucide-react";
import { DataService, type DataInfo, type ImportPreview } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { emitCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { formatDateTime } from "../../lib/format";
import { toast } from "../../lib/toast";
import { ExportJobsCSV, GetAutoBackupInfo, SetAutoBackupHours } from "../../../bindings/github.com/batuhankiskac/vardiya/services/dataservice";
import type { AutoBackupInfo } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";

function mb(n: number): string {
  return (n / (1024 * 1024)).toLocaleString("tr-TR", { maximumFractionDigits: 1 }) + " MB";
}

function Row({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-4 border-b border-grid py-2.5 last:border-0">
      <div className="min-w-0 flex-1">
        <div className="text-[13px] font-semibold">{title}</div>
        <div className="truncate text-[12px] text-subtle" title={hint}>
          {hint}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-2">{children}</div>
    </div>
  );
}

type Pending = { kind: "import" | "reset"; preBackup: string } | null;

/**
 * Settings → Veri: backup export/import, data folder, database reset. Import
 * and reset are staged and take effect when the app is reopened; both take an
 * automatic backup first. API keys are never part of a backup.
 */
export function DataSection() {
  const [info, setInfo] = useState<DataInfo | null>(null);
  const [auto, setAuto] = useState<AutoBackupInfo | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [resetStep, setResetStep] = useState<0 | 1 | 2>(0);
  const [resetText, setResetText] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState<Pending>(null);

  const load = useCallback(() => {
    DataService.Info()
      .then(setInfo)
      .catch(() => {});
    GetAutoBackupInfo()
      .then(setAuto)
      .catch(() => {});
  }, []);
  useEffect(load, [load]);

  const run = async (name: string, fn: () => Promise<void>) => {
    setBusy(name);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy("");
      load();
    }
  };

  const exportAll = () =>
    run("export", async () => {
      const r = await DataService.ExportBackup();
      if (!r.path) return;
      toast(
        `Yedek kaydedildi (${mb(r.bytes)}, ${r.jobs.toLocaleString("tr-TR")} ilan${r.hasProfile ? ", profil" : ""}${r.applications ? `, ${r.applications} başvuru dosyası` : ""}).`,
        "success",
      );
    });

  const exportCsv = () =>
    run("csv", async () => {
      const r = await ExportJobsCSV();
      if (!r.path) return;
      toast(`${r.jobs.toLocaleString("tr-TR")} ilan CSV olarak kaydedildi (${r.bytes.toLocaleString("tr-TR")} bayt).`, "success");
    });

  const changeAutoHours = (v: string) =>
    run("auto", async () => {
      await SetAutoBackupHours(Number(v));
      toast(Number(v) === 0 ? "Otomatik yedek kapatıldı." : `Otomatik yedek ${v === "24" ? "günlük" : "haftalık"} olarak ayarlandı.`, "success");
    });

  const pick = () =>
    run("pick", async () => {
      const p = await DataService.PickImport();
      if (p.path) setPreview(p);
    });

  const confirmImport = () =>
    run("import", async () => {
      if (!preview) return;
      const r = await DataService.ApplyImport(preview.path);
      setPreview(null);
      setPending({ kind: "import", preBackup: r.preBackup });
    });

  const closeReset = () => {
    setResetStep(0);
    setResetText("");
  };

  const doReset = () =>
    run("reset", async () => {
      const r = await DataService.ResetDB();
      closeReset();
      setPending({ kind: "reset", preBackup: r.preBackup });
    });

  return (
    <section className="mt-6">
      <h2 className="text-[18px] font-bold">Veri</h2>
      <p className="mt-0.5 mb-2 text-[12px] text-muted">
        Yedek: veritabanı kopyası, profile.yaml ve başvuru dosyaları tek zip'te. API anahtarları işletim sistemi anahtarlığında durur ve yedeğe girmez; yeni
        bilgisayarda anahtarları yeniden girmen gerekir.
      </p>
      {error && <div className="mb-2 text-[13px] text-risk">{error}</div>}

      {pending && (
        <div className="mb-3 border-l-2 border-warning bg-warning/8 px-4 py-3 text-[13px] leading-relaxed">
          <div className="font-semibold">{pending.kind === "import" ? "Yedek içe aktarılmaya hazır." : "Veritabanı sıfırlanmaya hazır."}</div>
          <div className="mt-0.5 text-muted">
            Değişiklik uygulamayı kapatıp yeniden açtığında uygulanır. Önceki verinin otomatik yedeği: <span className="selectable break-all">{pending.preBackup}</span>
          </div>
          <div className="mt-2 flex gap-2">
            <Button size="sm" variant="primary" onClick={() => DataService.Quit()}>
              Uygulamayı şimdi kapat
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                DataService.CancelPending()
                  .then(() => setPending(null))
                  .catch((e) => setError(errText(e)))
              }
            >
              Vazgeç
            </Button>
          </div>
        </div>
      )}

      <div className="border-y border-grid">
        <Row title="Dışa aktar" hint="Tüm veriyi bir zip dosyasına kaydet (kaydetme penceresi açılır).">
          <Button variant="outline" disabled={busy !== ""} onClick={exportAll}>
            <Download size={13} /> Yedek al…
          </Button>
        </Row>
        <Row title="İçe aktar" hint="Daha önce alınan bir yedeği geri yükle. Önce otomatik yedek alınır, sonra onay istenir.">
          <Button variant="outline" disabled={busy !== ""} onClick={pick}>
            <Upload size={13} /> Yedekten yükle…
          </Button>
        </Row>
        <Row title="CSV dışa aktar" hint="Tüm ilanlar (notlar ve eşleştirme puanı dahil) UTF-8 CSV olarak kaydedilir; Excel uyumluluğu için BOM eklenir.">
          <Button variant="outline" disabled={busy !== ""} onClick={exportCsv}>
            <Download size={13} /> İlanları CSV olarak dışa aktar…
          </Button>
        </Row>
        <Row
          title="Otomatik yedek"
          hint={
            auto
              ? `Son otomatik yedek: ${auto.last ? formatDateTime(auto.last) : "henüz yok"}. Yedekler Veri klasöründeki backups/ altına auto-*.zip olarak yazılır; API anahtarları yedeğe girmez ve son 10 otomatik yedek saklanır.`
              : "Yedekler Veri klasöründeki backups/ altına auto-*.zip olarak yazılır; API anahtarları yedeğe girmez ve son 10 otomatik yedek saklanır."
          }
        >
          <Select
            className="w-[120px]"
            value={String(auto?.hours ?? 0)}
            disabled={busy !== ""}
            onValueChange={changeAutoHours}
            options={[
              { value: "0", label: "Kapalı" },
              { value: "24", label: "Günlük" },
              { value: "168", label: "Haftalık" },
            ]}
          />
        </Row>
        <Row title="Veri klasörü" hint={info?.dir ?? ""}>
          <Button variant="outline" onClick={() => DataService.OpenDataFolder().catch((e) => setError(errText(e)))}>
            <FolderOpen size={13} /> Aç
          </Button>
        </Row>
        <Row title="Otomatik yedekler" hint={info && (info.backups ?? []).length > 0 ? `${(info.backups ?? []).length} adet (içe aktarma/sıfırlama/planlı yedekler)` : "Henüz yok"}>
          <Button variant="outline" onClick={() => DataService.OpenBackupsFolder().catch((e) => setError(errText(e)))}>
            <FolderOpen size={13} /> Aç
          </Button>
        </Row>
        <Row title="Kurulum sihirbazı" hint="Sağlayıcı, profil ve tercih adımlarını yeniden çalıştır.">
          <Button variant="outline" onClick={() => emitCommand("open-onboarding")}>
            <Wand2 size={13} /> Yeniden aç
          </Button>
        </Row>
        <Row title="Veritabanını sıfırla" hint="İlanlar, kayıtlı görünümler, sağlayıcılar ve ayarlar silinir; profil ve başvuru dosyaları kalır. Önce otomatik yedek alınır.">
          <Button variant="danger" disabled={busy !== ""} onClick={() => setResetStep(1)}>
            <Trash2 size={13} /> Sıfırla…
          </Button>
        </Row>
      </div>

      <Dialog open={preview !== null} title="Yedeği geri yükle" onClose={() => setPreview(null)} className="w-[460px]">
        {preview && (
          <div className="text-[13px]">
            <p>Bu yedek şu an kullandığın verinin yerine geçecek:</p>
            <ul className="mt-2 space-y-0.5 text-[13px] text-muted">
              <li>Alınma zamanı: {preview.createdAt ? new Date(preview.createdAt).toLocaleString("tr-TR") : "bilinmiyor"}</li>
              <li>İlan: {preview.jobs.toLocaleString("tr-TR")}</li>
              <li>Profil: {preview.hasProfile ? "var" : "yok (mevcut profilin kalır)"}</li>
              <li>Başvuru dosyası: {preview.applications}</li>
              <li>Boyut: {mb(preview.bytes)}</li>
            </ul>
            <p className="mt-3 text-[12px] text-muted">Önce mevcut verinin otomatik yedeği alınır. Geri yükleme uygulamayı yeniden açtığında tamamlanır.</p>
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={() => setPreview(null)}>
                Vazgeç
              </Button>
              <Button variant="primary" disabled={busy !== ""} onClick={confirmImport}>
                <RotateCcw size={13} /> Geri yükle
              </Button>
            </div>
          </div>
        )}
      </Dialog>

      <Dialog open={resetStep > 0} title="Veritabanını sıfırla" onClose={closeReset} className="w-[460px]">
        {resetStep === 1 && (
          <div className="text-[13px]">
            <p>
              Tüm ilanlar, kayıtlı görünümler, sağlayıcı ayarları ve yönlendirme silinecek. İşlem uygulama yeniden açıldığında uygulanır; öncesinde otomatik yedek
              alınır.
            </p>
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={closeReset}>
                Vazgeç
              </Button>
              <Button variant="danger" onClick={() => setResetStep(2)}>
                Devam
              </Button>
            </div>
          </div>
        )}
        {resetStep === 2 && (
          <div className="text-[13px]">
            <p>
              Emin olmak için <span className="font-semibold">SIFIRLA</span> yaz.
            </p>
            <Input
              className="mt-2"
              autoFocus
              value={resetText}
              onChange={(e) => setResetText(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && resetText === "SIFIRLA" && doReset()}
            />
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={closeReset}>
                Vazgeç
              </Button>
              <Button variant="danger" disabled={resetText !== "SIFIRLA" || busy !== ""} onClick={doReset}>
                Veritabanını sıfırla
              </Button>
            </div>
          </div>
        )}
      </Dialog>
    </section>
  );
}
