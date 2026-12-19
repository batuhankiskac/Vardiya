import { Dialog } from "./ui/dialog";
import { Kbd } from "./ui/kbd";
import { isMac } from "../lib/platform";
import { useT, type MessageKey } from "../i18n";

export const mod = isMac ? "⌘" : "Ctrl";

interface Group {
  title: MessageKey;
  rows: Array<{ keys: string[]; label: MessageKey }>;
}

const groups: Group[] = [
  {
    title: "components.shortcuts.general",
    rows: [
      { keys: [mod, "K"], label: "components.shortcuts.palette" },
      { keys: ["?"], label: "components.shortcuts.thisList" },
      { keys: [mod, "1…9"], label: "components.shortcuts.switchScreen" },
      { keys: ["Esc"], label: "components.shortcuts.closeWindow" },
    ],
  },
  {
    title: "components.shortcuts.inbox",
    rows: [
      { keys: ["J", "↓"], label: "components.shortcuts.nextJob" },
      { keys: ["K", "↑"], label: "components.shortcuts.prevJob" },
      { keys: ["/"], label: "components.shortcuts.search" },
      { keys: ["S"], label: "components.shortcuts.save" },
      { keys: ["H"], label: "components.shortcuts.hide" },
      { keys: ["O", "Enter"], label: "components.shortcuts.openInBrowser" },
    ],
  },
  {
    title: "components.shortcuts.paletteGroup",
    rows: [
      { keys: ["↑", "↓"], label: "components.shortcuts.moveResults" },
      { keys: ["Enter"], label: "components.shortcuts.runSelected" },
      { keys: ["Esc"], label: "components.shortcuts.close" },
    ],
  },
];

export function ShortcutsOverlay({ open, onClose }: { open: boolean; onClose: () => void }) {
  const t = useT();
  return (
    <Dialog open={open} title={t("components.shortcuts.title")} onClose={onClose} className="w-[480px]">
      <div className="flex flex-col gap-4">
        {groups.map((g) => (
          <section key={g.title}>
            <h3 className="mb-1 text-[13px] font-semibold text-muted">{t(g.title)}</h3>
            {g.rows.map((r) => (
              <div key={r.label} className="flex items-center justify-between border-b border-grid py-1.5 text-[13px] last:border-b-0">
                <span>{t(r.label)}</span>
                <span className="flex items-center gap-1">
                  {r.keys.map((k) => (
                    <Kbd key={k}>{k}</Kbd>
                  ))}
                </span>
              </div>
            ))}
          </section>
        ))}
      </div>
    </Dialog>
  );
}
