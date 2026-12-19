import { useCallback, useEffect, useState } from "react";
import { Check, Download, Loader2, X } from "lucide-react";
import { AppService, ProfileService, SettingsService, SourceService, model, profile, type ProviderView, type SettingsSnapshot } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { RolePicker } from "../../components/RolePicker";
import { careerStageHints, careerStageLabels, seniorityLabels, seniorityOrder, typeLabels } from "../../lib/labels";
import { defaultSeniority, type Stage } from "../../lib/stage";
import { dragStyle, isMac } from "../../lib/platform";
import { ProviderForm } from "../settings/ProviderForm";
import { ImportDialog } from "../profile/ImportDialog";
import { TagsInput } from "../profile/fields";

const steps = ["Hoş geldin", "Yapay zekâ", "Profil", "Tercihler", "İlk çekme"] as const;
const typeOrder = ["internship", "new_grad", "full_time", "part_time", "contract"];
const stageOrder: Stage[] = ["student", "new_grad", "experienced", "career_change"];

const emptySnap: SettingsSnapshot = {
  providers: [],
  presets: [],
  clis: [],
  bulk: { providerId: "", model: "" },
  quality: { providerId: "", model: "" },
  subscriptionNotice: "",
};

interface Props {
  open: boolean;
  fetch: model.FetchProgress;
  /** Called when the wizard closes; changed = profile or providers were touched. */
  onClose: (changed: boolean) => void;
}

/**
 * First-run wizard. Every step can be skipped, the whole wizard can be
 * dismissed at any time, and closing it (finished or skipped) is persisted so
 * it does not return; Settings can reopen it.
 */
export function Onboarding({ open, fetch, onClose }: Props) {
  const [step, setStep] = useState(0);
  const [changed, setChanged] = useState(false);

  useEffect(() => {
    if (open) {
      setStep(0);
      setChanged(false);
    }
  }, [open]);

  const finish = useCallback(() => {
    AppService.SetOnboardingDone(true).catch(() => {});
    onClose(changed);
  }, [onClose, changed]);

  if (!open) return null;
  const last = step === steps.length - 1;
  const next = () => (last ? finish() : setStep(step + 1));

  return (
    <div className="anim-fade fixed inset-0 z-40 flex flex-col bg-sheet">
      <div className={cn("flex shrink-0 items-center justify-between px-5", isMac ? "h-12 pt-3" : "h-10")} style={dragStyle}>
        <div className="text-[15px] font-[750] tracking-tight">Vardiya kurulumu</div>
        <button type="button" onClick={finish} className="flex cursor-default items-center gap-1 rounded-sm text-[13px] text-muted hover:text-ink" style={{ "--wails-draggable": "no-drag" } as React.CSSProperties}>
          <X size={13} /> Sihirbazı kapat
        </button>
      </div>
      <div className="mx-auto flex w-full max-w-[680px] min-h-0 flex-1 flex-col px-6 pb-6">
        <ol className="mb-6 flex items-center gap-1">
          {steps.map((s, i) => (
            <li key={s} className="flex flex-1 flex-col gap-1">
              <div className={cn("h-1", i <= step ? "bg-lacivert" : "bg-grid")} />
              <span aria-current={i === step ? "step" : undefined} className={cn("text-[12px]", i === step ? "font-semibold text-ink" : "text-muted")}>
                {s}
              </span>
            </li>
          ))}
        </ol>
        <div className="min-h-0 flex-1 overflow-y-auto pr-1 scroll-thin">
          {step === 0 && <Welcome />}
          {step === 1 && <ProviderStep onChanged={() => setChanged(true)} />}
          {step === 2 && <ProfileStep onChanged={() => setChanged(true)} />}
          {step === 3 && <PrefsStep onChanged={() => setChanged(true)} />}
          {step === 4 && <FetchStep fetch={fetch} />}
        </div>
        <div className="mt-4 flex shrink-0 items-center justify-between border-t border-grid pt-3">
          <Button variant="ghost" disabled={step === 0} onClick={() => setStep(step - 1)}>
            Geri
          </Button>
          <div className="flex items-center gap-2">
            {!last && step > 0 && (
              <Button variant="ghost" onClick={next}>
                Bu adımı atla
              </Button>
            )}
            <Button variant="primary" onClick={next}>
              {step === 0 ? "Başla" : last ? "Bitir" : "Devam"}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-4 border-t border-grid pt-3">
      <h3 className="mb-1.5 text-[15px] font-bold">{title}</h3>
      {children}
    </section>
  );
}

