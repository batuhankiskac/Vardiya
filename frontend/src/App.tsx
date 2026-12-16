import { useState } from "react";
import { Inbox, Database, Loader2 } from "lucide-react";
import { cn } from "./lib/cn";
import { useFetchProgress } from "./lib/useFetchProgress";
import { dragStyle, isMac } from "./lib/platform";
import { InboxPage } from "./features/inbox/InboxPage";
import { SourcesPage } from "./features/sources/SourcesPage";

type Screen = "inbox" | "sources";

const nav: Array<{ id: Screen; label: string; icon: typeof Inbox }> = [
  { id: "inbox", label: "Gelen Kutusu", icon: Inbox },
  { id: "sources", label: "Kaynaklar", icon: Database },
];

export default function App() {
  const [screen, setScreen] = useState<Screen>("inbox");
  const progress = useFetchProgress();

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
            <span>v0.1 · yerel veri</span>
          )}
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        {/* Both screens stay mounted so the inbox keeps filters and scroll. */}
        <div className={cn("min-h-0 flex-1", screen === "inbox" ? "flex" : "hidden")}>
          <InboxPage progress={progress} active={screen === "inbox"} />
        </div>
        <div className={cn("min-h-0 flex-1", screen === "sources" ? "flex" : "hidden")}>
          <SourcesPage progress={progress} />
        </div>
      </main>
    </div>
  );
}
