import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AlertCircle, AlertTriangle, FileUp, Languages, Loader2, Plus, RotateCcw, Save, Trash2, Wand2 } from "lucide-react";
import { confirmAction } from "../../lib/confirm";
import { ProfileService, profile, type ProfileDoc, type SaveResult, type YAMLCheck } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Select } from "../../components/ui/select";
import { tRich, useLocale, useT } from "../../i18n";
import { dragStyle, headerClass } from "../../lib/platform";
import { errText } from "../../lib/errors";
import { deriveStageInfo, DraftStageContext, type StageInfo } from "../../lib/stage";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { cn } from "../../lib/cn";
import { ImportDialog } from "./ImportDialog";
import { MatchSettings } from "./MatchSettings";
import { StrengthenDialog } from "./StrengthenDialog";
import { TranslateDialog } from "./TranslateDialog";
import { TextArea } from "./fields";
import { AnswersSection, BasicsSection, EducationSection, ExperienceSection, LanguagesSection, LicencesSection, PreferencesSection, ProjectsSection, SkillsSection } from "./sections";

type Tab = "basics" | "education" | "experience" | "projects" | "skills" | "languages" | "licences" | "preferences" | "answers" | "yaml" | "matching";

const tabIds: Tab[] = ["basics", "education", "experience", "projects", "skills", "languages", "licences", "preferences", "answers", "yaml", "matching"];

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

let unsaved = false;
/** Whether the profile screen holds edits that were not saved. */
export const hasUnsavedProfile = () => unsaved;

