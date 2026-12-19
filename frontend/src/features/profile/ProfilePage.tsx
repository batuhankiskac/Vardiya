import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AlertCircle, AlertTriangle, FileUp, Languages, Loader2, Plus, RotateCcw, Save, Trash2, Wand2 } from "lucide-react";
import { ProfileService, profile, type ProfileDoc, type SaveResult, type YAMLCheck } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Select } from "../../components/ui/select";
import { dragStyle, headerClass } from "../../lib/platform";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { ImportDialog } from "./ImportDialog";
import { MatchSettings } from "./MatchSettings";
import { StrengthenDialog } from "./StrengthenDialog";
import { TranslateDialog } from "./TranslateDialog";
import { TextArea } from "./fields";
import { AnswersSection, BasicsSection, EducationSection, ExperienceSection, LanguagesSection, LicencesSection, PreferencesSection, ProjectsSection, SkillsSection } from "./sections";

type Tab = "basics" | "education" | "experience" | "projects" | "skills" | "languages" | "licences" | "preferences" | "answers" | "yaml" | "matching";

const tabs: Array<{ id: Tab; label: string }> = [
  { id: "basics", label: "Temel bilgiler" },
  { id: "education", label: "Eğitim" },
  { id: "experience", label: "Deneyim" },
  { id: "projects", label: "Projeler" },
  { id: "skills", label: "Beceriler" },
  { id: "languages", label: "Diller ve sertifikalar" },
  { id: "licences", label: "Ehliyet ve lisanslar" },
  { id: "preferences", label: "Tercihler" },
  { id: "answers", label: "Cevap bankası" },
  { id: "yaml", label: "Ham YAML" },
  { id: "matching", label: "Eşleştirme ayarları" },
];

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));

const sanitizeSlug = (s: string) => s.toLowerCase().replace(/[^a-z0-9-]/g, "").slice(0, 32);

const emptyProfile = (): profile.Profile => ({
  schemaVersion: 1,
  basics: { name: "", email: "", phone: "", city: "", country: "", summary: "", militaryStatus: "", links: [] },
  education: [],
  experience: [],
  projects: [],
  skills: [],
  languages: [],
  certifications: [],
  licences: [],
  preferences: {
    careerStage: "",
    seniorityLevels: [],
    salaryExpectation: "",
    noticePeriod: "",
    willingToRelocate: false,
    willingToTravel: false,
    shiftWorkOk: false,
    targetRoles: [],
    roleCategories: [],
    employmentTypes: [],
    cities: [],
    remoteOk: false,
    earliestStart: "",
    internshipMonthsMin: 0,
    internshipMonthsMax: 0,
    mandatoryInternship: false,
    applicationLanguages: [],
  },
  answerBank: [],
});

