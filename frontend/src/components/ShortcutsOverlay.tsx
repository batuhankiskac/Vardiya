import { Dialog } from "./ui/dialog";
import { Kbd } from "./ui/kbd";
import { isMac } from "../lib/platform";

export const mod = isMac ? "⌘" : "Ctrl";

interface Group {
  title: string;
  rows: Array<{ keys: string[]; label: string }>;
}

const groups: Group[] = [
  {
    title: "Genel",
    rows: [
      { keys: [mod, "K"], label: "Komut paleti" },
      { keys: ["?"], label: "Bu kısayol listesi" },
      { keys: [mod, "1…9"], label: "Ekranlar arasında geç (menü sırasıyla)" },
      { keys: ["Esc"], label: "Pencereyi veya paleti kapat" },
    ],
  },
  {
    title: "Gelen Kutusu",
    rows: [
      { keys: ["J", "↓"], label: "Sonraki ilan" },
      { keys: ["K", "↑"], label: "Önceki ilan" },
      { keys: ["/"], label: "Ara" },
      { keys: ["S"], label: "Kaydet / kaydı kaldır" },
      { keys: ["H"], label: "Gizle / geri getir" },
      { keys: ["O", "Enter"], label: "İlanı tarayıcıda aç" },
    ],
  },
  {
    title: "Komut paleti",
    rows: [
      { keys: ["↑", "↓"], label: "Sonuçlar arasında gez" },
      { keys: ["Enter"], label: "Seçileni çalıştır" },
      { keys: ["Esc"], label: "Kapat" },
    ],
  },
];

export function ShortcutsOverlay({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <Dialog open={open} title="Klavye kısayolları" onClose={onClose} className="w-[480px]">
      <div className="flex flex-col gap-4">
        {groups.map((g) => (
          <section key={g.title}>
            <h3 className="mb-1 text-[13px] font-semibold text-muted">{g.title}</h3>
            {g.rows.map((r) => (
              <div key={r.label} className="flex items-center justify-between border-b border-grid py-1.5 text-[13px] last:border-b-0">
                <span>{r.label}</span>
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
