import { Badge, type BadgeTone } from "../../components/ui/badge";

/** Display data of the quality flags computed by internal/quality. */
export const flagMeta: Record<string, { label: string; tone: BadgeTone; hint: string }> = {
  suspicious: { label: "Şüpheli", tone: "danger", hint: "İlan şüpheli görünüyor" },
  stale: { label: "Eski", tone: "warning", hint: "İlan eski olabilir" },
  duplicate: { label: "Diğer kaynaklarda da var", tone: "outline", hint: "Aynı ilan diğer kaynaklarda da var" },
  no_apply_link: { label: "Bağlantı yok", tone: "warning", hint: "Başvuru bağlantısı yok" },
};

const order = ["suspicious", "stale", "no_apply_link", "duplicate"];

/**
 * Small flag badges. In the list (compact) the duplicate badge is short and
 * the explanation lives in the title; the detail pane spells each one out.
 */
export function FlagBadges({ codes, compact = false }: { codes: string[] | null | undefined; compact?: boolean }) {
  const list = order.filter((c) => (codes ?? []).includes(c));
  if (list.length === 0) return null;
  return (
    <>
      {list.map((c) => {
        const m = flagMeta[c];
        return (
          <Badge key={c} tone={m.tone} title={m.hint}>
            {compact && c === "duplicate" ? "Çoklu" : compact && c === "no_apply_link" ? "Link yok" : m.label}
          </Badge>
        );
      })}
    </>
  );
}
