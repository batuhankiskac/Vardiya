import { useCallback, useEffect, useRef, useState } from "react";
import { Check, FileUp, Loader2, X } from "lucide-react";
import {
  AppService,
  MatchService,
  OnboardingService,
  ProfileService,
  SettingsService,
  model,
  profile,
  type FirstJobsStatus,
  type ProviderView,
  type SettingsSnapshot,
} from "../../lib/api";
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
import { useMatchProgress } from "../../lib/useMatchProgress";
import { ProviderForm } from "../settings/ProviderForm";
import { ImportReview, MIN_CV_CHARS } from "../profile/ImportDialog";
import { TagsInput, TextArea } from "../profile/fields";

const steps = ["Hoş geldin", "CV'n", "Tercihler", "İlk ilanlar"] as const;
const typeOrder = ["internship", "new_grad", "full_time", "part_time", "contract"];
const stageOrder: Stage[] = ["student", "new_grad", "experienced", "career_change"];
/** Jobs the first run sends to the provider (services.DefaultFirstJobsTopN). */
const FIRST_TOP_N = 10;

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
  /**
   * Called when the wizard closes; changed = profile or providers were
   * touched, landToday = the user finished the "first jobs" step and should
   * see Bugün.
   */
  onClose: (changed: boolean, landToday?: boolean) => void;
}

/** A step can veto/await "Devam" (e.g. save its form first); false keeps the step. */
type BeforeNext = () => Promise<boolean>;

/**
 * First-run wizard, built for the "first 5 minutes": drop a CV, accept the
 * proposed profile, check the prefilled preferences, and the last step
 * fetches and scores the first ~10 jobs. Every step can be skipped, the whole
 * wizard can be dismissed at any time, and closing it (finished or skipped) is
 * persisted so it does not return; Settings can reopen it.
 */