function Welcome() {
  return (
    <div>
      <h1 className="text-[24px] leading-tight font-[750] tracking-tight">Vardiya'ya hoş geldin</h1>
      <p className="mt-2 max-w-[72ch] text-[15px] leading-[1.55] text-muted">
        İş ilanlarını şirketlerin ve ilan sitelerinin herkese açık sayfalarından tek bir yerel havuzda toplar, profiline göre sıralar ve her ilan için neden uygun olduğunu
        (ya da olmadığını) gösterir.
      </p>
      <div className="mt-4 border-l-2 border-lacivert bg-accent-soft px-4 py-3 text-[13px] leading-relaxed">
        <span className="font-semibold">Başvuruyu sen gönderirsin.</span> Vardiya hiçbir başvuruyu kendiliğinden göndermez, hiçbir formu doldurmaz; yalnız
        bulur, sıralar ve (ilerleyen sürümlerde) taslak hazırlar.
      </div>
      <ul className="mt-4 space-y-1.5 text-[13px] text-muted">
        <li>Tüm veri bu bilgisayarda kalır; API anahtarları yalnız işletim sisteminin anahtarlığında durur.</li>
        <li>Yapay zekâ kullanımı isteğe bağlıdır: önce abonelik CLI'larını ya da kendi API anahtarını bağlarsın.</li>
        <li>Her adım atlanabilir; sonradan Ayarlar'dan bu sihirbazı yeniden açabilirsin.</li>
      </ul>
    </div>
  );
}

