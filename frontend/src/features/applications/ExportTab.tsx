import { useEffect, useRef, useState } from "react";
import { FileText, Languages, Loader2, UserRound } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { CopyButton } from "../../components/CopyButton";
import { tRich, useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  /** Changes when the screen is opened again. */
  visit: number;
}

/** Export extras: plain-text CV, LinkedIn suggestion, CV in the other language. */
export function ExportTab({ jobId, view, visit }: Props) {
  const t = useT();
  const [plain, setPlain] = useState("");
  const [li, setLi] = useState<apply.LinkedInResult | null>(null);
  const [variant, setVariant] = useState<apply.LangVariant | null>(null);
  const [busy, setBusy] = useState<string[]>([]); // running actions
  const [error, setError] = useState("");
  const other = view.lang === "tr" ? "en" : "tr";
  const otherName = other === "tr" ? t("applications.lang.tr") : t("applications.lang.en");

  // The tab stays mounted while another one is open, so that a running call and
  // its result are not lost. Texts made from an older CV go, late ones too.
  // A new letter, answer or status does not make the CV older.
  const cv = JSON.stringify([view.lang, view.template, view.stale, view.selection, view.bullets]);
  const version = useRef(cv);
  useEffect(() => {
    version.current = cv;
    setPlain("");
    setVariant(null);
  }, [cv]);

  const ifCurrent = <T,>(set: (v: T) => void) => {
    const at = version.current;
    return (v: T) => {
      if (version.current === at) set(v);
    };
  };

  // Name, phone and links are not part of the package: on the way back from the
  // profile the CV text is read again (free), and texts made from an older one go.
  const shown = useRef(false);
  shown.current = !!plain || !!variant;
  const basis = useRef("");
  const setText = ifCurrent<string>((text) => {
    if (basis.current && basis.current !== text) setVariant(null);
    basis.current = text;
    setPlain((p) => p && text);
  });
  useEffect(() => {
    if (shown.current) ApplyService.PlainTextCV(jobId).then(setText).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visit, jobId]);

  // A call that fails after the screen was left is still told.
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => void (gone.current = true);
  }, []);

  const run = <T,>(key: string, p: Promise<T>, set: (v: T) => void) => {
    setBusy((b) => [...b, key]);
    setError("");
    p.then(set)
      .catch((e) => (gone.current ? toast(errText(e), "error") : setError(errText(e))))
      .finally(() => setBusy((b) => b.filter((k) => k !== key)));
  };

  return (
    <ScrollArea className="min-w-0 flex-1">
      <div className="max-w-[820px] space-y-6 px-6 py-5">
        {error && <div className="selectable border-l-2 border-risk bg-risk/8 px-3 py-1.5 text-[13px] text-risk">{error}</div>}

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <FileText size={14} className="text-muted" />
            <h2 className="text-[18px] font-bold">{t("applications.export.plainTitle")}</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy.includes("plain")} onClick={() => run("plain", ApplyService.PlainTextCV(jobId), ifCurrent((v: string) => (setPlain(v), setText(v))))}>
              {busy.includes("plain") && <Loader2 size={12} className="animate-spin" />}
              {plain ? t("applications.export.refresh") : t("applications.export.create")}
            </Button>
            <CopyButton text={plain} />
          </div>
          <p className="text-[12px] text-muted">{t("applications.export.plainHint")}</p>
          {plain && <TextArea rows={14} readOnly value={plain} spellCheck={false} className="font-mono text-[12px]" />}
        </section>

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <UserRound size={14} className="text-muted" />
            <h2 className="text-[18px] font-bold">{t("applications.export.linkedinTitle")}</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy.includes("li")} onClick={() => run("li", ApplyService.LinkedIn(jobId, !!li), setLi)}>
              {busy.includes("li") && <Loader2 size={12} className="animate-spin" />}
              {li ? t("applications.letter.rewrite") : t("applications.export.suggest")}
            </Button>
          </div>
          <p className="text-[12px] text-muted">{t("applications.export.linkedinHint")}</p>
          {li && (
            <div className="space-y-2 rounded-sm border border-border bg-paper p-3">
              <div className="flex items-center gap-2 text-[12px] text-subtle">
                {t("applications.export.headline", { count: [...li.headline].length })}
                <span className="flex-1" />
                <CopyButton text={li.headline} />
              </div>
              <p className="selectable text-[13px] font-semibold">{li.headline}</p>
              <div className="flex items-center gap-2 text-[12px] text-subtle">
                {t("applications.export.about", { count: li.about.split(/\s+/).filter(Boolean).length })}
                <span className="flex-1" />
                <CopyButton text={li.about} />
              </div>
              <p className="selectable text-[13px] leading-relaxed whitespace-pre-wrap">{li.about}</p>
              <Flags flags={li.flags} />
              <p className="text-[12px] text-subtle">{t("applications.shared.basedOn")} {(li.factIds ?? []).join(", ") || t("applications.export.none")}</p>
            </div>
          )}
        </section>

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <Languages size={14} className="text-muted" />
            <h2 className="text-[18px] font-bold">{t("applications.export.langTitle", { lang: otherName })}</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy.includes("lang")} onClick={() => run("lang", ApplyService.CVInLanguage(jobId, other, !!variant), ifCurrent((v: apply.LangVariant) => (setVariant(v), void ApplyService.PlainTextCV(jobId).then((x) => (basis.current = x)).catch(() => {}))))}>
              {busy.includes("lang") && <Loader2 size={12} className="animate-spin" />}
              {variant ? t("applications.export.regen") : t("applications.export.createLang", { lang: otherName })}
            </Button>
          </div>
          <p className="text-[12px] text-muted">{t("applications.export.otherHint")}</p>
          {variant && (
            <div className="space-y-2 rounded-sm border border-border bg-paper p-3 text-[13px]">
              <p className="selectable">
                {tRich("applications.export.savedAs", { path: <code>{variant.path}</code> }, variant.pages)}
              </p>
              {(variant.warnings ?? []).map((w) => (
                <p key={w} className="text-warning">
                  {w}
                </p>
              ))}
              {variant.missingLabels > 0 && <p className="text-warning">{t("applications.export.missingLabels", { count: variant.missingLabels })}</p>}
              {(variant.flagErrors > 0 || variant.flagWarns > 0) && (
                <p className={variant.flagErrors > 0 ? "text-danger" : "text-warning"}>
                  {t("applications.export.validator", { errors: variant.flagErrors, warns: variant.flagWarns })}
                </p>
              )}
              <ul className="space-y-1.5">
                {(variant.bullets ?? []).map((b) => (
                  <li key={b.factId}>
                    <span className="selectable">{b.text}</span>
                    <Flags flags={b.flags} />
                  </li>
                ))}
              </ul>
              <div className="flex justify-end">
                <CopyButton text={variant.text} label={t("applications.export.copyPlain")} />
              </div>
            </div>
          )}
        </section>
      </div>
    </ScrollArea>
  );
}