export function Onboarding({ open, fetch, onClose }: Props) {
  const [step, setStep] = useState(0);
  const [changed, setChanged] = useState(false);
  // The profile was saved in this wizard session: the last step then starts
  // the first-jobs run by itself (once).
  const [autoStart, setAutoStart] = useState(false);
  const [firstActive, setFirstActive] = useState(false);
  const beforeNext = useRef<BeforeNext | null>(null);
  const [advancing, setAdvancing] = useState(false);

  useEffect(() => {
    if (open) {
      setStep(0);
      setChanged(false);
      setAutoStart(false);
    }
  }, [open]);

  const finish = useCallback(
    (landToday = false) => {
      AppService.SetOnboardingDone(true).catch(() => {});
      onClose(changed, landToday);
    },
    [onClose, changed],
  );

  const goStep = (n: number) => {
    beforeNext.current = null;
    setStep(n);
  };
  const profileSaved = () => {
    setChanged(true);
    setAutoStart(true);
  };

  if (!open) return null;
  const last = step === steps.length - 1;
  const next = async () => {
    if (last) return finish(true);
    if (beforeNext.current) {
      setAdvancing(true);
      const ok = await beforeNext.current().finally(() => setAdvancing(false));
      if (!ok) return;
    }
    goStep(step + 1);
  };

  return (
    <div className="anim-fade fixed inset-0 z-40 flex flex-col bg-sheet">
      <div className={cn("flex shrink-0 items-center justify-between px-5", isMac ? "h-12 pt-3" : "h-10")} style={dragStyle}>
        <div className="text-[15px] font-[750] tracking-tight">Vardiya kurulumu</div>
        <button
          type="button"
          onClick={() => finish(last)}
          className="flex cursor-default items-center gap-1 rounded-sm text-[13px] text-muted hover:text-ink"
          style={{ "--wails-draggable": "no-drag" } as React.CSSProperties}
        >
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
          {step === 1 && (
            <CvStep
              onProviderChanged={() => setChanged(true)}
              onProfileSaved={profileSaved}
              onAccepted={() => {
                profileSaved();
                goStep(2);
              }}
            />
          )}
          {step === 2 && <PrefsStep setBeforeNext={(f) => (beforeNext.current = f)} onSaved={profileSaved} />}
          {step === 3 && <FirstJobsStep fetch={fetch} autoStart={autoStart} onStarted={() => setAutoStart(false)} onActive={setFirstActive} />}
        </div>
        <div className="mt-4 flex shrink-0 items-center justify-between border-t border-grid pt-3">
          <Button variant="ghost" disabled={step === 0} onClick={() => goStep(step - 1)}>
            Geri
          </Button>
          <div className="flex items-center gap-2">
            {!last && step > 0 && (
              <Button variant="ghost" onClick={() => goStep(step + 1)}>
                Bu adımı atla
              </Button>
            )}
            <Button variant="primary" disabled={advancing} onClick={next}>
              {advancing && <Loader2 size={13} className="animate-spin" />}
              {step === 0 ? "Başla" : last ? (firstActive ? "Arka planda devam et" : "Bugün'e git") : "Devam"}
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
        (ya da olmadığını) gösterir. Mesleğin ne olursa olsun.
      </p>
      <ol className="mt-4 space-y-1.5 text-[13px]">
        <li>
          <span className="font-semibold">1. CV'ni bırak.</span> <span className="text-muted">PDF, Word ya da metin; profilin ondan çıkar, sen onaylarsın.</span>
        </li>
        <li>
          <span className="font-semibold">2. Ne aradığını kontrol et.</span> <span className="text-muted">Şehir, unvan ve kariyer aşaması CV'nden önceden dolar.</span>
        </li>
        <li>
          <span className="font-semibold">3. İlk ilanların hazır.</span> <span className="text-muted">Vardiya ilanları toplar ve sana en uygun 10 tanesini puanlar.</span>
        </li>
      </ol>
      <div className="mt-4 border-l-2 border-lacivert bg-accent-soft px-4 py-3 text-[13px] leading-relaxed">
        <span className="font-semibold">Başvuruyu sen gönderirsin.</span> Vardiya hiçbir başvuruyu kendiliğinden göndermez, hiçbir formu doldurmaz; bulur, sıralar ve
        taslak hazırlar.
      </div>
      <ul className="mt-4 space-y-1.5 text-[13px] text-muted">
        <li>Tüm veri bu bilgisayarda kalır; API anahtarları yalnız işletim sisteminin anahtarlığında durur.</li>
        <li>Yapay zekâ için kendi aboneliğini (Claude Code, Mistral Vibe) ya da kendi API anahtarını kullanırsın.</li>
        <li>Her adım atlanabilir; sonradan Ayarlar'dan bu sihirbazı yeniden açabilirsin.</li>
      </ul>
    </div>
  );
}

/** Provider setup: subscription CLIs first, else an API key form. Routes both bulk and quality tasks to the choice. */
function ProviderSetup({ onChanged }: { onChanged: () => void }) {
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [adding, setAdding] = useState("");
  const [busy, setBusy] = useState("");
  const [note, setNote] = useState("");

  const load = useCallback(
    () =>
      SettingsService.Snapshot()
        .then((s) => {
          setSnap({ ...s, providers: s.providers ?? [], presets: s.presets ?? [], clis: s.clis ?? [] });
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
    <div className="border border-grid bg-paper px-4 py-3" style={{ borderRadius: 6 }}>
      {cliPresets.length > 0 && (
        <div className="mb-3">
          <div className="mb-1 text-[13px] font-semibold">Aboneliğini kullan (önerilen)</div>
          {cliPresets.map((c) => (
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
          ))}
          {snap.subscriptionNotice && <p className="mt-1 text-[12px] leading-relaxed text-muted">{snap.subscriptionNotice}</p>}
        </div>
      )}
      <div className="text-[13px] font-semibold">{cliPresets.length > 0 ? "Ya da API anahtarı ekle" : "API anahtarı ekle"}</div>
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
              setAdding("");
            }}
            onDeleted={() => setAdding("")}
            onCancel={() => setAdding("")}
          />
        </div>
      )}
      {note && <div className="mt-2 text-[13px] text-muted">{note}</div>}
    </div>
  );
}

