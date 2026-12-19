import { apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { useT } from "../../i18n";
import { ScrollArea } from "../../components/ui/scroll-area";

function Group({ title, hint, items, tone }: { title: string; hint: string; items: apply.Keyword[]; tone: "danger" | "warning" | "success" }) {
  const t = useT();
  return (
    <section>
      <h3 className="text-[13px] font-semibold">
        {title} <span className="font-normal text-subtle">({items.length})</span>
      </h3>
      <p className="mt-0.5 mb-2 text-[12px] text-muted">{hint}</p>
      {items.length === 0 ? (
        <p className="text-[12px] text-subtle">{t("applications.keywords.none")}</p>
      ) : (
        <ul className="space-y-1">
          {items.map((k) => (
            <li key={k.term} className="selectable flex flex-wrap items-center gap-1.5 text-[13px]">
              <Badge tone={tone}>{k.term}</Badge>
              <span className="text-[12px] text-subtle">{k.required ? t("applications.keywords.required") : t("applications.keywords.bonus")}</span>
              {(k.factIds ?? []).map((id) => (
                <code key={id} className="rounded-xs bg-hover px-1 text-[12px] text-muted">
                  {id}
                </code>
              ))}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** Posting keywords against the profile and the CV. Gaps are honest: nothing is added automatically. */
export function KeywordsTab({ view }: { view: apply.View }) {
  const t = useT();
  const kws = view.keywords ?? [];
  const by = (s: string) => kws.filter((k) => k.status === s);
  return (
    <ScrollArea className="flex-1">
      <div className="max-w-[760px] space-y-6 px-6 py-4">
        <Group
          title={t("applications.keywords.missingTitle")}
          hint={t("applications.keywords.missingHint")}
          items={by("missing")}
          tone="danger"
        />
        <Group
          title={t("applications.keywords.hiddenTitle")}
          hint={t("applications.keywords.hiddenHint")}
          items={by("hidden")}
          tone="warning"
        />
        <Group title={t("applications.keywords.shownTitle")} hint={t("applications.keywords.shownHint")} items={by("shown")} tone="success" />
        {kws.length === 0 && <p className="text-[13px] text-subtle">{t("applications.keywords.empty")}</p>}
      </div>
    </ScrollArea>
  );
}
