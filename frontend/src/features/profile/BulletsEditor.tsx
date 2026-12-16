import { Plus } from "lucide-react";
import type { profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { IdTag, TagsInput, TextArea, Toolbar, moved } from "./fields";

/** Editable list of citable bullets; every bullet keeps its stable ID. */
export function BulletsEditor({ bullets, onChange }: { bullets: profile.Bullet[] | null; onChange: (b: profile.Bullet[]) => void }) {
  const list = bullets ?? [];
  const patch = (i: number, p: Partial<profile.Bullet>) => onChange(list.map((b, k) => (k === i ? { ...b, ...p } : b)));
  return (
    <div className="mt-3">
      <div className="mb-1 text-[11.5px] text-muted">Maddeler (her biri kanıt olarak anılabilir)</div>
      <div className="space-y-2">
        {list.map((b, i) => (
          <div key={b.id || `nb-${i}`} className="rounded-md border border-border/70 bg-panel/50 p-2">
            <div className="mb-1 flex items-center gap-2">
              <IdTag id={b.id} />
              <span className="flex-1" />
              <Toolbar index={i} count={list.length} onMove={(d) => onChange(moved(list, i, d))} onRemove={() => onChange(list.filter((_, k) => k !== i))} />
            </div>
            <TextArea rows={2} value={b.text} onChange={(e) => patch(i, { text: e.target.value })} placeholder="Ne yaptın? Yalnızca doğru olanı yaz; sayıları ve araçları açıkça belirt." />
            <div className="mt-1.5">
              <TagsInput value={b.tech} onChange={(tech) => patch(i, { tech })} placeholder="Bu maddede geçen teknolojiler (virgülle)" />
            </div>
          </div>
        ))}
      </div>
      <Button size="sm" variant="ghost" className="mt-1.5" onClick={() => onChange([...list, { id: "", text: "", tech: [] }])}>
        <Plus size={12} />
        Madde ekle
      </Button>
    </div>
  );
}