/** Reads a File as a data: URL (base64); Go strips the prefix. */
function readAsDataURL(f: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result ?? ""));
    r.onerror = () => reject(r.error ?? new Error("Dosya okunamadı"));
    r.readAsDataURL(f);
  });
}

const CV_ACCEPT = ".pdf,.docx,.txt,.md,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document,text/plain";
const MAX_CV_BYTES = 15 * 1024 * 1024;

/**
 * "CV'ni bırak": drop or pick a PDF/DOCX/TXT (paste stays as fallback), the
 * quality provider proposes profile facts with verbatim quotes, and one click
 * accepts them. Without a provider the step first offers a compact setup.
 */
function CvStep({ onProviderChanged, onProfileSaved, onAccepted }: { onProviderChanged: () => void; onProfileSaved: () => void; onAccepted: () => void }) {
  const [routed, setRouted] = useState<string | null>(null); // provider name, "" = none, null = loading
  const [showSetup, setShowSetup] = useState(false);
  const [exists, setExists] = useState(false);
  const [phase, setPhase] = useState<"idle" | "reading" | "analysing" | "review">("idle");
  const [fileName, setFileName] = useState("");
  const [text, setText] = useState("");
  const [showPaste, setShowPaste] = useState(false);
  const [warning, setWarning] = useState("");
  const [error, setError] = useState("");
  const [prop, setProp] = useState<profile.ImportProposal | null>(null);
  const [over, setOver] = useState(false);
  const [msg, setMsg] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const run = useRef(0); // ignores results of an analysis the user abandoned

  const refresh = useCallback(() => {
    SettingsService.Snapshot()
      .then((s) => {
        const id = s.quality?.providerId || s.bulk?.providerId;
        setRouted((s.providers ?? []).find((p) => p.id === id)?.name ?? (id ? id : ""));
      })
      .catch(() => setRouted(""));
    ProfileService.Get()
      .then((d) => setExists(d.exists && !!d.profile && ((d.profile.experience ?? []).length > 0 || (d.profile.education ?? []).length > 0)))
      .catch(() => {});
  }, []);
  useEffect(refresh, [refresh]);

  const hasRoute = !!routed;

  const analyse = async (cv: string) => {
    const id = ++run.current;
    setPhase("analysing");
    setError("");
    try {
      const p = await ProfileService.ImportCV(cv);
      if (id !== run.current) return;
      setProp(p);
      setPhase("review");
    } catch (e) {
      if (id !== run.current) return;
      setError(errText(e));
      setPhase("idle");
      setShowPaste(true);
    }
  };

  const takeFile = async (f: File) => {
    setError("");
    setWarning("");
    setMsg("");
    if (f.size > MAX_CV_BYTES) {
      setError("Dosya çok büyük (en fazla 15 MB).");
      return;
    }
    setFileName(f.name);
    setPhase("reading");
    try {
      const res = await ProfileService.CVTextFromFile(f.name, await readAsDataURL(f));
      setText(res.text);
      if (res.warning || res.text.trim().length < MIN_CV_CHARS) {
        setWarning(res.warning || "Dosyadan yeterli metin çıkmadı. CV metnini yapıştırmayı dene.");
        setShowPaste(true);
        setPhase("idle");
        return;
      }
      await analyse(res.text);
    } catch (e) {
      setError(errText(e));
      setShowPaste(true);
      setPhase("idle");
    }
  };

  const onDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setOver(false);
    if (!hasRoute || phase === "reading" || phase === "analysing") return;
    const f = e.dataTransfer.files?.[0];
    if (f) takeFile(f);
  };

  const loadExample = async () => {
    setMsg("");
    try {
      const ex = await ProfileService.Example();
      const res = await ProfileService.Save(ex.profile!);
      setMsg(res.ok ? "Örnek profil kaydedildi (kurgusal kişi). Profil ekranından kendi bilgilerinle değiştir." : res.error || "Kaydedilemedi");
      if (res.ok) onProfileSaved();
    } catch (e) {
      setMsg(errText(e));
    } finally {
      refresh();
    }
  };

  if (phase === "review" && prop) {
    return (
      <div>
        <h2 className="text-[18px] font-bold">CV'nden çıkan profil</h2>
        <p className="mt-1 mb-3 text-[13px] text-muted">
          {fileName ? `${fileName} okundu. ` : ""}Her madde CV'nden birebir alıntıyla geldi; alıntısı CV'de bulunmayanlar elendi. İstemediklerinin işaretini kaldır.
        </p>
        <ImportReview
          proposal={prop}
          listClassName="space-y-4 pr-1"
          backLabel="Başka dosya seç"
          applyLabel={(n) => `Kabul et ve devam et (${n})`}
          onBack={() => {
            setProp(null);
            setPhase("idle");
          }}
          onApplied={() => onAccepted()}
        />
      </div>
    );
  }

  const busy = phase === "reading" || phase === "analysing";

  return (
    <div>
      <h2 className="text-[18px] font-bold">CV'ni bırak</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">
        Eşleştirme profilini kullanır: eğitim, deneyim, beceriler, ehliyet ve lisanslar. CV'nden çıkarılır; Vardiya CV'nde yazmayan hiçbir şey eklemez ve sen onaylamadan
        hiçbir şey kaydedilmez.
      </p>

      {routed === "" || showSetup ? (
        <section className="mb-4">
          {routed === "" && (
            <p className="mb-2 max-w-[72ch] text-[13px] leading-relaxed">
              CV'ni okumak ve ilanları puanlamak için bir yapay zekâ bağlantısı gerekiyor. Aboneliğini (Claude Code, Mistral Vibe) ya da kendi API anahtarını
              kullanabilirsin; istekler doğrudan senin hesabından gider. İstemezsen bu adımı atla ve profilini sonra Profil ekranından elle doldur.
            </p>
          )}
          <ProviderSetup
            onChanged={() => {
              onProviderChanged();
              setShowSetup(false);
              refresh();
            }}
          />
        </section>
      ) : (
        routed && (
          <div className="mb-3 flex items-center gap-2 text-[13px]">
            <Check size={13} className="text-ok" />
            <span>
              Yapay zekâ: <span className="font-semibold">{routed}</span>
            </span>
            <button type="button" className="cursor-default text-lacivert hover:underline" onClick={() => setShowSetup(true)}>
              Değiştir
            </button>
          </div>
        )
      )}

      {exists && (
        <div className="mb-3 flex items-center gap-1.5 border-l-2 border-ok bg-ok/10 px-3 py-2 text-[13px] text-ok">
          <Check size={13} /> Profilin zaten var. CV'den gelenler üzerine eklenir; istersen bu adımı atla.
        </div>
      )}

      <div
        role="button"
        tabIndex={hasRoute && !busy ? 0 : -1}
        aria-disabled={!hasRoute || busy}
        onClick={() => hasRoute && !busy && input.current?.click()}
        onKeyDown={(e) => {
          if ((e.key === "Enter" || e.key === " ") && hasRoute && !busy) {
            e.preventDefault();
            input.current?.click();
          }
        }}
        onDragOver={(e) => {
          e.preventDefault();
          if (hasRoute && !busy) setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={onDrop}
        className={cn(
          "flex min-h-[148px] cursor-default flex-col items-center justify-center gap-1.5 border border-dashed px-6 py-6 text-center",
          over ? "border-lacivert bg-accent-soft" : "border-grid-strong bg-paper",
          !hasRoute && "opacity-60",
        )}
        style={{ borderRadius: 2 }}
      >
        {busy ? (
          <>
            <Loader2 size={18} className="animate-spin text-lacivert" />
            <div className="text-[13px] font-semibold">{phase === "reading" ? `${fileName} okunuyor…` : "CV'n inceleniyor…"}</div>
            {phase === "analysing" && <div className="text-[12px] text-muted">Seçili sağlayıcı CV'ni yapılandırıyor; genelde yarım dakika sürer.</div>}
          </>
        ) : (
          <>
            <FileUp size={20} className="text-lacivert" />
            <div className="text-[15px] font-semibold">CV dosyanı buraya sürükle</div>
            <div className="text-[12px] text-muted">ya da tıklayıp seç: PDF, Word (DOCX) veya metin dosyası</div>
            {!hasRoute && routed !== null && <div className="mt-1 text-[12px] text-subtle">Önce yukarıdan bir yapay zekâ bağla.</div>}
          </>
        )}
      </div>
      <input
        ref={input}
        type="file"
        accept={CV_ACCEPT}
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f) takeFile(f);
        }}
      />
      {busy && phase === "analysing" && (
        <div className="mt-2 flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              run.current++;
              setPhase("idle");
            }}
          >
            Vazgeç
          </Button>
        </div>
      )}
      {warning && <div className="mt-2 text-[13px] text-warning">{warning}</div>}
      {error && <div className="selectable mt-2 text-[13px] text-risk">{error}</div>}

      <div className="mt-4 border-t border-grid pt-3">
        {!showPaste ? (
          <button type="button" className="cursor-default text-[13px] text-lacivert hover:underline" onClick={() => setShowPaste(true)}>
            Dosyan yok mu? CV metnini yapıştır
          </button>
        ) : (
          <div className="space-y-2">
            <div className="text-[13px] font-semibold">CV metnini yapıştır</div>
            <TextArea rows={8} value={text} onChange={(e) => setText(e.target.value)} placeholder="CV metni…" spellCheck={false} />
            <Button variant="outline" disabled={!hasRoute || busy || text.trim().length < MIN_CV_CHARS} onClick={() => analyse(text)}>
              Analiz et
            </Button>
          </div>
        )}
      </div>

      <p className="mt-4 text-[12px] text-subtle">
        Sadece denemek mi istiyorsun?{" "}
        <button type="button" className="cursor-default text-lacivert hover:underline" onClick={loadExample}>
          Kurgusal örnek profili yükle
        </button>
        . Ya da bu adımı atla ve profili sonra Profil ekranından elle doldur.
      </p>
      {msg && <div className="mt-2 text-[13px] text-muted">{msg}</div>}
    </div>
  );
}

