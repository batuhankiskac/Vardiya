import { useCallback, useEffect, useMemo, useState } from "react";
import { Logo } from "./components/Logo";
import {
  Bookmark,
  CalendarCheck,
  CalendarRange,
  Database,
  Download,
  FileText,
  HelpCircle,
  Inbox,
  Lightbulb,
  Kanban,
  Link2,
  Loader2,
  Mail,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Settings,
  Sparkles,
  Target,
  User,
  Wand2,
} from "lucide-react";
import { cn } from "./lib/cn";
import { useProfile } from "./lib/useProfile";
import { isStudentMode } from "./lib/stage";
import { AppService, SavedSearchService, SourceService, SystemService, model } from "./lib/api";
import { useFetchProgress } from "./lib/useFetchProgress";
import { usePipelineProgress } from "./lib/usePipelineProgress";
import { useMatchProgress } from "./lib/useMatchProgress";
import { useBackgroundToasts } from "./lib/useBackgroundToasts";
import { emitCommand, useCommand, type CommandName } from "./lib/commands";
import { currentTheme, setTheme, themeLabels, type Theme } from "./lib/theme";
import { Toaster, toast } from "./lib/toast";
import { errText } from "./lib/errors";
import { StatusBar } from "./components/StatusBar";
import { CommandPalette, type PaletteItem } from "./components/CommandPalette";
import { ShortcutsOverlay, mod } from "./components/ShortcutsOverlay";
import { dragStyle, isMac } from "./lib/platform";
import { TodayPage } from "./features/today/TodayPage";
import { InboxPage } from "./features/inbox/InboxPage";
import { SourcesPage } from "./features/sources/SourcesPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { UpdateBanner } from "./features/settings/UpdateBanner";
import { useRemindOpen } from "./features/settings/useRemindOpen";
import { ProfilePage } from "./features/profile/ProfilePage";
import { InsightsPage } from "./features/insights/InsightsPage";
import { ApplicationsPage } from "./features/applications/ApplicationsPage";
import { TrackerPage } from "./features/tracker/TrackerPage";
import { ProgramsPage } from "./features/programs/ProgramsPage";
import { Onboarding } from "./features/onboarding/Onboarding";
import { SavedViewsNav } from "./features/saved/SavedViewsNav";
import { useSavedSearches } from "./features/saved/useSavedSearches";
import { defaultFilter } from "./features/saved/viewFilter";

type Screen = "today" | "inbox" | "applications" | "tracker" | "programs" | "insights" | "profile" | "sources" | "settings";

const nav: Array<{ id: Screen; label: string; icon: typeof Inbox }> = [
  { id: "today", label: "Bugün", icon: CalendarCheck },
  { id: "inbox", label: "Gelen Kutusu", icon: Inbox },
  { id: "applications", label: "Başvurular", icon: FileText },
  { id: "tracker", label: "Takip", icon: Kanban },
  { id: "programs", label: "Programlar", icon: CalendarRange },
  { id: "insights", label: "İçgörüler", icon: Lightbulb },
  { id: "profile", label: "Profil", icon: User },
  { id: "sources", label: "Kaynaklar", icon: Database },
  { id: "settings", label: "Ayarlar", icon: Settings },
];

const SCREEN_KEY = "ui.screen";
const RAIL_KEY = "vardiya.rail-collapsed";

function isTyping(e: KeyboardEvent): boolean {
  const t = e.target as HTMLElement | null;
  return !!t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
}

