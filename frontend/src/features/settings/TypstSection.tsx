import { useEffect, useState } from "react";
import { ApplyService, type ApplyStatus } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";

/** Typst (CV rendering) and the optional faithfulness check of application packages. */
export function TypstSection() {
  const [st, setSt] = useState<ApplyStatus | null>(null);
  const [path, setPath] = useState("");
  const [msg, setMsg] = useState("");

  const load = () =>
    ApplyService.Status().then((s) => {
      setSt(s);
      setPath(s.customPath);
    });
  useEffect(() => {
    load().catch((e) => setMsg(errText(e)));
  }, []);

  const savePath = () =>
    ApplyService.SetTypstPath(path.trim())
      .then((s) => {
        setSt(s);
        setMsg(s.typstOk ? "Typst bulundu." : "");
      })
      .catch((e) => setMsg(errText(e)));

  return (
    <div className="space-y-3 rounded-lg border border-border bg-elevated px-4 py-3 text-[12.5px]">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium">Typst</span>
        {st && (st.typstOk ? <Badge tone="success">{st.typstVersion}</Badge> : <Badge tone="danger">Bulunamadı</Badge>)}
        {st?.typstOk && <span className="min-w-0 truncate text-[12px] text-subtle">{st.typstPath}</span>}
      </div>
      {st && !st.typstOk && <p className="selectable text-[12px] text-warning">{st.typstError || st.installHint}</p>}
      <div className="flex items-center gap-2">
        <Input className="flex-1" value={path} placeholder="Özel typst yolu (boş bırakırsan PATH'te aranır)" spellCheck={false} onChange={(e) => setPath(e.target.value)} />
        <Button size="sm" variant="outline" onClick={savePath}>
          Kaydet
        </Button>
      </div>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-0.5"
          checked={st?.entailment ?? true}
          onChange={(e) => {
            ApplyService.SetEntailment(e.target.checked).then(load).catch((er) => setMsg(errText(er)));
          }}
        />
        <span>
          Yeniden yazılan CV maddelerini ucuz modelle de doğrula
          <span className="block text-[11.5px] text-muted">"Toplu" sağlayıcıyla tek çağrı; kaynak olgunun desteklemediği ifadeleri işaretler. Kod tabanlı doğrulama bundan bağımsız her zaman çalışır.</span>
        </span>
      </label>
      {msg && <p className="selectable text-[12px] text-muted">{msg}</p>}
    </div>
  );
}