/**
 * "Ne arıyorsun?": prefilled from the saved profile (career stage, recent
 * roles, city) where the user has not chosen yet; saved on "Devam".
 */
function PrefsStep({ setBeforeNext, onSaved }: { setBeforeNext: (f: BeforeNext | null) => void; onSaved: () => void }) {
  const [prefs, setPrefs] = useState<profile.Preferences | null>(null);
  const [prefilled, setPrefilled] = useState<string[]>([]);
  const [msg, setMsg] = useState("");

  useEffect(() => {
    Promise.all([ProfileService.Get(), ProfileService.SuggestPrefs().catch(() => null)])
      .then(([d, sug]) => {
        const p: profile.Preferences = { ...(d.profile?.preferences ?? ({} as profile.Preferences)) };
        const filled: string[] = [];
        if (sug) {
          if (!p.careerStage && sug.careerStage) {
            p.careerStage = sug.careerStage;
            if (!(p.seniorityLevels ?? []).length) p.seniorityLevels = defaultSeniority(sug.careerStage as Stage);
            filled.push("kariyer aşaması");
          }
          if (!(p.targetRoles ?? []).length && (sug.targetRoles ?? []).length) {
            p.targetRoles = sug.targetRoles;
            filled.push("hedef unvanlar");
          }
          if (!(p.cities ?? []).length && (sug.cities ?? []).length) {
            p.cities = sug.cities;
            filled.push("şehir");
          }
        }
        setPrefs(p);
        setPrefilled(filled);
      })
      .catch((e) => setMsg(errText(e)));
  }, []);

  // Save on "Devam" so nobody has to find a separate save button.
  const latest = useRef(prefs);
  latest.current = prefs;
  useEffect(() => {
    setBeforeNext(async () => {
      const cur = latest.current;
      if (!cur) return true;
      try {
        // Re-read so edits made in the previous step are not overwritten.
        const doc = await ProfileService.Get();
        const p = doc.profile!;
        p.preferences = { ...p.preferences, ...cur };
        const res = await ProfileService.Save(p);
        if (!res.ok) {
          setMsg(res.error || "Kaydedilemedi");
          return false;
        }
        onSaved();
        return true;
      } catch (e) {
        setMsg(errText(e));
        return false;
      }
    });
    return () => setBeforeNext(null);
  }, [setBeforeNext, onSaved]);

  if (!prefs) return <div className="text-[13px] text-muted">{msg || "Yükleniyor…"}</div>;
  const stage = (prefs.careerStage || "") as Stage | "";
  const studentLike = stage === "student" || stage === "new_grad";
  const toggle = (key: "seniorityLevels" | "employmentTypes", v: string, on: boolean) => {
    const cur = prefs[key] ?? [];
    setPrefs({ ...prefs, [key]: on ? [...cur, v] : cur.filter((x) => x !== v) });
  };
  const pickStage = (st: Stage) => setPrefs({ ...prefs, careerStage: st, seniorityLevels: defaultSeniority(st) });

  const types = typeOrder.filter((t) => studentLike || (t !== "internship" && t !== "new_grad") || (prefs.employmentTypes ?? []).includes(t));

  return (
    <div>
      <h2 className="text-[18px] font-bold">Ne arıyorsun?</h2>
      <p className="mt-1 mb-3 text-[13px] text-muted">Bunlar sert filtrelerde ve sıralamada kullanılır. İlan bir şey söylemiyorsa elenmez. Hepsi isteğe bağlıdır; Devam'a basınca kaydedilir.</p>
      {prefilled.length > 0 && (
        <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[13px]">
          Profilinden dolduruldu: {prefilled.join(", ")}. Kontrol et, gerekirse değiştir.
        </div>
      )}
      <Card title="Şu an neredesin?">
        <div className="grid grid-cols-2 gap-2">
          {stageOrder.map((st) => (
            <button
              key={st}
              type="button"
              aria-pressed={stage === st}
              onClick={() => pickStage(st)}
              className={cn("cursor-default border px-3 py-2 text-left hover:bg-hover", stage === st ? "border-lacivert bg-accent-soft" : "border-grid")}
            >
              <div className="text-[13px] font-semibold">{careerStageLabels[st]}</div>
              <div className="text-[12px] text-muted">{careerStageHints[st]}</div>
            </button>
          ))}
        </div>
      </Card>
      <Card title="Hedef iş unvanları">
        <TagsInput value={prefs.targetRoles ?? []} onChange={(v) => setPrefs({ ...prefs, targetRoles: v })} placeholder="Hemşire, Muhasebe uzmanı, Satış danışmanı, Yazılım geliştirici (Enter ile ekle)" />
      </Card>
      <Card title="Şehirler">
        <TagsInput value={prefs.cities ?? []} onChange={(v) => setPrefs({ ...prefs, cities: v })} placeholder="Ankara, İzmir, Bursa… (Enter ile ekle)" />
        <div className="mt-2">
          <Checkbox checked={prefs.remoteOk} onChange={(on) => setPrefs({ ...prefs, remoteOk: on })} label="Uzaktan çalışmaya açığım" />
        </div>
      </Card>
      <Card title="Hangi alanlarda?">
        <RolePicker value={prefs.roleCategories ?? []} onChange={(v) => setPrefs({ ...prefs, roleCategories: v })} />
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
      {msg && <div className="text-[13px] text-risk">{msg}</div>}
    </div>
  );
}

