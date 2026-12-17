import { useEffect, useState } from "react";
import { Badge } from "../../components/ui/badge";
import { ProgramsService, type ProgramLink } from "./api";

/** Inbox badge: this posting belongs to a program the user tracks. */
export function ProgramBadge({ company, title }: { company: string; title: string }) {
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
  }, [company, title]);
  if (!link) return null;
  return (
    <Badge tone={link.status === "open" ? "success" : "accent"} title={`${link.company}: ${link.name}`}>
      {link.status === "open" ? "Takip ettiğin program, başvurular açık" : "Takip ettiğin program"}
    </Badge>
  );
}
