import { Badge, type BadgeTone } from "../../components/ui/badge";
import { useT, type MessageKey } from "../../i18n";

/** Display data of the quality flags computed by internal/quality (message keys, translated at render time). */
export const flagMeta: Record<string, { label: MessageKey; tone: BadgeTone; hint: MessageKey }> = {
  suspicious: { label: "inbox.flags.suspicious", tone: "danger", hint: "inbox.flags.suspiciousHint" },
  stale: { label: "inbox.flags.stale", tone: "outline", hint: "inbox.flags.staleHint" },
  duplicate: { label: "inbox.flags.duplicate", tone: "outline", hint: "inbox.flags.duplicateHint" },
  no_apply_link: { label: "inbox.flags.noApplyLink", tone: "warning", hint: "inbox.flags.noApplyLinkHint" },
};

const order = ["suspicious", "stale", "no_apply_link", "duplicate"];

/**
 * Small flag badges. In the list (compact) the duplicate badge is short and
 * the explanation lives in the title; the detail pane spells each one out.
 */
export function FlagBadges({ codes, compact = false }: { codes: string[] | null | undefined; compact?: boolean }) {
  const t = useT();
  const list = order.filter((c) => (codes ?? []).includes(c));
  if (list.length === 0) return null;
  return (
    <>
      {list.map((c) => {
        const m = flagMeta[c];
        return (
          <Badge key={c} tone={m.tone} title={t(m.hint)}>
            {compact && c === "duplicate" ? t("inbox.flags.duplicateShort") : compact && c === "no_apply_link" ? t("inbox.flags.noApplyLinkShort") : t(m.label)}
          </Badge>
        );
      })}
    </>
  );
}