/** One roster row of the first-jobs screen: status mark | what | detail. */
function RunRow({ state, title, children }: { state: "wait" | "run" | "ok" | "skip"; title: string; children?: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[20px_minmax(0,1fr)] gap-x-3 border-b border-grid py-3">
      <div className="pt-0.5">
        {state === "run" ? (
          <Loader2 size={14} className="animate-spin text-lacivert" />
        ) : state === "ok" ? (
          <Check size={14} className="text-ok" />
        ) : (
          <span className="mt-1 block h-2.5 w-2.5 rounded-full border border-grid-strong" />
        )}
      </div>
      <div className="min-w-0">
        <div className={cn("text-[13px] font-semibold", (state === "wait" || state === "skip") && "text-muted")}>{title}</div>
        {children}
      </div>
    </div>
  );
}

function Bar({ value, total }: { value: number; total: number }) {
  const pct = total > 0 ? Math.min(100, Math.round((value / total) * 100)) : 0;
  return (
    <div className="mt-1.5 h-1.5 overflow-hidden bg-grid">
      <div className="h-full bg-lacivert transition-[width]" style={{ width: `${pct}%` }} />
    </div>
  );
}

/**
 * "İlk ilanların hazırlanıyor": the backend fetches (or waits for the
 * first-launch fetch), then scores the best 10 eligible jobs. The user can
 * leave at any time; the run continues and Bugün shows the result.
 */
