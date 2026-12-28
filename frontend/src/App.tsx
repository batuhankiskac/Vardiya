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
import { isTyping } from "./lib/dom";
import { useProfile } from "./lib/useProfile";
import { isStudentMode } from "./lib/stage";
import { AppService, JobsClipped, SavedSearchService, SourceService, SystemService, model } from "./lib/api";
import { Events } from "@wailsio/runtime";
import { useFetchProgress } from "./lib/useFetchProgress";
import { usePipelineProgress } from "./lib/usePipelineProgress";
import { useMatchProgress } from "./lib/useMatchProgress";
import { useBackgroundToasts } from "./lib/useBackgroundToasts";
import { emitCommand, useCommand, type CommandName } from "./lib/commands";
import { currentTheme, setTheme, themeLabels, type Theme } from "./lib/theme";
import { Toaster, toast } from "./lib/toast";
import { ConfirmHost, confirmAction } from "./lib/confirm";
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
import { ProfilePage, hasUnsavedProfile } from "./features/profile/ProfilePage";
import { InsightsPage } from "./features/insights/InsightsPage";
import { ApplicationsPage } from "./features/applications/ApplicationsPage";
import { TrackerPage } from "./features/tracker/TrackerPage";
import { ProgramsPage } from "./features/programs/ProgramsPage";
import { Onboarding } from "./features/onboarding/Onboarding";
import { SavedViewsNav } from "./features/saved/SavedViewsNav";
import { useSavedSearches } from "./features/saved/useSavedSearches";
import { defaultFilter } from "./features/saved/viewFilter";
import { useLocale, t } from "./i18n";

type Screen = "today" | "inbox" | "applications" | "tracker" | "programs" | "insights" | "profile" | "sources" | "settings";

// Labels come from app.nav.<id> at render time (see navLabel).
const nav: Array<{ id: Screen; icon: typeof Inbox }> = [
  { id: "today", icon: CalendarCheck },
  { id: "inbox", icon: Inbox },
  { id: "applications", icon: FileText },
  { id: "tracker", icon: Kanban },
  { id: "programs", icon: CalendarRange },
  { id: "insights", icon: Lightbulb },
  { id: "profile", icon: User },
  { id: "sources", icon: Database },
  { id: "settings", icon: Settings },
];

const navLabel = (id: Screen) => t(`app.nav.${id}`);

const RAIL_KEY = "vardiya.rail-collapsed";

