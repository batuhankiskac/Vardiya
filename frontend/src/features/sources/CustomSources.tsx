import { useEffect, useState } from "react";
import { AlertCircle, FolderOpen } from "lucide-react";
import { SourceService } from "../../lib/api";
import { errText } from "../../lib/errors";
import type { CustomSourcesInfo } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";

/**
 * Footer of the Sources screen: where YAML source definitions live, a button
 * to open that folder, and every definition file with its parse error (a
 * broken file never stops the app, it is only listed here).
 */
export function CustomSources() {
  const t = useT();
  const [info, setInfo] = useState<CustomSourcesInfo | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    SourceService.CustomSources()
      .then(setInfo)
      .catch((e) => setError(errText(e)));
  }, []);

  if (!info) return error ? <section className="selectable border-t border-grid px-6 py-4 text-[13px] text-risk">{error}</section> : null;
  const entries = info.entries ?? [];
  const open = () =>
    SourceService.OpenCustomSourcesFolder()
      .then(() => setError(""))
      .catch((e) => setError(t("sources.custom.openFailed", { error: errText(e) })));

  return (
    <section className="border-t border-grid px-6 py-4 text-[13px]">
      <div className="flex flex-wrap items-baseline gap-3">
        <h2 className="text-[18px] font-bold">{t("sources.custom.title")}</h2>
        <span className="text-[12px] text-subtle">{t("sources.custom.hint")}</span>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <span className="text-muted">{t("sources.custom.folder")}:</span>
        <code className="selectable rounded-sm bg-hover px-1.5 py-0.5 text-[12px]">{info.dir}</code>
        <Button size="sm" variant="outline" onClick={open}>
          <FolderOpen size={12} />
          {t("sources.custom.open")}
        </Button>
      </div>
      {error && <div className="mt-2 text-risk selectable">{error}</div>}
      {entries.length === 0 ? (
        <div className="mt-2 text-subtle">{t("sources.custom.none")}</div>
      ) : (
        <ul className="mt-2 space-y-1">
          {entries.map((e) => (
            <li key={`${e.origin}:${e.file}`} className="flex flex-wrap items-baseline gap-2">
              <span className="font-mono text-[12px]">{e.file}</span>
              <Badge tone="outline">{t(e.origin === "bundled" ? "sources.custom.bundled" : "sources.custom.user")}</Badge>
              {e.error ? (
                <span className="flex items-start gap-1 text-risk selectable" title={t("sources.custom.broken")}>
                  <AlertCircle size={13} className="mt-0.5 shrink-0" />
                  <span>{e.error}</span>
                </span>
              ) : (
                <span className="text-muted">{e.name}</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