function FirstJobsStep({
  fetch,
  autoStart,
  onStarted,
  onActive,
}: {
  fetch: model.FetchProgress;
  autoStart: boolean;
  onStarted: () => void;
  onActive: (active: boolean) => void;
}) {
  const [st, setSt] = useState<FirstJobsStatus | null>(null);
  const [ready, setReady] = useState<{ profile: boolean; provider: boolean } | null>(null);
  const [err, setErr] = useState("");
  const matching = useMatchProgress();
  const started = useRef(false);

  const poll = useCallback(
    () =>
      OnboardingService.FirstJobs()
        .then((s) => {
          setSt(s);
          onActive(s.active);
          return s;
        })
        .catch(() => null),
    [onActive],
  );

  const start = useCallback(
    async (r: { profile: boolean; provider: boolean }) => {
      setErr("");
      try {
        await OnboardingService.StartFirstJobs(r.profile && r.provider ? FIRST_TOP_N : 0);
        onStarted();
        await poll();
      } catch (e) {
        setErr(errText(e));
      }
    },
    [onStarted, poll],
  );

  useEffect(() => {
    let alive = true;
    Promise.all([poll(), AppService.Onboarding(), MatchService.Status()])
      .then(([s, o, m]) => {
        if (!alive) return;
        const r = { profile: m.hasProfile, provider: o.hasProvider };
        setReady(r);
        if (autoStart && !started.current && !s?.active) {
          started.current = true;
          start(r);
        }
      })
      .catch((e) => alive && setErr(errText(e)));
    return () => {
      alive = false;
    };
    // Run once on entering the step; autoStart is consumed via onStarted.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const active = !!st?.active;
  useEffect(() => {
    const t = setInterval(poll, active ? 700 : 3000);
    return () => clearInterval(t);
  }, [poll, active]);
  useEffect(() => () => onActive(false), [onActive]);

  const phase = st?.phase ?? "";
  const topN = st?.topN ?? 0;
  const canScore = !!ready?.profile && !!ready?.provider;
  const neverStarted = phase === "" && !active;
  const fetchState = phase === "fetch" ? "run" : neverStarted ? "wait" : "ok";
  const scoreState = phase === "score" ? "run" : phase === "done" && topN > 0 ? "ok" : topN === 0 && !neverStarted ? "skip" : "wait";
  const toRerank = matching.toRerank || topN;

  return (
    <div>
      <h2 className="text-[18px] font-bold">{phase === "done" ? "İlk ilanların hazır" : "İlk ilanların hazırlanıyor"}</h2>
      <p className="mt-1 mb-3 max-w-[72ch] text-[13px] text-muted">
        Vardiya şirketlerin herkese açık iş sayfalarından ilanları toplar (nazikçe, sırayla), tercihlerine uyanları ayıklar ve en umut verici {FIRST_TOP_N} tanesini
        profiline göre puanlar. Beklemek zorunda değilsin: arka planda sürer, sonuç Bugün ekranına düşer.
      </p>

      <div className="border-t border-grid">
        <RunRow state={fetchState} title="İlanlar toplanıyor">
          {phase === "fetch" && fetch.running ? (
            <>
              <div className="mt-0.5 flex gap-4 text-[12px] text-muted">
                <span>
                  <span className="num">{fetch.done}</span>/<span className="num">{fetch.total}</span> kaynak
                </span>
                <span>
                  <span className="num">{fetch.newJobs.toLocaleString("tr-TR")}</span> yeni ilan
                </span>
                {st?.waitingFetch && <span>Açılışta başlayan çekme sürüyor</span>}
              </div>
              <Bar value={fetch.done} total={fetch.total} />
            </>
          ) : phase === "fetch" ? (
            <div className="mt-0.5 text-[12px] text-muted">Kaynaklar hazırlanıyor…</div>
          ) : fetchState === "ok" ? (
            <div className="mt-0.5 text-[12px] text-muted">
              Bitti.{fetch.finishedAt && fetch.total > 0 ? ` Son çekmede ${fetch.newJobs.toLocaleString("tr-TR")} yeni ilan${fetch.failed > 0 ? `, ${fetch.failed} kaynakta hata` : ""}.` : ""}
            </div>
          ) : null}
        </RunRow>
        <RunRow state={scoreState} title={`En uygun ${FIRST_TOP_N} ilan puanlanıyor`}>
          {phase === "score" &&
            (matching.active && matching.phase === "rerank" ? (
              <>
                <div className="mt-0.5 text-[12px] text-muted">
                  <span className="num">{matching.reranked}</span>/<span className="num">{toRerank}</span> ilan puanlandı
                  {matching.failed > 0 ? `, ${matching.failed} hata` : ""}
                </div>
                <Bar value={matching.reranked} total={toRerank} />
              </>
            ) : (
              <div className="mt-0.5 text-[12px] text-muted">{matching.active ? "Tercihlerine uyan ilanlar ayıklanıyor…" : "Sıra bekleniyor…"}</div>
            ))}
          {scoreState === "skip" && <div className="mt-0.5 text-[12px] text-muted">Atlandı: puanlama için profil ve yapay zekâ bağlantısı gerekiyor.</div>}
          {scoreState === "wait" && !canScore && ready && <div className="mt-0.5 text-[12px] text-muted">Puanlama için önce profil ve yapay zekâ bağlantısı gerekiyor.</div>}
        </RunRow>
      </div>

      <p className="mt-3 text-[12px] text-subtle">Puanlama senin yapay zekâ sağlayıcının kotasını kullanır: en fazla {FIRST_TOP_N} istek.</p>

      <div className="mt-4 flex flex-wrap items-center gap-3">
        {neverStarted && ready && (
          <Button variant="primary" onClick={() => start(ready)}>
            {canScore ? "İlk ilanları hazırla" : "İlanları topla"}
          </Button>
        )}
        {active && (
          <Button variant="outline" onClick={() => OnboardingService.CancelFirstJobs().then(poll)}>
            Durdur
          </Button>
        )}
        {!active && (phase === "cancelled" || phase === "error") && ready && (
          <Button variant="ghost" onClick={() => ready && start(ready)}>
            Yeniden dene
          </Button>
        )}
      </div>
      {phase === "done" && (
        <div className="mt-3 flex items-center gap-1.5 text-[13px] text-ok">
          <Check size={13} /> {st?.message || "Hazır."} Bugün ekranında sıralı ilanların seni bekliyor.
        </div>
      )}
      {phase === "cancelled" && (
        <div className="mt-3 text-[13px] text-muted">Durduruldu. Bugün ekranındaki "En iyi adayları puanla" ile istediğin zaman sürdürebilirsin.</div>
      )}
      {(phase === "error" || err) && <div className="selectable mt-3 text-[13px] text-risk">{st?.error || err}</div>}
    </div>
  );
}