function ProviderStep({ onChanged }: { onChanged: () => void }) {
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [adding, setAdding] = useState("");
  const [busy, setBusy] = useState("");
  const [note, setNote] = useState("");
  const [routed, setRouted] = useState("");

  const load = useCallback(
    () =>
      SettingsService.Snapshot()
        .then((s) => {
          setSnap({ ...s, providers: s.providers ?? [], presets: s.presets ?? [], clis: s.clis ?? [] });
          const r = s.bulk?.providerId || s.quality?.providerId;
          setRouted((s.providers ?? []).find((p) => p.id === r)?.name ?? "");
          return s;
        })
        .catch((e) => {
          setNote(errText(e));
          return emptySnap;
        }),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  const route = async (id: string, modelName: string) => {
    await SettingsService.SetRoute("bulk", id, modelName);
    await SettingsService.SetRoute("quality", id, modelName);
    onChanged();
    await load();
  };

  const useCli = async (preset: string) => {
    setBusy(preset);
    setNote("");
    try {
      let p: ProviderView | undefined = (await load()).providers?.find((x) => x.preset === preset);
      if (!p) {
        const pr = (snap.presets ?? []).find((x) => x.id === preset);
        if (!pr) throw new Error("Sağlayıcı bulunamadı");
        const saved = await SettingsService.SaveProvider({ id: "", name: pr.name, kind: pr.kind, preset: pr.id, baseUrl: "", model: pr.defaultModel, cliPath: "", maxConcurrency: 0 }, "");
        p = (await load()).providers?.find((x) => x.id === saved.id);
      }
      if (!p) throw new Error("Sağlayıcı eklenemedi");
      await route(p.id, p.model);
      const r = await SettingsService.TestProvider(p.id, p.model);
      setNote(r.ok ? `${p.name} hazır. ${r.message}` : `${p.name} seçildi ama deneme başarısız: ${r.message}`);
    } catch (e) {
      setNote(errText(e));
    } finally {
      setBusy("");
    }
  };

  const addPreset = (snap.presets ?? []).find((p) => p.id === adding);
  const cliPresets = (snap.clis ?? []).filter((c) => c.found);

  return (
    <div>
      <h2 className="text-[18px] font-bold">Yapay zekâ sağlayıcısı</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">
        İlan ayrıştırma, eşleştirme puanı ve CV içe aktarma bir dil modeli kullanır. Sağlayıcı olmadan da ilanlar toplanır ve aranır.
      </p>
      {routed && (
        <div className="mb-3 flex items-center gap-1.5 border-l-2 border-ok bg-ok/10 px-3 py-2 text-[13px] text-ok">
          <Check size={13} /> Seçili sağlayıcı: {routed}
        </div>
      )}
      <Card title="Aboneliğini kullan (önerilen)">
        <div className="mb-2 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
          <span className="font-semibold">Abonelik bildirimi:</span> {snap.subscriptionNotice}
        </div>
        {cliPresets.length === 0 ? (
          <p className="text-[13px] text-muted">Bu bilgisayarda Claude Code veya Mistral Vibe bulunamadı. Kurduysan uygulamayı yeniden aç; yoksa aşağıdan API anahtarı ekle.</p>
        ) : (
          cliPresets.map((c) => (
            <div key={c.binary} className="flex items-center gap-3 border-t border-grid py-2 first:border-0">
              <span className="w-[120px] text-[13px] font-semibold">{c.name}</span>
              <Badge tone="success">Kurulu</Badge>
              <span className="min-w-0 flex-1 truncate text-[12px] text-subtle" title={c.path}>
                {c.path}
              </span>
              <Button size="sm" variant="primary" disabled={busy !== ""} onClick={() => useCli(c.preset)}>
                {busy === c.preset ? <Loader2 size={12} className="animate-spin" /> : null}
                Bunu kullan
              </Button>
            </div>
          ))
        )}
      </Card>
      <Card title="Ya da API anahtarı ekle">
        <p className="mb-2 text-[12px] text-muted">Anahtar yalnız işletim sistemi anahtarlığına yazılır; Vardiya veritabanında ve yedeklerde yer almaz.</p>
        <Select
          className="w-[280px]"
          value={adding}
          onValueChange={setAdding}
          options={[{ value: "", label: "Sağlayıcı türü seç…" }, ...(snap.presets ?? []).filter((p) => !p.id.startsWith("cli_")).map((p) => ({ value: p.id, label: p.name }))]}
        />
        {addPreset && (
          <div className="mt-3">
            <ProviderForm
              key={addPreset.id}
              provider={null}
              preset={addPreset}
              notice={snap.subscriptionNotice}
              onSaved={async (id) => {
                const s = await load();
                const p = s.providers?.find((x) => x.id === id);
                if (p) await route(p.id, p.model).catch((e) => setNote(errText(e)));
              }}
              onDeleted={() => setAdding("")}
              onCancel={() => setAdding("")}
            />
          </div>
        )}
      </Card>
      {note && <div className="text-[13px] text-muted">{note}</div>}
    </div>
  );
}

function ProfileStep({ onChanged }: { onChanged: () => void }) {
  const [exists, setExists] = useState(false);
  const [hasRoute, setHasRoute] = useState(false);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  const refresh = useCallback(() => {
    ProfileService.Get()
      .then((d) => setExists(d.exists))
      .catch(() => {});
    SettingsService.Snapshot()
      .then((s) => setHasRoute(!!(s.quality?.providerId || s.bulk?.providerId)))
      .catch(() => {});
  }, []);
  useEffect(refresh, [refresh]);

  const loadExample = async () => {
    setBusy(true);
    try {
      const ex = await ProfileService.Example();
      const res = await ProfileService.Save(ex.profile!);
      setMsg(res.ok ? "Örnek profil kaydedildi (kurgusal kişi). Profil ekranından kendi bilgilerinle değiştir." : res.error || "Kaydedilemedi");
      if (res.ok) onChanged();
    } catch (e) {
      setMsg(errText(e));
    } finally {
      setBusy(false);
      refresh();
    }
  };

  return (
    <div>
      <h2 className="text-[18px] font-bold">Profilin</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">
        Eşleştirme için ana profile ihtiyaç var: eğitim, deneyim, beceriler, varsa ehliyet ve lisanslar. Vardiya yalnız profilinde yazanı kullanır, uydurmaz.
      </p>
      {exists && (
        <div className="mb-3 flex items-center gap-1.5 border-l-2 border-ok bg-ok/10 px-3 py-2 text-[13px] text-ok">
          <Check size={13} /> Profil dosyası var. Aşağıdaki seçenekler üzerine ekler/yazar; istersen bu adımı atla.
        </div>
      )}
      <Card title="CV metnini yapıştır">
        <p className="mb-2 text-[12px] text-muted">Seçili sağlayıcı CV'ni okuyup profil maddeleri önerir; her birini sen onaylarsın.</p>
        <Button variant="outline" disabled={!hasRoute} onClick={() => setImportOpen(true)}>
          <Download size={13} /> CV metninden içe aktar
        </Button>
        {!hasRoute && <span className="ml-2 text-[12px] text-subtle">Önce bir yapay zekâ sağlayıcısı seç.</span>}
      </Card>
      <Card title="Örnek profili yükle">
        <p className="mb-2 text-[12px] text-muted">Kurgusal bir kişinin profili; biçimi görmek ve eşleştirmeyi denemek için. Sonra kendi bilgilerinle değiştirirsin.</p>
        <Button variant="outline" disabled={busy} onClick={loadExample}>
          Örnek profili yükle
        </Button>
      </Card>
      <p className="text-[12px] text-subtle">Ya da atla ve profili sonra Profil ekranından elle doldur.</p>
      {msg && <div className="mt-2 text-[13px] text-muted">{msg}</div>}
      <ImportDialog
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onApplied={(res) => {
          setImportOpen(false);
          setMsg(res.ok ? "Profil güncellendi." : res.error || "Kaydedilemedi");
          if (res.ok) onChanged();
          refresh();
        }}
      />
    </div>
  );
}

function PrefsStep({ onChanged }: { onChanged: () => void }) {
  const [prefs, setPrefs] = useState<profile.Preferences | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    ProfileService.Get()
      .then((d) => setPrefs(d.profile?.preferences ?? null))
      .catch((e) => setMsg(errText(e)));
  }, []);

  if (!prefs) return <div className="text-[13px] text-muted">{msg || "Yükleniyor…"}</div>;
  const stage = (prefs.careerStage || "") as Stage | "";
  const studentLike = stage === "student" || stage === "new_grad";
  const toggle = (key: "seniorityLevels" | "employmentTypes", v: string, on: boolean) => {
    const cur = prefs[key] ?? [];
    setPrefs({ ...prefs, [key]: on ? [...cur, v] : cur.filter((x) => x !== v) });
  };
  const pickStage = (st: Stage) => setPrefs({ ...prefs, careerStage: st, seniorityLevels: defaultSeniority(st) });

  const save = async () => {
    setBusy(true);
    setMsg("");
    try {
      // Re-read so edits made in the previous step are not overwritten.
      const doc = await ProfileService.Get();
      const p = doc.profile!;
      p.preferences = { ...p.preferences, ...prefs };
      const res = await ProfileService.Save(p);
      setMsg(res.ok ? "Tercihler kaydedildi." : res.error || "Kaydedilemedi");
      if (res.ok) onChanged();
    } catch (e) {
      setMsg(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const types = typeOrder.filter((t) => studentLike || (t !== "internship" && t !== "new_grad") || (prefs.employmentTypes ?? []).includes(t));

  return (
    <div>
      <h2 className="text-[18px] font-bold">Ne arıyorsun?</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">Bunlar sert filtrelerde ve sıralamada kullanılır. İlan bir şey söylemiyorsa elenmez. Hepsi isteğe bağlıdır.</p>
      <Card title="Şu an neredesin?">
        <div className="grid grid-cols-2 gap-2">
          {stageOrder.map((st) => (
            <button
              key={st}
              type="button"
              aria-pressed={stage === st}
              onClick={() => pickStage(st)}
              className={cn(
                "cursor-default border px-3 py-2 text-left hover:bg-hover",
                stage === st ? "border-lacivert bg-accent-soft" : "border-grid",
              )}
            >
              <div className="text-[13px] font-semibold">{careerStageLabels[st]}</div>
              <div className="text-[12px] text-muted">{careerStageHints[st]}</div>
            </button>
          ))}
        </div>
      </Card>
      <Card title="Hangi alanlarda?">
        <RolePicker value={prefs.roleCategories ?? []} onChange={(v) => setPrefs({ ...prefs, roleCategories: v })} />
      </Card>
      <Card title="Hedef iş unvanları (isteğe bağlı)">
        <TagsInput value={prefs.targetRoles ?? []} onChange={(v) => setPrefs({ ...prefs, targetRoles: v })} placeholder="Hemşire, Muhasebe uzmanı, Satış danışmanı, Yazılım geliştirici (Enter ile ekle)" />
      </Card>
      <Card title="Şehirler">
        <TagsInput value={prefs.cities ?? []} onChange={(v) => setPrefs({ ...prefs, cities: v })} placeholder="Ankara, İzmir, Bursa… (Enter ile ekle)" />
        <div className="mt-2">
          <Checkbox checked={prefs.remoteOk} onChange={(on) => setPrefs({ ...prefs, remoteOk: on })} label="Uzaktan çalışmaya açığım" />
        </div>
      </Card>
      <div className="grid grid-cols-2 gap-3">
        <Card title="Kıdem düzeyi">
          {seniorityOrder.map((k) => (
            <Checkbox key={k} checked={(prefs.seniorityLevels ?? []).includes(k)} onChange={(on) => toggle("seniorityLevels", k, on)} label={seniorityLabels[k]} />
          ))}
        </Card>
        <Card title="Çalışma türü">
          {types.map((t) => (
            <Checkbox key={t} checked={(prefs.employmentTypes ?? []).includes(t)} onChange={(on) => toggle("employmentTypes", t, on)} label={typeLabels[t]} />
          ))}
        </Card>
      </div>
      <div className="flex items-center gap-3">
        <Button variant="primary" disabled={busy} onClick={save}>
          Tercihleri kaydet
        </Button>
        {msg && <span className="text-[13px] text-muted">{msg}</span>}
      </div>
    </div>
  );
}

function FetchStep({ fetch }: { fetch: model.FetchProgress }) {
  const [err, setErr] = useState("");
  const start = () => {
    setErr("");
    SourceService.FetchAll().catch((e) => setErr(errText(e)));
  };
  const pct = fetch.total > 0 ? Math.round((fetch.done / fetch.total) * 100) : 0;
  const finished = !fetch.running && fetch.finishedAt !== "" && fetch.total > 0;

  return (
    <div>
      <h2 className="text-[18px] font-bold">İlk çekme</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">
        Şirketlerin herkese açık iş panolarından ilanlar çekilir (nazikçe, sırayla). Birkaç dakika sürebilir; sihirbazı kapatsan da arka planda devam eder.
      </p>
      <Card title="Durum">
        {fetch.running ? (
          <div>
            <div className="mb-1.5 flex items-center gap-1.5 text-[13px]">
              <Loader2 size={13} className="animate-spin" />
              <span className="flex gap-3">
                <span>
                  {fetch.done}/{fetch.total} kaynak
                </span>
                <span>{fetch.newJobs.toLocaleString("tr-TR")} yeni ilan</span>
              </span>
            </div>
            <div className="h-1.5 overflow-hidden bg-grid">
              <div className="h-full bg-lacivert transition-[width]" style={{ width: `${pct}%` }} />
            </div>
          </div>
        ) : finished ? (
          <div className="flex items-center gap-1.5 text-[13px] text-ok">
            <Check size={13} /> Bitti: {fetch.newJobs.toLocaleString("tr-TR")} yeni ilan{fetch.failed > 0 ? `, ${fetch.failed} kaynakta hata` : ""}.
          </div>
        ) : (
          <Button variant="primary" onClick={start}>
            İlanları şimdi çek
          </Button>
        )}
        {err && <div className="mt-2 text-[13px] text-risk">{err}</div>}
      </Card>
      <p className="text-[12px] text-subtle">Bitir'e basınca Gelen Kutusu açılır. Cmd/Ctrl+K ile her şeye hızlıca ulaşabilirsin.</p>
    </div>
  );
}