export function ProfilePage() {
  const [draft, setDraft] = useState<profile.Profile | null>(null);
  const [savedJson, setSavedJson] = useState("");
  const [exists, setExists] = useState(false);
  const [issues, setIssues] = useState<profile.Issue[]>([]);
  const [tab, setTab] = useState<Tab>("basics");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [translateOpen, setTranslateOpen] = useState(false);
  const [strengthenOpen, setStrengthenOpen] = useState(false);
  const [yamlText, setYamlText] = useState("");
  const [yamlCheck, setYamlCheck] = useState<YAMLCheck | null>(null);
  // profile.yaml exists but does not parse: only the raw YAML tab works until it is repaired.
  const [loadError, setLoadError] = useState("");
  const [variants, setVariants] = useState<profile.VariantInfo[]>([]);
  const [variantDialog, setVariantDialog] = useState(false);
  const [newSlug, setNewSlug] = useState("");
  const [variantError, setVariantError] = useState("");
  const [variantBusy, setVariantBusy] = useState(false);
  const checkSeq = useRef(0);

  const adopt = useCallback((doc: ProfileDoc) => {
    checkSeq.current++; // invalidate pending YAML validations of the previous variant
    if (doc.loadError) {
      // The empty draft is never saved: dirty stays false until the YAML parses.
      const p = emptyProfile();
      setDraft(clone(p));
      setSavedJson(JSON.stringify(p));
      setExists(true);
      setIssues([]);
      setLoadError(doc.loadError);
      setYamlText(doc.yaml);
      setYamlCheck({ ok: false, error: doc.loadError, issues: [], profile: null });
      setTab("yaml");
      return;
    }
    setLoadError("");
    const p = doc.profile ?? emptyProfile();
    setDraft(clone(p));
    setSavedJson(JSON.stringify(p));
    setExists(doc.exists);
    setIssues(doc.issues ?? []);
    // New document (variant switch/save): the raw YAML tab must show this
    // variant's text, not the previous variant's editor buffer.
    setYamlText(doc.yaml ?? "");
    setYamlCheck(null);
  }, []);

  const loadVariants = useCallback(() => {
    return ProfileService.Variants()
      .then((v) => setVariants(v ?? []))
      .catch((e) => setMsg(errText(e)));
  }, []);

  useEffect(() => {
    ProfileService.Get().then(adopt).catch((e) => setMsg(errText(e)));
    void loadVariants();
  }, [adopt, loadVariants]);

  const dirty = draft != null && JSON.stringify(draft) !== savedJson;
  const hasErrors = issues.some((i) => i.severity === "error");

  const activeSlug = variants.find((v) => v.active)?.slug ?? "";
  const selectValue = activeSlug || (variants.length === 0 ? "main" : "");
  const activeLabel = activeSlug === "main" ? "Ana profil" : activeSlug;
  const variantOptions = useMemo(() => {
    const list = variants.length > 0 ? variants : [{ slug: "main", isDefault: true, active: true, exists: true, error: "" } as profile.VariantInfo];
    return list.map((v) => ({
      value: v.slug,
      label: v.isDefault ? "Ana profil" : `${v.slug}${v.error ? " (bozuk)" : !v.exists ? " (eksik)" : ""}`,
    }));
  }, [variants]);
  const slugReserved = newSlug === "main" || newSlug === "default";

  // Validate the draft (debounced) so the issue list follows edits.
  useEffect(() => {
    if (!draft) return;
    const my = ++checkSeq.current;
    const t = setTimeout(() => {
      ProfileService.Render(draft)
        .then((y) => ProfileService.CheckYAML(y))
        .then((c) => my === checkSeq.current && setIssues(c.issues ?? []))
        .catch(() => {});
    }, 350);
    return () => clearTimeout(t);
  }, [draft]);

  const set = useCallback((fn: (d: profile.Profile) => void) => {
    setDraft((cur) => {
      if (!cur) return cur;
      const next = clone(cur);
      fn(next);
      return next;
    });
    setMsg("");
  }, []);

  const afterSave = (res: SaveResult) => {
    setIssues(res.issues ?? []);
    if (res.ok) {
      adopt(res.doc);
      void loadVariants();
      setMsg("Kaydedildi. Eşleşme sonuçları gerekirse eski sayılır: Gelen Kutusu'ndan yeniden eşleştir.");
    } else {
      setMsg(res.error || "Profil geçersiz");
    }
  };

  const switchVariant = (slug: string) => {
    if (!slug || slug === activeSlug || variantBusy) return;
    if (dirty && !window.confirm("Kaydedilmemiş değişiklikler var. Varyantı değiştirirsen bunlar kaybolur. Devam edilsin mi?")) return;
    setVariantBusy(true);
    setMsg("");
    ProfileService.SetActiveVariant(slug)
      .then((doc) => {
        adopt(doc);
        setMsg(`Aktif profil: ${slug === "main" ? "Ana profil" : slug}`);
        return loadVariants();
      })
      .catch((e) => {
        setMsg(errText(e));
        return loadVariants();
      })
      .finally(() => setVariantBusy(false));
  };

  const openVariantDialog = () => {
    setNewSlug("");
    setVariantError("");
    setVariantDialog(true);
  };

  const createVariant = () => {
    const slug = sanitizeSlug(newSlug);
    if (!slug || slug === "main" || slug === "default" || variantBusy) return;
    setVariantBusy(true);
    setVariantError("");
    ProfileService.CreateVariant(slug)
      .then((doc) => {
        adopt(doc);
        setVariantDialog(false);
        setNewSlug("");
        setMsg(`"${slug}" varyantı oluşturuldu ve aktif edildi.`);
        return loadVariants();
      })
      .catch((e) => setVariantError(errText(e)))
      .finally(() => setVariantBusy(false));
  };

  const removeVariant = (slug: string) => {
    if (!slug || slug === "main" || variantBusy) return;
    if (!window.confirm(`"${slug}" varyantı silinsin mi? Bu işlem geri alınamaz.`)) return;
    setVariantBusy(true);
    setMsg("");
    setVariantError("");
    ProfileService.DeleteVariant(slug)
      .then(() => {
        setMsg(`"${slug}" varyantı silindi.`);
        return loadVariants();
      })
      .catch((e) => {
        const text = errText(e);
        setMsg(text);
        setVariantError(text);
        return loadVariants();
      })
      .finally(() => setVariantBusy(false));
  };

  const save = () => {
    if (!draft) return;
    if (loadError && !yamlCheck?.ok) return;
    setBusy(true);
    const p = tab === "yaml" && yamlCheck?.ok ? ProfileService.SaveYAML(yamlText) : ProfileService.Save(draft);
    p.then(afterSave)
      .catch((e) => setMsg(errText(e)))
      .finally(() => setBusy(false));
  };

  const revert = () => ProfileService.Get().then(adopt).then(() => setMsg(loadError ? "" : "Değişiklikler geri alındı"));

  const loadExample = () =>
    ProfileService.Example()
      .then((d) => {
        setDraft(clone(d.profile!));
        setMsg("Örnek profil yüklendi (kurgusal kişi). Kaydedene kadar diske yazılmaz.");
      })
      .catch((e) => setMsg(errText(e)));

  // YAML tab: render the draft on entry, then validate edits and, when they
  // parse, mirror them into the draft (form and YAML stay one document).
  useEffect(() => {
    if (tab !== "yaml" || !draft || loadError) return;
    ProfileService.Render(draft).then((y) => {
      setYamlText(y);
      setYamlCheck(null);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab]);

  const onYaml = (text: string) => {
    setYamlText(text);
    const my = ++checkSeq.current;
    ProfileService.CheckYAML(text).then((c) => {
      if (my !== checkSeq.current) return;
      setYamlCheck(c);
      if (c.profile) setDraft(clone(c.profile));
    });
  };

  const yamlIssues = tab === "yaml" && yamlCheck ? yamlCheck.issues ?? [] : issues;
  const errorCount = useMemo(() => yamlIssues.filter((i) => i.severity === "error").length, [yamlIssues]);

  const body = !draft ? null : (() => {
    switch (tab) {
      case "basics":
        return <BasicsSection p={draft} set={set} />;
      case "education":
        return <EducationSection p={draft} set={set} />;
      case "experience":
        return <ExperienceSection p={draft} set={set} />;
      case "projects":
        return <ProjectsSection p={draft} set={set} />;
      case "skills":
        return <SkillsSection p={draft} set={set} />;
      case "languages":
        return <LanguagesSection p={draft} set={set} />;
      case "preferences":
        return <PreferencesSection p={draft} set={set} />;
      case "licences":
        return <LicencesSection p={draft} set={set} />;
      case "answers":
        return <AnswersSection p={draft} set={set} />;
      case "matching":
        return <MatchSettings />;
      case "yaml":
        return (
          <div className="space-y-2">
            <p className="text-[12px] text-muted">
              Profil <code>profile.yaml</code> dosyasında durur. Buradaki değişiklikler geçerliyse forma da yansır; kaydedene kadar diske yazılmaz. Bilinmeyen anahtarlar hata sayılır (yazım hatası veri kaybettirmesin diye).
            </p>
            <TextArea className="h-[60vh] font-mono text-[12px] leading-relaxed" value={yamlText} spellCheck={false} onChange={(e) => onYaml(e.target.value)} />
            {yamlCheck?.error && (
              <div className="selectable flex items-start gap-1.5 text-[13px] text-risk">
                <AlertCircle size={13} className="mt-0.5 shrink-0" />
                <span>{yamlCheck.error}</span>
              </div>
            )}
          </div>
        );
    }
  })();

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-3 px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">Profil</h1>
        {dirty && <Badge tone="warning">Kaydedilmedi</Badge>}
        {!exists && !dirty && <Badge tone="outline">Profil henüz yok</Badge>}
        <span className="flex-1" />
        <div className="flex items-center gap-1.5" style={{ "--wails-draggable": "no-drag" } as React.CSSProperties}>
          <Button size="sm" variant="ghost" disabled={!dirty} onClick={revert}>
            <RotateCcw size={12} />
            Geri al
          </Button>
          <Button size="sm" variant="primary" disabled={!dirty || busy || (tab === "yaml" ? !yamlCheck?.ok : hasErrors)} onClick={save}>
            {busy ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
            Kaydet
          </Button>
        </div>
      </div>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 border-t border-grid bg-paper px-6 py-1.5">
          <Select
            className="w-[144px]"
            value={selectValue}
            options={variantOptions}
            disabled={dirty || variantBusy}
            title={dirty ? "Önce değişiklikleri kaydet" : "Aktif profil varyantı"}
            onValueChange={switchVariant}
          />
          <Button size="sm" variant="ghost" disabled={dirty || variantBusy || !!loadError} onClick={openVariantDialog} title={dirty ? "Önce değişiklikleri kaydet" : "Aktif profilin kopyasıyla yeni bir varyant oluştur"}>
            <Plus size={13} />
            Yeni varyant
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!activeSlug || activeSlug === "main" || variantBusy}
            onClick={() => removeVariant(activeSlug)}
            title={activeSlug === "main" ? "Ana profil silinemez" : "Aktif varyantı silmek için önce başka bir varyanta geç"}
          >
            <Trash2 size={13} />
            Sil
          </Button>
          <span aria-hidden className="mx-1 h-4 w-px bg-grid" />
          {!exists && (
            <Button size="sm" variant="ghost" onClick={loadExample}>
              Örnek profili yükle
            </Button>
          )}
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setImportOpen(true)} title={dirty ? "Önce değişiklikleri kaydet" : "CV metnini yapıştırıp olguları çıkar"}>
            <FileUp size={13} />
            CV metninden içe aktar
          </Button>
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setTranslateOpen(true)} title={dirty ? "Önce değişiklikleri kaydet" : "Okul, rol, proje, beceri adlarının EN/TR karşılığı"}>
            <Languages size={13} />
            Etiketleri çevir
          </Button>
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setStrengthenOpen(true)} title={dirty ? "Önce değişiklikleri kaydet" : "Kısa maddeleri sorularla somutlaştır"}>
            <Wand2 size={13} />
            Maddeleri güçlendir
          </Button>
      </div>
      <div className="flex min-h-0 flex-1">
        <nav className="flex w-[176px] shrink-0 flex-col border-t border-r border-grid py-2" aria-label="Profil bölümleri">
          {tabs.map((t) => (
            <button
              key={t.id}
              type="button"
              disabled={!!loadError && t.id !== "yaml"}
              onClick={() => setTab(t.id)}
              aria-current={tab === t.id ? "page" : undefined}
              className={cn("relative h-8 px-4 text-left text-[13px] cursor-default disabled:opacity-40", tab === t.id ? "font-semibold text-lacivert" : "text-muted hover:bg-hover hover:text-ink")}
            >
              {tab === t.id && <span aria-hidden className="absolute inset-y-1 left-0 w-[3px] bg-lacivert" />}
              {t.label}
            </button>
          ))}
        </nav>
        <ScrollArea className="flex-1 border-t border-grid">
          <div className="max-w-[800px] px-6 pt-4 pb-14">
            {loadError && (
              <div className="selectable mb-3 border-l-2 border-risk bg-risk/8 px-3 py-2 text-[13px] text-risk">
                profile.yaml okunamadı, bu yüzden form kapalı. Ham YAML'ı düzeltip Kaydet'e bas (hata ayrıca aşağıda). Dosya kaydedilene kadar değişmez.
                <br />
                {loadError}
              </div>
            )}
            {msg && <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-1.5 text-[13px] selectable">{msg}</div>}
            {yamlIssues.length > 0 && tab !== "matching" && (
              <details className="mb-4 border-l-2 border-grid-strong px-3 py-2 text-[13px]" open={errorCount > 0}>
                <summary className="cursor-default rounded-sm">
                  {errorCount > 0 ? <span className="mr-3 font-semibold text-risk">{errorCount} hata</span> : null}
                  {yamlIssues.length > errorCount ? <span className="font-semibold text-warning">{yamlIssues.length - errorCount} uyarı</span> : null}
                </summary>
                <ul className="mt-1.5 space-y-1">
                  {yamlIssues.map((i, k) => (
                    <li key={k} className="selectable flex items-start gap-1.5">
                      {i.severity === "error" ? <AlertCircle size={12} className="mt-0.5 shrink-0 text-danger" /> : <AlertTriangle size={12} className="mt-0.5 shrink-0 text-warning" />}
                      <span>
                        {i.path && <code className="mr-1 text-muted">{i.path}</code>}
                        {i.message}
                      </span>
                    </li>
                  ))}
                </ul>
              </details>
            )}
            {body}
          </div>
        </ScrollArea>
      </div>
      <TranslateDialog
        open={translateOpen}
        onClose={() => setTranslateOpen(false)}
        onApplied={(res) => {
          adopt(res.doc);
          setMsg("Çeviriler kaydedildi. EN/TR CV'ler artık bu etiketleri kullanır.");
        }}
      />
      <StrengthenDialog
        open={strengthenOpen}
        onClose={() => setStrengthenOpen(false)}
        onApplied={(res) => {
          adopt(res.doc);
          setMsg("Güçlendirilen maddeler yeni olgu olarak eklendi; cevapların kanıt olarak saklandı.");
        }}
      />
      <ImportDialog
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onApplied={(res) => {
          adopt(res.doc);
          setMsg("İçe aktarım uygulandı ve kaydedildi.");
        }}
      />
      <Dialog open={variantDialog} onClose={() => !variantBusy && setVariantDialog(false)} title="Yeni profil varyantı" className="w-[440px]">
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            Aktif profilin ({activeLabel || "Ana profil"}) kopyası <code>profiles/&lt;ad&gt;.yaml</code> dosyasına yazılır ve yeni varyant aktif edilir. Eşleştirme, başvurular ve içgörüler her zaman aktif varyantı kullanır.
          </p>
          <label className="block">
            <span className="text-[12px] text-muted">Varyant adı</span>
            <Input
              className="mt-1 font-mono"
              value={newSlug}
              autoFocus
              placeholder="örn. backend, ai, fullstack"
              onChange={(e) => setNewSlug(sanitizeSlug(e.target.value))}
              onKeyDown={(e) => {
                if (e.key === "Enter" && newSlug && !slugReserved && !variantBusy) {
                  e.preventDefault();
                  createVariant();
                }
              }}
            />
            <span className="mt-1 block text-[12px] text-subtle">Küçük harf (a-z), rakam ve tire; 1-32 karakter. "main" ve "default" kullanılamaz.</span>
          </label>
          {variants.some((v) => !v.isDefault) && (
            <div className="border-t border-grid pt-2">
              <div className="mb-1 text-[12px] font-semibold text-muted">Mevcut varyantlar</div>
              <ul className="max-h-[180px] space-y-0.5 overflow-auto">
                {variants.filter((v) => !v.isDefault).map((v) => (
                  <li key={v.slug} className="flex items-center gap-2 rounded-sm px-1.5 py-1 text-[13px] hover:bg-hover">
                    <span className="min-w-0 flex-1 truncate font-mono">{v.slug}</span>
                    {v.active && <Badge tone="accent">Aktif</Badge>}
                    {v.error && <Badge tone="danger">Bozuk</Badge>}
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={v.active || variantBusy}
                      onClick={() => removeVariant(v.slug)}
                      title={v.active ? "Aktif varyant silinemez; önce başka bir varyanta geç" : "Varyantı sil"}
                    >
                      <Trash2 size={12} />
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          {variantError && <div className="selectable border-l-2 border-risk bg-risk/8 px-3 py-1.5 text-[13px] text-risk">{variantError}</div>}
          <div className="flex justify-end gap-1.5">
            <Button size="sm" variant="ghost" disabled={variantBusy} onClick={() => setVariantDialog(false)}>
              Vazgeç
            </Button>
            <Button size="sm" variant="primary" disabled={variantBusy || !newSlug || slugReserved} onClick={createVariant}>
              {variantBusy ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />}
              Oluştur
            </Button>
          </div>
        </div>
      </Dialog>
    </div>
  );
}
