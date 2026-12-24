import { useEffect, useState } from "react";
import { Badge } from "../../components/ui/badge";
import { useT } from "../../i18n";
import { ProgramsService, type ProgramLink } from "./api";
import { programStatus } from "../../lib/vocab.generated";

/** Inbox badge: this posting belongs to a program the user tracks. */
export function ProgramBadge({ company, title, refreshKey }: { company: string; title: string; refreshKey: boolean }) {
  const t = useT();
  const [link, setLink] = useState<ProgramLink | null>(null);
  useEffect(() => {
    let live = true;
    setLink(null);
    ProgramsService.LinkForJob(company, title)
      .then((l) => live && setLink(l))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [company, title, refreshKey]);
  if (!link) return null;
  return (
    <Badge tone={link.status === programStatus.Open ? "success" : "accent"} title={`${link.company}: ${link.name}`}>
      {link.status === programStatus.Open ? t("programs.badge.open") : t("programs.badge.tracked")}
    </Badge>
  );
}
