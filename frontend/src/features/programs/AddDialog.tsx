import { useState } from "react";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { toast } from "../../lib/toast";
import { useT } from "../../i18n";
import { ProgramsService, ProgramType, monthLongName, programTypes, typeLabel } from "./api";

/** "Program ekle": from a Youthall page URL or by hand. */
export function AddDialog({ open, onClose, onAdded, onLate }: { open: boolean; onClose: () => void; onAdded: (id: number) => void; /** Added after the dialog was cancelled: refresh the list only. */ onLate: () => void }) {
  const t = useT();
  const typeOptions = programTypes.map((value) => ({ value, label: typeLabel(value) }));
  const monthOptions = [{ value: "0", label: t("programs.add.monthUnknown") }, ...Array.from({ length: 12 }, (_, i) => ({ value: String(i + 1), label: monthLongName(i) }))];
  const [url, setUrl] = useState("");
  const [company, setCompany] = useState("");
  const [name, setName] = useState("");
  const [type, setType] = useState("summer_internship");
  const [month, setMonth] = useState("0");
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const req = useLatestRequest(); // ignores the result of a cancelled request
  const close = () => {
    req.invalidate();
    setBusy(false);
    setError("");
    onClose();
  };
  const done = (id: number) => {
    onAdded(id);
    setUrl("");
    setCompany("");
    setName("");
    setLink("");
    close();
  };
  const run = (fn: () => Promise<number>) => {
    const isLatest = req.begin();
    setBusy(true);
    setError("");
    fn()
      .then((id) => {
        toast(t("programs.add.added"), "success");
        if (isLatest()) done(id);
        else onLate();
      })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(false));
  };

  return (
    <Dialog open={open} title={t("programs.add.title")} onClose={close}>
      <div className="space-y-4 text-[13px]">
        <div className="space-y-1.5">
          <label className="text-[12px] text-muted">{t("programs.add.urlLabel")}</label>
          <div className="flex gap-2">
            <Input aria-label={t("programs.add.urlLabel")} value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://www.youthall.com/tr/yetenek-programlari/…" className="flex-1" />
            <Button variant="primary" disabled={busy || !url.trim()} onClick={() => run(() => ProgramsService.AddFromURL(url))}>
              {t("common.add")}
            </Button>
          </div>
        </div>
        <div className="border-t border-border pt-3 space-y-2">
          <div className="text-[12px] text-muted">{t("programs.add.manual")}</div>
          <Input value={company} onChange={(e) => setCompany(e.target.value)} placeholder={t("programs.add.company")} />
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("programs.add.name")} />
          <div className="flex gap-2">
            <Select aria-label={t("common.kind")} className="flex-1" value={type} onValueChange={setType} options={typeOptions} />
            <Select className="flex-1" value={month} onValueChange={setMonth} options={monthOptions} title={t("programs.add.typicalMonth")} />
          </div>
          <Input value={link} onChange={(e) => setLink(e.target.value)} placeholder={t("programs.add.officialPage")} />
          <Button
            variant="primary"
            disabled={busy || !company.trim() || !name.trim()}
            onClick={() =>
              run(() =>
                ProgramsService.Add({
                  company,
                  name,
                  type: type as ProgramType,
                  classes: [],
                  newGradOk: false,
                  location: "",
                  startMonth: Number(month),
                  endMonth: Number(month),
                  url: link,
                  notes: "",
                }),
              )
            }
          >
            {t("common.save")}
          </Button>
        </div>
        {error && <p className="text-[13px] text-risk">{error}</p>}
      </div>
    </Dialog>
  );
}
