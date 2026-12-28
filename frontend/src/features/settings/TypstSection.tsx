import { useEffect, useState } from "react";
import { ApplyService, type ApplyStatus } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { TypstInstall } from "../../components/TypstInstall";
import { errText } from "../../lib/errors";
import { useStoredValue } from "../../lib/useQueue";
import { useLocale, useT, whenLocaleSaved } from "../../i18n";

/** Typst (CV rendering) and the optional faithfulness check of application packages. */
export function TypstSection() {
  const t = useT();
  const locale = useLocale();
  const [st, setSt] = useState<ApplyStatus | null>(null);
  const [path, setPath] = useState("");
  const [msg, setMsg] = useState("");

  const { value: entailment, change, loaded } = useStoredValue<boolean>(
    true,
    (on: boolean) => ApplyService.SetEntailment(on),
    (e) => setMsg(errText(e)),
  );

  const load = () =>
    ApplyService.Status().then((s) => {
      setSt(s);
      setPath(s.customPath);
      loaded(s.entailment);
    });
  useEffect(() => {
    load().catch((e) => setMsg(errText(e)));
  }, []);
  // The install hint is rendered by Go in the stored UI language; a typed path stays.
  useEffect(() => {
    whenLocaleSaved().then(() => ApplyService.Status()).then(setSt).catch(() => {});
  }, [locale]);

  const savePath = () =>
    ApplyService.SetTypstPath(path.trim())
      .then((s) => {
        setSt(s);
        setMsg(s.typstOk ? t("settings.typst.found") : "");
      })
      .catch((e) => setMsg(errText(e)));

  return (
    <div className="space-y-3 border-y border-grid py-3 text-[13px]">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-semibold">Typst</span>
        {st && (st.typstOk ? <Badge tone="success">{st.typstVersion}</Badge> : <Badge tone="danger">{t("settings.providers.notFound")}</Badge>)}
        {st?.typstOk && <span className="min-w-0 truncate text-[12px] text-subtle">{st.typstPath}</span>}
      </div>
      {st && !st.typstOk && (
        <div className="text-[12px]">
          <TypstInstall
            status={st}
            onStatus={(s) => {
              setSt(s);
              setPath(s.customPath);
              setMsg(s.typstOk ? t("settings.typst.found") : "");
            }}
          />
        </div>
      )}
      <div className="flex items-center gap-2">
        <Input className="flex-1" value={path} placeholder={t("settings.typst.pathPlaceholder")} spellCheck={false} onChange={(e) => setPath(e.target.value)} />
        <Button size="sm" variant="outline" onClick={savePath}>
          {t("common.save")}
        </Button>
      </div>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-0.5"
          checked={entailment}
          onChange={(e) => change(e.target.checked)}
        />
        <span>
          {t("settings.typst.entailment")}
          <span className="block text-[12px] text-muted">{t("settings.typst.entailmentHint")}</span>
        </span>
      </label>
      {msg && <p className="selectable text-[12px] text-muted">{msg}</p>}
    </div>
  );
}