export default function App() {
  // Subscribing here re-renders the whole (unmemoised) tree on a language switch.
  const locale = useLocale();
  const [screen, setScreen] = useState<Screen>("today");
  const [packageJobId, setPackageJobId] = useState<number | null>(null);
  const [inboxRefresh, setInboxRefresh] = useState(0);
  const progress = useFetchProgress();
  const pipeline = usePipelineProgress();
  const matching = useMatchProgress();
  useBackgroundToasts(progress, pipeline, matching);
  // The browser extension added a posting: say so and show it in the inbox.
  useEffect(
    () =>
      Events.On(JobsClipped, (ev) => {
        toast(t(ev.data.created ? "common.toast.clipped" : "common.toast.clippedAgain", { title: ev.data.title }), "success");
        setInboxRefresh((v) => v + 1);
      }),
    [],
  );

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
  // A failed load keeps the last known profile (and toasts the error), so the
  // stage derivation below never reads an error as a blank profile.
  const { profile: userProfile } = useProfile(`${epoch}:${screen === "profile"}`);
  const studentMode = isStudentMode(userProfile);
  // Programs (internship/new-grad programmes) only make sense for students and new graduates.
  const visibleNav = useMemo(() => nav.filter((n) => n.id !== "programs" || studentMode), [studentMode]);
  const screenIds = useMemo(() => visibleNav.map((n) => n.id), [visibleNav]);
  const [appVersion, setAppVersion] = useState<string | null>(null);

  const [activeViewId, setActiveViewId] = useState<number | null>(null);
  const [viewDrifted, setViewDrifted] = useState(false); // the list shows something else than the view
  const [viewRequest, setViewRequest] = useState<{ filter: model.JobFilter; id: number | null } | null>(null);
  const [focusJob, setFocusJob] = useState<{ id: number; title: string; userState: model.UserState } | null>(null);

  // Counts move when a fetch, extraction or scoring run ends.
  const tick = `${progress.running}${progress.finishedAt}${pipeline.active}${pipeline.done}`;
  const { views, refresh: refreshViews } = useSavedSearches(activeViewId, screen === "inbox" && !viewDrifted, `${tick}${matching.active}`);
  const activeView = views.find((v) => v.id === activeViewId) ?? null;

  // The app always lands on "Bugün"; show the wizard on a fresh setup.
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
  }, []);

  // The profile screen is reloaded after the wizard.
  const openWizard = useCallback(async () => {
    if (!hasUnsavedProfile() || (await confirmAction(t("app.confirmWizard"), t("common.continue")))) setWizardOpen(true);
  }, []);
  useCommand("open-onboarding", openWizard);

  const openView = useCallback(
    (v: model.SavedSearch) => {
      go("inbox");
      setActiveViewId(v.id);
      setViewRequest({ filter: v.filter, id: v.id });
      SavedSearchService.MarkViewed(v.id)
        .catch(() => {})
        .then(() => refreshViews());
    },
    [go, refreshViews],
  );

  const showAllInbox = useCallback(() => {
    go("inbox");
    if (activeViewId !== null) {
      setActiveViewId(null);
      setViewRequest({ filter: defaultFilter(), id: null });
    } else {
      emitCommand("inbox-home");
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
    toast(t("app.themeToast", { theme: themeLabels[next] }));
  }, []);

  const fetchAll = useCallback(() => {
    SourceService.FetchAll()
      .then(() => toast(t("app.fetchStarted")))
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
  // hand over to the screen's own confirm flow. The command goes out from an
  // effect, i.e. after React committed the screen switch: handlers that touch
  // the DOM (focusing the search box) need the inbox visible, and a command
  // whose screen is not mounted yet waits in the bus queue instead of getting
  // lost. No arbitrary delay is involved.
  const [pendingCommand, setPendingCommand] = useState<CommandName | null>(null);
  const inboxAction = useCallback(
    (cmd: CommandName) => {
      go("inbox");
      setPendingCommand(cmd);
    },
    [go],
  );
  useEffect(() => {
    if (pendingCommand === null) return;
    setPendingCommand(null);
    emitCommand(pendingCommand);
  }, [pendingCommand]);

  const items: PaletteItem[] = useMemo(() => {
    const screens: PaletteItem[] = visibleNav.map(({ id, icon: Icon }, i) => ({
      id: `screen:${id}`,
      group: "screens",
      label: navLabel(id),
      hint: t("app.palette.goToScreen"),
      shortcut: [mod, String(i + 1)],
      icon: <Icon size={14} />,
      keywords: id === "today" ? t("app.keywords.today") : id === "inbox" ? t("app.keywords.inbox") : id === "settings" ? t("app.keywords.settings") : id,
      run: () => (id === "inbox" ? showAllInbox() : go(id)),
    }));
    const actions: PaletteItem[] = [
      { id: "act:fetch", group: "actions", label: t("app.actions.fetch.label"), hint: t("app.actions.fetch.hint"), icon: <RefreshCw size={14} />, keywords: t("app.actions.fetch.keywords"), run: fetchAll },
      { id: "act:match", group: "actions", label: t("app.actions.match.label"), hint: t("app.actions.match.hint"), icon: <Target size={14} />, keywords: t("app.actions.match.keywords"), run: () => inboxAction("match-filtered") },
      { id: "act:extract", group: "actions", label: t("app.actions.extract.label"), hint: t("app.actions.extract.hint"), icon: <Sparkles size={14} />, keywords: t("app.actions.extract.keywords"), run: () => inboxAction("extract-filtered") },
      { id: "act:url", group: "actions", label: t("app.actions.url.label"), hint: t("app.actions.url.hint"), icon: <Link2 size={14} />, keywords: t("app.actions.url.keywords"), run: () => inboxAction("add-url") },
      { id: "act:email", group: "actions", label: t("app.actions.email.label"), hint: t("app.actions.email.hint"), icon: <Mail size={14} />, keywords: t("app.actions.email.keywords"), run: () => inboxAction("email-import") },
      { id: "act:save", group: "actions", label: t("app.actions.save.label"), hint: t("app.actions.save.hint"), icon: <Bookmark size={14} />, keywords: t("app.actions.save.keywords"), run: () => inboxAction("save-view") },
      { id: "act:search", group: "actions", label: t("app.actions.search.label"), hint: t("app.actions.search.hint"), icon: <Inbox size={14} />, run: () => inboxAction("focus-search") },
      { id: "act:theme", group: "actions", label: t("app.actions.theme.label"), hint: t("app.actions.theme.hint"), icon: <Moon size={14} />, keywords: t("app.actions.theme.keywords"), run: cycleTheme },
      { id: "act:backup", group: "actions", label: t("app.actions.backup.label"), hint: t("app.actions.backup.hint"), icon: <Download size={14} />, keywords: t("app.actions.backup.keywords"), run: () => go("settings") },
      { id: "act:wizard", group: "actions", label: t("app.actions.wizard.label"), icon: <Wand2 size={14} />, keywords: t("app.actions.wizard.keywords"), run: openWizard },
      { id: "act:help", group: "actions", label: t("app.actions.help.label"), icon: <HelpCircle size={14} />, shortcut: ["?"], keywords: t("app.actions.help.keywords"), run: () => setShortcutsOpen(true) },
    ];
    const saved: PaletteItem[] = views.map((v) => ({
      id: `view:${v.id}`,
      group: "views",
      label: v.name,
      hint: v.new > 0 ? t("app.palette.viewCountNew", { count: v.total, new: v.new }) : t("app.palette.viewCount", { count: v.total }),
      icon: <Bookmark size={14} />,
      run: () => openView(v),
    }));
    return [...screens, ...actions, ...saved];
  }, [views, go, showAllInbox, openView, fetchAll, cycleTheme, inboxAction, openWizard, visibleNav, locale]);

  return (
    <div className="flex h-full">
      {/* First, as every other dialog lies above it: Escape goes to the last modal of the page. */}
      <Onboarding
        open={wizardOpen}
        fetch={progress}
        onClose={(changed, landToday) => {
          setWizardOpen(false);
          if (changed) setEpoch((n) => n + 1);
          if (landToday) go("today");
        }}
      />
      <aside className={cn("flex shrink-0 flex-col border-r border-grid bg-paper", railCollapsed ? "w-[52px]" : "w-[180px]")}>
        {/* On macOS the traffic lights sit in this strip. */}
        <div className={cn("shrink-0", isMac ? "h-10" : "h-3")} style={dragStyle} />
        <div className={cn("flex items-center gap-2 pb-3 text-[15px] font-[750] tracking-tight", railCollapsed ? "justify-center px-0" : "px-4")}>
          <Logo size={railCollapsed ? 22 : 18} />
          {!railCollapsed && <span>Vardiya</span>}
        </div>
        <nav className="flex min-h-0 flex-col overflow-y-auto scroll-thin" aria-label={t("app.navLabel")}>
          {visibleNav.map(({ id, icon: Icon }) => {
            const label = navLabel(id);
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
                      if (deleted !== activeViewId) return;
                      setActiveViewId(null);
                      setViewRequest({ filter: defaultFilter(), id: null });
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
                <span>{t("app.rail.fetching", { done: progress.done, total: progress.total })}</span>
              </div>
            ) : (
              <div className="flex flex-col leading-tight">
                <span>{appVersion ? t("app.rail.versionN", { version: appVersion }) : t("app.rail.version")}</span>
                <span>{t("app.rail.localData")}</span>
              </div>
            ))}
          <div className={cn("flex gap-1", railCollapsed && "flex-col")}>
            <button
              type="button"
              onClick={() => setPaletteOpen(true)}
              className="flex h-6 cursor-default items-center rounded-sm border border-grid-strong/60 px-1.5 text-[11px] font-semibold text-muted hover:text-ink"
              title={t("components.palette.title")}
            >
              {isMac ? "⌘K" : "Ctrl K"}
            </button>
            <button
              type="button"
              onClick={toggleRail}
              className="flex h-6 w-6 cursor-default items-center justify-center rounded-sm text-muted hover:bg-hover hover:text-ink"
              title={railCollapsed ? t("app.rail.expand") : t("app.rail.collapse")}
              aria-label={railCollapsed ? t("app.rail.expand") : t("app.rail.collapse")}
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
            matching={matching}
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
            onViewDrift={setViewDrifted}
            focusJob={focusJob}
            onOpenAdded={(id, title) => openJob({ id, title, userState: "" as model.UserState } as model.JobSummary)}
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
            onChanged={() => {
              setInboxRefresh((v) => v + 1);
              refreshViews();
            }}
            onOpenInbox={showAllInbox}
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
            onOpenInbox={showAllInbox}
            onOpenJob={(id, title) => {
              go("inbox");
              setActiveViewId(null);
              setFocusJob({ id, title, userState: "" as model.UserState });
            }}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "profile" ? "flex" : "hidden")}>
          <ProfilePage key={`profile-${epoch}`} active={screen === "profile"} onOpenSettings={() => go("settings")} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "sources" ? "flex" : "hidden")}>
          <SourcesPage progress={progress} active={screen === "sources"} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "settings" ? "flex" : "hidden")}>
          <SettingsPage key={`settings-${epoch}`} active={screen === "settings"} />
        </div>
        <StatusBar fetch={progress} pipeline={pipeline} matching={matching} />
      </main>

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} items={items} onOpenJob={openJob} />
      <ShortcutsOverlay open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
      <ConfirmHost />
      <Toaster atTop={wizardOpen} />
    </div>
  );
}
