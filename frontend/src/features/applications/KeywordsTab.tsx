import { apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";

function Group({ title, hint, items, tone }: { title: string; hint: string; items: apply.Keyword[]; tone: "danger" | "warning" | "success" }) {
  return (
    <section>
      <h3 className="text-[12.5px] font-semibold">
        {title} <span className="font-normal text-subtle">({items.length})</span>
      </h3>
      <p className="mt-0.5 mb-2 text-[12px] text-muted">{hint}</p>
      {items.length === 0 ? (
        <p className="text-[12px] text-subtle">Yok.</p>
      ) : (
        <ul className="space-y-1">
          {items.map((k) => (
            <li key={k.term} className="selectable flex flex-wrap items-center gap-1.5 text-[12.5px]">
              <Badge tone={tone}>{k.term}</Badge>
              <span className="text-[11px] text-subtle">{k.required ? "aranan" : "artı"}</span>
              {(k.factIds ?? []).map((id) => (
                <code key={id} className="rounded bg-hover px-1 text-[11px] text-muted">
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
  const kws = view.keywords ?? [];
  const by = (s: string) => kws.filter((k) => k.status === s);
  return (
    <ScrollArea className="flex-1">
      <div className="mx-auto max-w-[760px] space-y-6 px-6 py-4">
        <Group
          title="Profilinde olmayanlar (dürüst eksikler)"
          hint="İlan bunları istiyor ama ana profilinde yok. CV'ye eklenmez; gerçekten biliyorsan önce Profil ekranına yaz."
          items={by("missing")}
          tone="danger"
        />
        <Group
          title="Profilinde var, CV'de görünmüyor"
          hint="Yanındaki olgu kimlikleri bu beceriyi gösteren maddeleri belirtir; CV sekmesinden ekleyebilirsin."
          items={by("hidden")}
          tone="warning"
        />
        <Group title="CV'de görünenler" hint="İlandaki bu yetenekler CV metninde geçiyor." items={by("shown")} tone="success" />
        {kws.length === 0 && <p className="text-[12.5px] text-subtle">İlanda çıkarılmış yetenek yok. Gelen Kutusu'nda ilanı ayrıştırırsan burada karşılaştırma görünür.</p>}
      </div>
    </ScrollArea>
  );
}
