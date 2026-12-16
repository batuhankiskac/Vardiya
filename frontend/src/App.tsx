import { useState } from "react";
import { Inbox, Database, FileText, Lightbulb, Loader2, Settings, User } from "lucide-react";
import { cn } from "./lib/cn";
import { useFetchProgress } from "./lib/useFetchProgress";
import { usePipelineProgress } from "./lib/usePipelineProgress";
import { useMatchProgress } from "./lib/useMatchProgress";
import { StatusBar } from "./components/StatusBar";
import { dragStyle, isMac } from "./lib/platform";
import { InboxPage } from "./features/inbox/InboxPage";
import { SourcesPage } from "./features/sources/SourcesPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { ProfilePage } from "./features/profile/ProfilePage";
import { InsightsPage } from "./features/insights/InsightsPage";
import { ApplicationsPage } from "./features/applications/ApplicationsPage";

type Screen = "inbox" | "applications" | "insights" | "profile" | "sources" | "settings";

const nav: Array<{ id: Screen; label: string; icon: typeof Inbox }> = [
  { id: "inbox", label: "Gelen Kutusu", icon: Inbox },
  { id: "applications", label: "Başvurular", icon: FileText },
  { id: "insights", label: "İçgörüler", icon: Lightbulb },
  { id: "profile", label: "Profil", icon: User },
  { id: "sources", label: "Kaynaklar", icon: Database },
  { id: "settings", label: "Ayarlar", icon: Settings },
];

export default function App() {
  const [screen, setScreen] = useState<Screen>("inbox");
  const [packageJobId, setPackageJobId] = useState<number | null>(null);
  const [inboxRefresh, setInboxRefresh] = useState(0);
  const progress = useFetchProgress();
  const pipeline = usePipelineProgress();
  const matching = useMatchProgress();

  return (
    <div className="flex h-full">
      <aside className="flex w-[188px] shrink-0 flex-col border-r border-border bg-panel">
        {/* On macOS the traffic lights sit in this strip. */}
        <div className={cn("shrink-0", isMac ? "h-10" : "h-3")} style={dragStyle} />
        <div className="px-4 pb-2 text-[13px] font-semibold tracking-tight">Vardiya</div>
        <nav className="flex flex-col gap-0.5 px-2">
          {nav.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => setScreen(id)}
              className={cn(
                "flex h-7 items-center gap-2 rounded-md px-2 text-left text-[13px] cursor-default",
                screen === id ? "bg-selected text-fg font-medium" : "text-muted hover:bg-hover hover:text-fg",
              )}
            >
              <Icon size={15} strokeWidth={1.8} />
              {label}
            </button>
          ))}
        </nav>
        <div className="mt-auto px-3 py-3 text-[11px] text-subtle">
          {progress.running ? (
            <div className="flex items-center gap-1.5 text-muted">
              <Loader2 size={12} className="animate-spin" />
              Çekiliyor {progress.done}/{progress.total}
            </div>
          ) : (
            <span>v0.4 · yerel veri</span>
          )}
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        {/* Both screens stay mounted so the inbox keeps filters and scroll. */}
        <div className={cn("min-h-0 flex-1", screen === "inbox" ? "flex" : "hidden")}>
          <InboxPage progress={progress} pipeline={pipeline} matching={matching} active={screen === "inbox"} onOpenProfile={() => setScreen("profile")}
            onPrepare={(id) => {
              setPackageJobId(id);
              setScreen("applications");
            }}
            refreshKey={inboxRefresh}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "applications" ? "flex" : "hidden")}>
          <ApplicationsPage
            jobId={packageJobId}
            active={screen === "applications"}
            onOpen={setPackageJobId}
            onOpenProfile={() => setScreen("profile")}
            onOpenSettings={() => setScreen("settings")}
            onChanged={() => setInboxRefresh((v) => v + 1)}
          />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "insights" ? "flex" : "hidden")}>
          <InsightsPage active={screen === "insights"} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "profile" ? "flex" : "hidden")}>
          <ProfilePage />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "sources" ? "flex" : "hidden")}>
          <SourcesPage progress={progress} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "settings" ? "flex" : "hidden")}>
          <SettingsPage />
        </div>
        <StatusBar fetch={progress} pipeline={pipeline} matching={matching} />
      </main>
    </div>
  );
}
