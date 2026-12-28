import { useState } from "react";
import { CheckCircle2, FlaskConical } from "lucide-react";
import { SourceService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { addableATS } from "../../lib/labels";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { cn } from "../../lib/cn";
import { useT } from "../../i18n";

interface Probe {
  jobs: number;
  turkey: number;
  remote: number;
  internships: number;
  sample: string[];
}

interface Props {
  open: boolean;
  onClose: () => void;
  onAdded: (slug: string) => void;
}

/** "Add company": ATS type + board slug; "Test et" fetches the board once without storing anything. */
export function AddCompanyDialog({ open, onClose, onAdded }: Props) {
  const t = useT();
  const [name, setName] = useState("");
  const [ats, setAts] = useState("greenhouse");
  const [board, setBoard] = useState("");
  const [region, setRegion] = useState("");
  const [probe, setProbe] = useState<Probe | null>(null);
  const [testedKey, setTestedKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const req = useLatestRequest(); // an answer after closing must not touch the dialog opened again

  const key = `${ats}|${board.trim()}|${region}`;
  const tested = probe !== null && testedKey === key;
  // SmartRecruiters answers with an empty list for a company it does not know too.
  const unsure = ats === "smartrecruiters" && probe?.jobs === 0;
  const hint = addableATS.find((a) => a.value === ats)?.hint ?? "";

  const test = () => {
    const isLatest = req.begin();
    setBusy(true);
    setError("");
    setProbe(null);
    SourceService.TestCompany(ats as model.ATS, board.trim(), ats === "lever" ? region : "")
      .then((r) => {
        if (!isLatest()) return;
        setProbe({ ...r, sample: r.sample ?? [] });
        setTestedKey(key);
      })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(false));
  };

  const add = () => {
    const isLatest = req.begin();
    setBusy(true);
    setError("");
    SourceService.AddCompany(name.trim(), ats as model.ATS, board.trim(), ats === "lever" ? region : "")
      .then((slug) => {
        onAdded(slug);
        // The added company leaves the form; what was typed since stays.
        setName((cur) => (cur === name ? "" : cur));
        setBoard((cur) => (cur === board ? "" : cur));
        if (!isLatest()) return;
        setProbe(null);
        onClose();
      })
      .catch((e) => (isLatest() ? setError(errText(e)) : toast(errText(e), "error")))
      .finally(() => isLatest() && setBusy(false));
  };

  const close = () => {
    req.invalidate();
    setBusy(false);
    setError("");
    onClose();
  };

  return (
    <Dialog open={open} title={t("sources.add.title")} onClose={close}>
      <div className="space-y-3 text-[13px]">
        <p className="text-muted">{t("sources.add.intro")}</p>
        <div className="grid grid-cols-[110px_1fr] items-center gap-x-3 gap-y-2">
          <label>{t("sources.add.name")}</label>
          <Input aria-label={t("sources.add.name")} value={name} onChange={(e) => setName(e.target.value)} placeholder={t("sources.add.namePlaceholder")} />
          <label>ATS</label>
          <Select aria-label="ATS" value={ats} onValueChange={setAts} options={addableATS.map((a) => ({ value: a.value, label: a.label }))} />
          <label>{t("sources.add.board")}</label>
          <Input aria-label={t("sources.add.board")} value={board} onChange={(e) => setBoard(e.target.value)} placeholder={t("sources.add.boardPlaceholder")} spellCheck={false} />
          {ats === "lever" && (
            <>
              <label>{t("sources.add.region")}</label>
              <Select
                aria-label={t("sources.add.region")}
                value={region}
                onValueChange={setRegion}
                options={[
                  { value: "", label: t("sources.add.regionDefault") },
                  { value: "eu", label: t("sources.add.regionEu") },
                ]}
              />
            </>
          )}
        </div>
        <div className="text-[12px] text-subtle">{hint}</div>
        {tested && (
          <div className={cn("border-l-2 py-1 pl-3", unsure ? "border-warning" : "border-ok")}>
            {!unsure && (
              <div className="flex items-center gap-1.5 font-semibold text-ok">
                <CheckCircle2 size={14} /> {t("sources.add.works")}
              </div>
            )}
            <dl className="mt-1 flex gap-5 text-muted">
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.jobs}</dd>
                <dt>{t("sources.add.jobs")}</dt>
              </div>
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.turkey}</dd>
                <dt>{t("sources.add.turkey")}</dt>
              </div>
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.remote}</dd>
                <dt>{t("sources.add.remote")}</dt>
              </div>
              {probe.internships > 0 && (
                <div className="flex gap-1">
                  <dd className="font-semibold text-ink">{probe.internships}</dd>
                  <dt>{t("sources.add.internships")}</dt>
                </div>
              )}
            </dl>
            {probe.sample.length > 0 && (
              <ul className="mt-1 text-[12px] text-muted">
                {probe.sample.map((s, i) => (
                  <li key={i} className="truncate">
                    {s}
                  </li>
                ))}
              </ul>
            )}
            {probe.jobs === 0 && <div className="mt-1 text-warning">{t(unsure ? "sources.add.noJobsOrName" : "sources.add.noJobs")}</div>}
          </div>
        )}
        {error && <div className="text-risk selectable">{error}</div>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={close}>
            {t("common.cancel")}
          </Button>
          <Button variant="outline" disabled={busy || !board.trim()} onClick={test}>
            <FlaskConical size={13} /> {t("sources.add.test")}
          </Button>
          <Button variant="primary" disabled={busy || !tested} onClick={add} title={tested ? "" : t("sources.add.testFirst")}>
            {t("common.add")}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
