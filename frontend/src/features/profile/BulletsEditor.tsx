import { Plus } from "lucide-react";
import type { profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";
import { IdTag, TagsInput, TextArea, Toolbar, moved } from "./fields";

/** Editable list of citable bullets; every bullet keeps its stable ID. */
export function BulletsEditor({ bullets, onChange }: { bullets: profile.Bullet[] | null; onChange: (b: profile.Bullet[]) => void }) {
  const t = useT();
  const list = bullets ?? [];
  const patch = (i: number, p: Partial<profile.Bullet>) => onChange(list.map((b, k) => (k === i ? { ...b, ...p } : b)));
  return (
    <div className="mt-3">
      <div className="mb-1 text-[12px] text-muted">{t("profile.bullets.title")}</div>
      <div className="space-y-2">
        {list.map((b, i) => (
          <div key={b.id || `nb-${i}`} className="border-l-2 border-grid py-1 pl-3">
            <div className="mb-1 flex items-center gap-2">
              <IdTag id={b.id} />
              <span className="flex-1" />
              <Toolbar index={i} count={list.length} onMove={(d) => onChange(moved(list, i, d))} onRemove={() => onChange(list.filter((_, k) => k !== i))} />
            </div>
            <TextArea rows={2} value={b.text} onChange={(e) => patch(i, { text: e.target.value })} placeholder={t("profile.bullets.textPlaceholder")} />
            <div className="mt-1.5">
              <TagsInput value={b.tech} onChange={(tech) => patch(i, { tech })} placeholder={t("profile.bullets.techPlaceholder")} />
            </div>
          </div>
        ))}
      </div>
      <Button size="sm" variant="ghost" className="mt-1.5" onClick={() => onChange([...list, { id: "", text: "", tech: [] }])}>
        <Plus size={12} />
        {t("profile.bullets.add")}
      </Button>
    </div>
  );
}