export function ProfilePage({ active, onOpenSettings }: { active: boolean; onOpenSettings: () => void }) {
  const t = useT();
  const locale = useLocale();
  const [draft, setDraft] = useState<profile.Profile | null>(null);
  // The Go-derived stage facts of the draft (lib/stage); set together with the
  // draft so the sections never read a cold cache.
  const [stageInfo, setStageInfo] = useState<StageInfo | null>(null);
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
  const [brokenText, setBrokenText] = useState(""); // the text of that file
  const [variants, setVariants] = useState<profile.VariantInfo[]>([]);
  const [variantDialog, setVariantDialog] = useState(false);
  const [newSlug, setNewSlug] = useState("");
  const [variantError, setVariantError] = useState("");
  const [variantBusy, setVariantBusy] = useState(false);
  const checkReq = useLatestRequest();
  // Text typed in the YAML tab that was not checked yet.
  const yamlReq = useLatestRequest();
  const [yamlPending, setYamlPending] = useState(false);
  // The matching form keeps typed values while another section is open.
  const matchingSeen = useRef(false);
  if (tab === "matching") matchingSeen.current = true;
  // Every section opens at its top, not where the last one was scrolled to.
  const form = useRef<HTMLDivElement>(null);
  useEffect(() => void form.current?.scrollTo(0, 0), [tab]);

  const loadedYaml = useRef(""); // the file as the form was filled from it
  // The last text of the raw tab that could be read: its comments are not in the draft.
  const [written, setWritten] = useState("");
  // The comments of the file, as they are rendered with its profile: empty lines and the like are no edit.
  const loadedComments = useRef<{ profile: profile.Profile; text: string } | null>(null);
  const adopt = useCallback(async (doc: ProfileDoc) => {
    checkReq.invalidate(); // invalidate pending YAML validations of the previous variant
    yamlReq.invalidate();
    setYamlPending(false);
    if (doc.loadError) {
      // The empty draft is never saved: dirty stays false until the YAML parses.
      const p = emptyProfile();
      const info = await deriveStageInfo(p);
      loadedComments.current = null;
      loadedYaml.current = doc.yaml ?? "";
      setWritten(doc.yaml ?? "");
      setDraft(clone(p));
      setSavedJson(JSON.stringify(p));
      setExists(true);
      setIssues([]);
      setLoadError(doc.loadError);
      setYamlText(doc.yaml);
      setBrokenText(doc.yaml);
      setYamlCheck({ ok: false, error: doc.loadError, issues: [], profile: null });
      setStageInfo(info);
      setTab("yaml");
      return;
    }
    setLoadError("");
    const p = doc.profile ?? emptyProfile();
    // Derive the stage facts from Go before the draft reaches the sections, so
    // their synchronous reads (via DraftStageContext) are never stale on adopt.
    const [info, text] = await Promise.all([deriveStageInfo(p), ProfileService.Render(p, doc.yaml ?? "").catch(() => null)]);
    loadedComments.current = text == null ? null : { profile: p, text };
    loadedYaml.current = doc.yaml ?? "";
    setWritten(doc.yaml ?? "");
    setDraft(clone(p));
    setSavedJson(JSON.stringify(p));
    setExists(doc.exists);
    setIssues(doc.issues ?? []);
    // New document (variant switch/save): the raw YAML tab must show this
    // variant's text, not the previous variant's editor buffer.
    setYamlText(doc.yaml ?? "");
    setYamlCheck(null);
    setStageInfo(info);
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

  // YAML text that does not parse, or was not checked yet, is not in the draft: it is unsaved work of its own.
  const yamlBroken = tab === "yaml" && (loadError ? yamlText !== brokenText : yamlPending || (!!yamlCheck && !yamlCheck.profile));
  const dirty = draft != null && (yamlBroken || written !== loadedYaml.current || JSON.stringify(draft) !== savedJson);
  useEffect(() => {
    unsaved = dirty;
    return () => {
      unsaved = false;
    };
  }, [dirty]);
  // The file can be edited outside the app while this page stays mounted: without
  // unsaved edits show the file as it is now, or the next save would undo them.
  const clean = useRef("");
  clean.current = draft != null && !dirty && !busy && !variantBusy ? (loadError ? `broken\n${brokenText}` : savedJson) : "";
  useEffect(() => {
    if (!active) return;
    const reread = () => {
      const before = clean.current;
      if (!before) return;
      ProfileService.Get()
        .then((doc) => {
          // A file that is missing or half written keeps the form as it is.
          if (clean.current !== before || !doc.exists || doc.loadError) return;
          if (!loadError && JSON.stringify(doc.profile) === before && doc.yaml === loadedYaml.current) {
            setIssues(doc.issues ?? []); // in the language chosen meanwhile
            return;
          }
          adopt(doc);
          void loadVariants();
        })
        .catch(() => {});
    };
    reread();
    window.addEventListener("focus", reread);
    return () => window.removeEventListener("focus", reread);
  }, [active, adopt, loadVariants, loadError]);
  const hasErrors = issues.some((i) => i.severity === "error");

  const activeSlug = variants.find((v) => v.active)?.slug ?? "";
  const selectValue = activeSlug || (variants.length === 0 ? "main" : "");
  const mainLabel = t("profile.page.mainProfile");
  const activeLabel = activeSlug === "main" ? mainLabel : activeSlug;
  const variantOptions = useMemo(() => {
    const list = variants.length > 0 ? variants : [{ slug: "main", isDefault: true, active: true, exists: true, error: "" } as profile.VariantInfo];
    return list.map((v) => ({
      value: v.slug,
      label: v.isDefault ? mainLabel : `${v.slug}${v.error ? ` ${t("profile.page.broken")}` : !v.exists ? ` ${t("profile.page.missing")}` : ""}`,
    }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [variants, locale]);
  const slugReserved = newSlug === "main" || newSlug === "default";

  // Validate the draft (debounced) so the issue list follows edits.
  useEffect(() => {
    if (!draft) return;
    const isLatest = checkReq.begin();
    const timer = setTimeout(() => {
      ProfileService.Render(draft, "")
        .then((y) => ProfileService.CheckYAML(y))
        .then((c) => isLatest() && setIssues(c.issues ?? []))
        .catch(() => {});
      // The stage facts follow the draft on the same debounce (the issue list
      // already lags edits the same way).
      deriveStageInfo(draft).then((info) => {
        if (isLatest()) setStageInfo(info);
      });
    }, 350);
    return () => clearTimeout(timer);
  }, [draft, checkReq]);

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
      setMsg(t("profile.page.saved"));
    } else {
      setMsg(res.error || t("profile.import.invalid"));
    }
  };

  const switchVariant = async (slug: string) => {
    if (!slug || slug === activeSlug || variantBusy) return;
    if (dirty && !(await confirmAction(t("profile.page.confirmSwitch"), t("common.continue")))) return;
    setVariantBusy(true);
    setMsg("");
    ProfileService.SetActiveVariant(slug)
      .then((doc) => {
        adopt(doc);
        setMsg(t("profile.page.activeProfile", { name: slug === "main" ? mainLabel : slug }));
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
        setMsg(t("profile.page.variantCreated", { slug }));
        return loadVariants();
      })
      .catch((e) => setVariantError(errText(e)))
      .finally(() => setVariantBusy(false));
  };

  const removeVariant = async (slug: string) => {
    if (!slug || slug === "main" || variantBusy) return;
    if (!(await confirmAction(t("profile.page.confirmDelete", { slug }), t("common.delete")))) return;
    setVariantBusy(true);
    setMsg("");
    setVariantError("");
    // The active profile cannot be deleted: go back to the main one first.
    const ready = slug === activeSlug ? ProfileService.SetActiveVariant("main").then(adopt) : Promise.resolve();
    ready
      .then(() => ProfileService.DeleteVariant(slug))
      .then(() => {
        setMsg(t("profile.page.variantDeleted", { slug }));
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

  const save = async () => {
    if (!draft || busy) return;
    if (loadError && !yamlCheck?.ok) return;
    setBusy(true);
    // Another profile was made active elsewhere: this form belongs to the one it was read from.
    const open = (await ProfileService.Variants().catch(() => null))?.find((v) => v.active)?.slug;
    if (open && activeSlug && open !== activeSlug) {
      const name = (slug: string) => (slug === "main" ? mainLabel : slug);
      if (!(await confirmAction(t("profile.page.confirmOtherVariant", { form: name(activeSlug), open: name(open) }), t("profile.page.overwrite")))) {
        setBusy(false);
        return;
      }
      const failed = await ProfileService.SetActiveVariant(activeSlug).then(() => "", errText);
      if (failed) {
        setMsg(failed);
        setBusy(false);
        return;
      }
    }
    // The file may have been edited elsewhere while the form had unsaved edits.
    const now = await ProfileService.Get().catch(() => null);
    if (now && (now.yaml ?? "") !== loadedYaml.current && !(await confirmAction(t("profile.page.confirmOverwrite"), t("profile.page.overwrite")))) {
      setBusy(false);
      return;
    }
    const p = tab === "yaml" && yamlCheck?.ok ? ProfileService.SaveYAML(yamlText)
      : written !== loadedYaml.current ? ProfileService.Render(draft, written).then((y) => ProfileService.SaveYAML(y)) : ProfileService.Save(draft);
    p.then(afterSave)
      .catch((e) => setMsg(errText(e)))
      .finally(() => setBusy(false));
  };

  const revert = async () => {
    if (!(await confirmAction(t("profile.page.confirmRevert"), t("profile.page.revert")))) return;
    ProfileService.Get()
      .then(adopt)
      .then(() => setMsg(loadError ? "" : t("profile.page.reverted")))
      .catch((e) => setMsg(errText(e)));
  };

  const loadExample = async () => {
    if (dirty && !(await confirmAction(t("profile.page.confirmExample"), t("common.continue")))) return;
    ProfileService.Example()
      .then((d) => {
        if (tab === "yaml") onYaml(d.yaml);
        else setDraft(clone(d.profile!));
        setMsg(t("profile.page.exampleLoaded"));
      })
      .catch((e) => setMsg(errText(e)));
  };

  // YAML tab: render the draft on entry, then validate edits and, when they
  // parse, mirror them into the draft (form and YAML stay one document).
  useEffect(() => {
    if (tab !== "yaml" || !draft || loadError) return;
    setYamlCheck(null);
    const isLatest = checkReq.current();
    ProfileService.Render(draft, written)
      .then((y) => {
        if (!isLatest()) return;
        setYamlText(y);
        // Edits made in a form can be saved from here too: Save needs the check.
        return ProfileService.CheckYAML(y).then((c) => isLatest() && setYamlCheck(c));
      })
      .catch((e) => setMsg(errText(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab]);

  const onYaml = (text: string) => {
    setYamlText(text);
    checkReq.invalidate();
    const isLatest = yamlReq.begin();
    setYamlPending(true);
    ProfileService.CheckYAML(text)
      .then(async (c) => {
        const loaded = loadedComments.current;
        const same = !!c.profile && !!loaded && (await ProfileService.Render(loaded.profile, text)) === loaded.text;
        if (!isLatest()) return;
        setYamlCheck(c);
        if (!c.profile) return;
        setDraft(clone(c.profile));
        setWritten(same ? loadedYaml.current : text);
      })
      .catch((e) => isLatest() && setMsg(errText(e)))
      .finally(() => isLatest() && setYamlPending(false));
  };

  const yamlIssues = tab === "yaml" && yamlCheck ? yamlCheck.issues ?? [] : issues;
  const errorCount = useMemo(() => yamlIssues.filter((i) => i.severity === "error").length, [yamlIssues]);

  const body = !draft || !stageInfo ? null : (() => {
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
        return null; // stays mounted below
      case "yaml":
        return (
          <div className="space-y-2">
            <p className="text-[12px] text-muted">
              {tRich("profile.page.yamlHint", { file: <code>profile.yaml</code> })}
            </p>
            <TextArea aria-label="profile.yaml" className="h-[60vh] font-mono text-[12px] leading-relaxed" value={yamlText} spellCheck={false} onChange={(e) => onYaml(e.target.value)} />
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
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("profile.page.title")}</h1>
        {dirty && <Badge tone="warning">{t("profile.page.unsaved")}</Badge>}
        {!exists && !dirty && <Badge tone="outline">{t("profile.page.noProfile")}</Badge>}
        <span className="flex-1" />
        <div className="flex items-center gap-1.5" style={{ "--wails-draggable": "no-drag" } as React.CSSProperties}>
          <Button size="sm" variant="ghost" disabled={!dirty} onClick={revert}>
            <RotateCcw size={12} />
            {t("profile.page.revert")}
          </Button>
          <Button size="sm" variant="primary" disabled={!dirty || busy || (tab === "yaml" ? !yamlCheck?.ok : hasErrors)} onClick={save}>
            {busy ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
            {t("common.save")}
          </Button>
        </div>
      </div>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 border-t border-grid bg-paper px-6 py-1.5">
          <Select
            className="w-[144px]"
            value={selectValue}
            options={variantOptions}
            disabled={dirty || variantBusy}
            title={dirty ? t("profile.page.saveFirst") : t("profile.page.variantTitle")}
            onValueChange={switchVariant}
          />
          <Button size="sm" variant="ghost" disabled={dirty || variantBusy || !!loadError} onClick={openVariantDialog} title={dirty ? t("profile.page.saveFirst") : t("profile.page.newVariantTitle")}>
            <Plus size={13} />
            {t("profile.page.newVariant")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!activeSlug || activeSlug === "main" || dirty || variantBusy}
            onClick={() => removeVariant(activeSlug)}
            title={activeSlug === "main" ? t("profile.page.cantDeleteMain") : t("profile.page.deleteActiveHint")}
          >
            <Trash2 size={13} />
            {t("common.delete")}
          </Button>
          <span aria-hidden className="mx-1 h-4 w-px bg-grid" />
          {!exists && (
            <Button size="sm" variant="ghost" onClick={loadExample}>
              {t("profile.page.loadExample")}
            </Button>
          )}
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setImportOpen(true)} title={dirty ? t("profile.page.saveFirst") : t("profile.page.importTitle")}>
            <FileUp size={13} />
            {t("profile.import.title")}
          </Button>
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setTranslateOpen(true)} title={dirty ? t("profile.page.saveFirst") : t("profile.page.translateTitle")}>
            <Languages size={13} />
            {t("profile.translate.title")}
          </Button>
          <Button size="sm" variant="ghost" disabled={dirty || !!loadError} onClick={() => setStrengthenOpen(true)} title={dirty ? t("profile.page.saveFirst") : t("profile.page.strengthenTitle")}>
            <Wand2 size={13} />
            {t("profile.strengthen.title")}
          </Button>
      </div>
      <div className="flex min-h-0 flex-1">
        <nav className="flex w-[176px] shrink-0 flex-col border-t border-r border-grid py-2" aria-label={t("profile.page.sections")}>
          {tabIds.map((id) => (
            <button
              key={id}
              type="button"
              disabled={(!!loadError || yamlBroken) && id !== "yaml"}
              onClick={() => setTab(id)}
              aria-current={tab === id ? "page" : undefined}
              className={cn("relative min-h-8 px-4 py-1.5 text-left text-[13px] cursor-default disabled:opacity-40", tab === id ? "font-semibold text-lacivert" : "text-muted hover:bg-hover hover:text-ink")}
            >
              {tab === id && <span aria-hidden className="absolute inset-y-1 left-0 w-[3px] bg-lacivert" />}
              {t(`profile.page.tabs.${id}`)}
            </button>
          ))}
        </nav>
        <div className="flex min-w-0 flex-1 flex-col border-t border-grid">
          {/* Above the scrolling form: why Save is off, or that it worked, is seen from every field. */}
          <div className="max-w-[800px] shrink-0 px-6 pt-4 empty:hidden [&>:last-child]:mb-0">
            {loadError && (
              <div className="selectable mb-3 border-l-2 border-risk bg-risk/8 px-3 py-2 text-[13px] text-risk">
                {t("profile.page.loadError")}
                <br />
                {loadError}
              </div>
            )}
            {msg && <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-1.5 text-[13px] selectable">{msg}</div>}
            {yamlIssues.length > 0 && tab !== "matching" && (
              <details className="mb-4 border-l-2 border-grid-strong px-3 py-2 text-[13px]" open={errorCount > 0}>
                <summary className="cursor-default rounded-sm">
                  {errorCount > 0 ? <span className="mr-3 font-semibold text-risk">{t("profile.page.errors", { count: errorCount })}</span> : null}
                  {yamlIssues.length > errorCount ? <span className="font-semibold text-warning">{t("profile.page.warnings", { count: yamlIssues.length - errorCount })}</span> : null}
                </summary>
                <ul className="scroll-thin mt-1.5 max-h-28 space-y-1 overflow-auto">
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
          </div>
          <ScrollArea ref={form} className="flex-1">
            <div className="max-w-[800px] px-6 pt-4 pb-14">
            <DraftStageContext.Provider value={stageInfo}>{body}</DraftStageContext.Provider>
            {matchingSeen.current && (
              <div hidden={tab !== "matching"}>
                <MatchSettings active={active && tab === "matching"} />
              </div>
            )}
            </div>
          </ScrollArea>
        </div>
      </div>
      {/* One of each for each variant: what was read, typed or proposed for one is still there
          after a look at another, and is never applied to that one. */}
      {(variants.length ? variants.map((v) => v.slug) : [""]).map((slug) => (
        <Fragment key={slug}>
          <TranslateDialog
            open={translateOpen && slug === activeSlug}
            onClose={() => setTranslateOpen(false)}
            onApplied={(res) => {
              adopt(res.doc);
              setMsg(t("profile.page.translated"));
            }}
          />
          <StrengthenDialog
            open={strengthenOpen && slug === activeSlug}
            active={slug === activeSlug && !variantBusy}
            onOpenSettings={onOpenSettings}
            onClose={() => setStrengthenOpen(false)}
            onApplied={(res) => {
              adopt(res.doc);
              setMsg(t("profile.page.strengthened"));
            }}
          />
          <ImportDialog
            open={importOpen && slug === activeSlug}
            onClose={() => setImportOpen(false)}
            onApplied={(res) => {
              adopt(res.doc);
              setMsg(t("profile.page.imported"));
            }}
          />
        </Fragment>
      ))}
      <Dialog open={variantDialog} onClose={() => !variantBusy && setVariantDialog(false)} title={t("profile.page.variantDialog")} className="w-[440px]">
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            {tRich("profile.page.variantIntro", { name: activeLabel || mainLabel, file: <code>profiles/&lt;{t("profile.page.fileName")}&gt;.yaml</code> })}
          </p>
          <label className="block">
            <span className="text-[12px] text-muted">{t("profile.page.variantName")}</span>
            <Input
              className="mt-1 font-mono"
              value={newSlug}
              autoFocus
              placeholder={t("profile.page.variantPlaceholder")}
              onChange={(e) => setNewSlug(sanitizeSlug(e.target.value))}
              onKeyDown={(e) => {
                if (e.key === "Enter" && newSlug && !slugReserved && !variantBusy) {
                  e.preventDefault();
                  createVariant();
                }
              }}
            />
            <span className="mt-1 block text-[12px] text-subtle">{t("profile.page.slugHint")}</span>
          </label>
          {variants.some((v) => !v.isDefault) && (
            <div className="border-t border-grid pt-2">
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("profile.page.existing")}</div>
              <ul className="max-h-[180px] space-y-0.5 overflow-auto">
                {variants.filter((v) => !v.isDefault).map((v) => (
                  <li key={v.slug} className="flex items-center gap-2 rounded-sm px-1.5 py-1 text-[13px] hover:bg-hover">
                    <span className="min-w-0 flex-1 truncate font-mono">{v.slug}</span>
                    {v.active && <Badge tone="accent">{t("profile.page.active")}</Badge>}
                    {v.error && <Badge tone="danger">{t("profile.page.brokenBadge")}</Badge>}
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={v.active || variantBusy}
                      onClick={() => removeVariant(v.slug)}
                      title={v.active ? t("profile.page.cantDeleteActive") : t("profile.page.deleteVariant")}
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
              {t("common.cancel")}
            </Button>
            <Button size="sm" variant="primary" disabled={variantBusy || !newSlug || slugReserved} onClick={createVariant}>
              {variantBusy ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />}
              {t("profile.page.create")}
            </Button>
          </div>
        </div>
      </Dialog>
    </div>
  );
}