export default function App() {
  const [screen, setScreen] = useState<Screen>("today");
  const [packageJobId, setPackageJobId] = useState<number | null>(null);
  const [inboxRefresh, setInboxRefresh] = useState(0);
  const progress = useFetchProgress();
  const pipeline = usePipelineProgress();
  const matching = useMatchProgress();
  useBackgroundToasts(progress, pipeline, matching);

  const [paletteOpen, setPaletteOpen] = useState(false);
  const [railCollapsed, setRailCollapsed] = useState(() => {
    try {
      return localStorage.getItem(RAIL_KEY) === "1";
    } catch {
      return false;
    }
  });
  const toggleRail = useCallback(() => {
    setRailCollapsed((c) => {
      try {
        localStorage.setItem(RAIL_KEY, c ? "0" : "1");
      } catch {
        /* storage may be unavailable */
      }
      return !c;
    });
  }, []);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [wizardOpen, setWizardOpen] = useState(false);
  // The wizard may write the profile and providers behind the mounted pages' back; remount them after it.
  const [epoch, setEpoch] = useState(0);
  const userProfile = useProfile(`${epoch}:${screen === "profile"}`);
  const studentMode = isStudentMode(userProfile);
  // Programs (internship/new-grad programmes) only make sense for students and new graduates.
  const visibleNav = useMemo(() => nav.filter((n) => n.id !== "programs" || studentMode), [studentMode]);
  const screenIds = useMemo(() => visibleNav.map((n) => n.id), [visibleNav]);
  const [appVersion, setAppVersion] = useState<string | null>(null);

  const [activeViewId, setActiveViewId] = useState<number | null>(null);
  const [viewRequest, setViewRequest] = useState<{ filter: model.JobFilter; id: number | null } | null>(null);
  const [focusJob, setFocusJob] = useState<{ id: number; title: string; userState: model.UserState } | null>(null);

  // Counts move when a fetch or extraction run ends.
  const tick = `${progress.running}${progress.finishedAt}${pipeline.active}${pipeline.done}`;
  const { views, refresh: refreshViews } = useSavedSearches(activeViewId, screen === "inbox", tick);
  const activeView = views.find((v) => v.id === activeViewId) ?? null;

  // The app always lands on "Bugün" (the last screen is still stored, but no longer restored);
  // show the wizard on a fresh setup.
  useEffect(() => {
    AppService.Onboarding()
      .then((o) => o.show && setWizardOpen(true))
      .catch(() => {});
    SystemService.Info()
      .then((info) => setAppVersion(info.version))
      .catch(() => {});
  }, []);
  useEffect(() => {
    if (!studentMode && screen === "programs") setScreen("today");
  }, [studentMode, screen]);
  const go = useCallback((s: Screen) => {
    setScreen(s);
    AppService.SetUIState(SCREEN_KEY, s).catch(() => {});
  }, []);

  useCommand("open-onboarding", () => setWizardOpen(true));

  const openView = useCallback(
    (v: model.SavedSearch) => {
      go("inbox");
      setActiveViewId(v.id);
      setViewRequest({ filter: v.filter, id: v.id });
      SavedSearchService.MarkViewed(v.id)
        .catch(() => {})
        .then(refreshViews);
    },
    [go, refreshViews],
  );

  const showAllInbox = useCallback(() => {
    go("inbox");
    if (activeViewId !== null) {
      setActiveViewId(null);
      setViewRequest({ filter: defaultFilter(), id: null });
    }
  }, [go, activeViewId]);

  const openJob = useCallback(
    (j: model.JobSummary) => {
      go("inbox");
      setActiveViewId(null);
      setFocusJob({ id: j.id, title: j.title, userState: j.userState });
    },
    [go],
  );

  // A clicked reminder notification opens its job (Go emits "remind:open").
  useRemindOpen(
    useCallback((r) => openJob({ id: r.jobId, title: r.title, userState: r.state } as model.JobSummary), [openJob]),
  );

  const cycleTheme = useCallback(() => {
    const order: Theme[] = ["system", "light", "dark"];
    const next = order[(order.indexOf(currentTheme()) + 1) % order.length];
    setTheme(next);
    toast(`Tema: ${themeLabels[next]}`);
  }, []);

  const fetchAll = useCallback(() => {
    SourceService.FetchAll()
      .then(() => toast("İlanlar çekiliyor…"))
      .catch((e) => toast(errText(e), "error"));
  }, []);

  // Global shortcuts. Cmd/Ctrl+K works while typing; "?" does not steal text input.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const m = isMac ? e.metaKey : e.ctrlKey;
      if (m && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((o) => !o);
        return;
      }
      if (m && !e.shiftKey && !e.altKey && e.key >= "1" && e.key <= String(screenIds.length)) {
        e.preventDefault();
        go(screenIds[Number(e.key) - 1]);
        return;
      }
      if (!m && !e.altKey && e.key === "?" && !isTyping(e)) {
        e.preventDefault();
        setShortcutsOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [go, screenIds]);

  // The inbox owns the filter, so inbox-bound actions switch to it and then
  // hand over to the screen's own confirm flow.
  const inboxAction = useCallback(
    (cmd: CommandName) => {
      go("inbox");
      setTimeout(() => emitCommand(cmd), 30);
    },
    [go],
  );

  const items: PaletteItem[] = useMemo(() => {
    const screens: PaletteItem[] = visibleNav.map(({ id, label, icon: Icon }, i) => ({
      id: `screen:${id}`,
      group: "Ekranlar",
      label,
      hint: "Ekrana git",
      shortcut: [mod, String(i + 1)],
      icon: <Icon size={14} />,
      keywords: id === "today" ? "bugün özet pano otomatik pilot haftalık" : id === "inbox" ? "ilanlar inbox" : id === "settings" ? "ayarlar sağlayıcı veri yedek" : id,
      run: () => (id === "inbox" ? showAllInbox() : go(id)),
    }));
    const actions: PaletteItem[] = [
      { id: "act:fetch", group: "Eylemler", label: "Tümünü çek", hint: "Tüm kaynaklardan ilan çek", icon: <RefreshCw size={14} />, keywords: "fetch yenile güncelle", run: fetchAll },
      { id: "act:match", group: "Eylemler", label: "Eşleştir", hint: "Listedeki ilanları profile göre puanla", icon: <Target size={14} />, keywords: "puan uygunluk match", run: () => inboxAction("match-filtered") },
      { id: "act:extract", group: "Eylemler", label: "Ayrıştır", hint: "Listedeki ilanların alanlarını çıkar", icon: <Sparkles size={14} />, keywords: "extract çıkar", run: () => inboxAction("extract-filtered") },
      { id: "act:url", group: "Eylemler", label: "URL ile ekle", hint: "Bir ilan adresini elle ekle", icon: <Link2 size={14} />, keywords: "link adres ekle", run: () => inboxAction("add-url") },
      { id: "act:email", group: "Eylemler", label: "E-posta ile ekle", hint: "İş alarmı e-postalarından (.eml/.mbox, IMAP) ilan ekle", icon: <Mail size={14} />, keywords: "eposta mail alarm linkedin kariyer indeed glassdoor youthall eml mbox imap", run: () => inboxAction("email-import") },
      { id: "act:save", group: "Eylemler", label: "Filtreyi görünüm olarak kaydet", hint: "Sol menüye ekler", icon: <Bookmark size={14} />, keywords: "kayıtlı arama smart view", run: () => inboxAction("save-view") },
      { id: "act:search", group: "Eylemler", label: "İlanlarda ara", hint: "Arama kutusuna git", icon: <Inbox size={14} />, run: () => inboxAction("focus-search") },
      { id: "act:theme", group: "Eylemler", label: "Tema değiştir", hint: "Sistem / açık / koyu", icon: <Moon size={14} />, keywords: "karanlık aydınlık dark light", run: cycleTheme },
      { id: "act:backup", group: "Eylemler", label: "Yedek al ve veri ayarları", hint: "Ayarlar, Veri bölümü", icon: <Download size={14} />, keywords: "export dışa aktar yedekle sıfırla", run: () => go("settings") },
      { id: "act:wizard", group: "Eylemler", label: "Kurulum sihirbazını aç", icon: <Wand2 size={14} />, keywords: "onboarding başlangıç", run: () => setWizardOpen(true) },
      { id: "act:help", group: "Eylemler", label: "Klavye kısayollarını göster", icon: <HelpCircle size={14} />, shortcut: ["?"], keywords: "yardım shortcuts", run: () => setShortcutsOpen(true) },
    ];
    const saved: PaletteItem[] = views.map((v) => ({
      id: `view:${v.id}`,
      group: "Görünümler",
      label: v.name,
      hint: v.new > 0 ? `${v.total} ilan, ${v.new} yeni` : `${v.total} ilan`,
      icon: <Bookmark size={14} />,
      run: () => openView(v),
    }));
    return [...screens, ...actions, ...saved];
  }, [views, go, showAllInbox, openView, fetchAll, cycleTheme, inboxAction, visibleNav]);

  return (
    <div className="flex h-full">
      <aside className={cn("flex shrink-0 flex-col border-r border-grid bg-paper", railCollapsed ? "w-[52px]" : "w-[180px]")}>
        {/* On macOS the traffic lights sit in this strip. */}
        <div className={cn("shrink-0", isMac ? "h-10" : "h-3")} style={dragStyle} />
        <div className={cn("flex items-center gap-2 pb-3 text-[15px] font-[750] tracking-tight", railCollapsed ? "justify-center px-0" : "px-4")}>
          <Logo size={railCollapsed ? 22 : 18} />
          {!railCollapsed && <span>Vardiya</span>}
        </div>
        <nav className="flex min-h-0 flex-col overflow-y-auto scroll-thin" aria-label="Ekranlar">
          {visibleNav.map(({ id, label, icon: Icon }) => {
            const selected = screen === id && (id !== "inbox" || activeViewId === null);
            return (
              <div key={id}>
                <button
                  type="button"
                  onClick={() => (id === "inbox" ? showAllInbox() : go(id))}
                  aria-current={selected ? "page" : undefined}
                  title={railCollapsed ? label : undefined}
                  className={cn(
                    "relative flex h-8 w-full items-center gap-2.5 text-left text-[13px] cursor-default",
                    railCollapsed ? "justify-center" : "px-4",
                    selected ? "font-semibold text-lacivert" : "text-muted hover:bg-hover hover:text-ink",
                  )}
                >
                  {/* The punch-card notch: a 3px hi-vis tick on the left edge. */}
                  {selected && <span aria-hidden className="absolute inset-y-1 left-0 w-[3px] bg-hivis" />}
                  <Icon size={15} strokeWidth={selected ? 2.1 : 1.8} className="shrink-0" />
                  {!railCollapsed && label}
                </button>
                {id === "inbox" && !railCollapsed && (
                  <SavedViewsNav
                    views={views}
                    activeId={screen === "inbox" ? activeViewId : null}
                    onOpen={openView}
                    onDeleted={(deleted) => {
                      if (deleted === activeViewId) setActiveViewId(null);
                    }}
                  />
                )}
              </div>
            );
          })}
        </nav>
        <div className={cn("mt-auto flex gap-2 py-3 text-[12px] text-subtle", railCollapsed ? "flex-col items-center" : "items-end justify-between px-4")}>
          {!railCollapsed &&
            (progress.running ? (
              <div className="flex items-center gap-1.5 text-muted">
                <Loader2 size={12} className="animate-spin" />
                <span>
                  Çekiliyor {progress.done}/{progress.total}
                </span>
              </div>
            ) : (
              <div className="flex flex-col leading-tight">
                <span>{appVersion ? `Sürüm ${appVersion}` : "Sürüm"}</span>
                <span>Yerel veri</span>
              </div>
            ))}
          <div className={cn("flex gap-1", railCollapsed && "flex-col")}>
            <button
              type="button"
              onClick={() => setPaletteOpen(true)}
              className="flex h-6 cursor-default items-center rounded-sm border border-grid-strong/60 px-1.5 text-[11px] font-semibold text-muted hover:text-ink"
              title="Komut paleti"
            >
              {isMac ? "⌘K" : "Ctrl K"}
            </button>
            <button
              type="button"
              onClick={toggleRail}
              className="flex h-6 w-6 cursor-default items-center justify-center rounded-sm text-muted hover:bg-hover hover:text-ink"
              title={railCollapsed ? "Menüyü genişlet" : "Menüyü daralt"}
              aria-label={railCollapsed ? "Menüyü genişlet" : "Menüyü daralt"}
            >
              {railCollapsed ? <PanelLeftOpen size={14} /> : <PanelLeftClose size={14} />}
            </button>
          </div>
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        <UpdateBanner />
        {/* All screens stay mounted so the inbox keeps filters and scroll. */}
        <div className={cn("min-h-0 flex-1", screen === "today" ? "flex" : "hidden")}>
          <TodayPage
            active={screen === "today" && !paletteOpen && !wizardOpen}
            refreshKey={tick}
            studentMode={studentMode}
            onOpenJob={(id, title, userState) => {
              go("inbox");
              setActiveViewId(null);
              setFocusJob({ id, title, userState: userState as model.UserState });
            }}
            onPrepare={(id) => {
              setPackageJobId(id);
              go("applications");
            }}
            onOpenSettings={() => go("settings")}
            onOpenTracker={() => go("tracker")}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "inbox" ? "flex" : "hidden")}>
          <InboxPage
            progress={progress}
            pipeline={pipeline}
            matching={matching}
            active={screen === "inbox" && !paletteOpen && !wizardOpen}
            onOpenProfile={() => go("profile")}
            profile={userProfile}
            viewRequest={viewRequest}
            activeView={activeView}
            focusJob={focusJob}
            onPrepare={(id) => {
              setPackageJobId(id);
              go("applications");
            }}
            refreshKey={inboxRefresh}
            onViewSaved={(v) => {
              setActiveViewId(v.id);
              refreshViews();
            }}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "applications" ? "flex" : "hidden")}>
          <ApplicationsPage
            jobId={packageJobId}
            active={screen === "applications"}
            onOpen={setPackageJobId}
            onOpenProfile={() => go("profile")}
            onOpenSettings={() => go("settings")}
            onChanged={() => setInboxRefresh((v) => v + 1)}
            onOpenInbox={() => { go("inbox"); setActiveViewId(null); }}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "tracker" ? "flex" : "hidden")}>
          <TrackerPage active={screen === "tracker"} />
        </div>
        {studentMode && (
          <div className={cn("min-h-0 flex-1", screen === "programs" ? "flex" : "hidden")}>
            <ProgramsPage active={screen === "programs"} />
          </div>
        )}
        <div className={cn("min-h-0 flex-1", screen === "insights" ? "flex" : "hidden")}>
          <InsightsPage
            active={screen === "insights"}
            onOpenInbox={() => { go("inbox"); setActiveViewId(null); }}
            onOpenJob={(id, title) => {
              go("inbox");
              setActiveViewId(null);
              setFocusJob({ id, title, userState: "" as model.UserState });
            }}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "profile" ? "flex" : "hidden")}>
          <ProfilePage key={`profile-${epoch}`} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "sources" ? "flex" : "hidden")}>
          <SourcesPage progress={progress} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "settings" ? "flex" : "hidden")}>
          <SettingsPage key={`settings-${epoch}`} />
        </div>
        <StatusBar fetch={progress} pipeline={pipeline} matching={matching} />
      </main>

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} items={items} onOpenJob={openJob} />
      <ShortcutsOverlay open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
      <Onboarding
        open={wizardOpen}
        fetch={progress}
        onClose={(changed, landToday) => {
          setWizardOpen(false);
          if (changed) setEpoch((n) => n + 1);
          if (landToday) go("today");
        }}
      />
      <Toaster />
    </div>
  );
}
