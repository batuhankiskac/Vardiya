import { useState } from "react";
import { CheckCircle2, FlaskConical } from "lucide-react";
import { SourceService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { addableATS } from "../../lib/labels";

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

/** "Şirket ekle": ATS type + board slug; "Test et" fetches the board once without storing anything. */
export function AddCompanyDialog({ open, onClose, onAdded }: Props) {
  const [name, setName] = useState("");
  const [ats, setAts] = useState("greenhouse");
  const [board, setBoard] = useState("");
  const [region, setRegion] = useState("");
  const [probe, setProbe] = useState<Probe | null>(null);
  const [testedKey, setTestedKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const key = `${ats}|${board.trim()}|${region}`;
  const tested = probe !== null && testedKey === key;
  const hint = addableATS.find((a) => a.value === ats)?.hint ?? "";

  const test = () => {
    setBusy(true);
    setError("");
    setProbe(null);
    SourceService.TestCompany(ats as model.ATS, board.trim(), ats === "lever" ? region : "")
      .then((r) => {
        setProbe(r as Probe);
        setTestedKey(key);
      })
      .catch((e) => setError(String(e)))
      .finally(() => setBusy(false));
  };

  const add = () => {
    setBusy(true);
    SourceService.AddCompany(name.trim(), ats as model.ATS, board.trim(), ats === "lever" ? region : "")
      .then((slug) => {
        setName("");
        setBoard("");
        setProbe(null);
        onAdded(slug);
        onClose();
      })
      .catch((e) => setError(String(e)))
      .finally(() => setBusy(false));
  };

  return (
    <Dialog open={open} title="Şirket ekle" onClose={onClose}>
      <div className="space-y-3 text-[13px]">
        <p className="text-muted">Şirketin kariyer sayfasının kullandığı ATS türünü ve pano adını (slug) gir. Önce "Test et" ile panonun gerçekten çalıştığını doğrula.</p>
        <div className="grid grid-cols-[110px_1fr] items-center gap-x-3 gap-y-2">
          <label>Şirket adı</label>
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="İsteğe bağlı (boşsa slug kullanılır)" />
          <label>ATS</label>
          <Select value={ats} onValueChange={setAts} options={addableATS.map((a) => ({ value: a.value, label: a.label }))} />
          <label>Pano adı (slug)</label>
          <Input value={board} onChange={(e) => setBoard(e.target.value)} placeholder="örn. trendyol" spellCheck={false} />
          {ats === "lever" && (
            <>
              <label>Lever bölgesi</label>
              <Select
                value={region}
                onValueChange={setRegion}
                options={[
                  { value: "", label: "Varsayılan (api.lever.co)" },
                  { value: "eu", label: "AB (api.eu.lever.co)" },
                ]}
              />
            </>
          )}
        </div>
        <div className="text-[12px] text-subtle">{hint}</div>
        {probe && (
          <div className="border-l-2 border-ok py-1 pl-3">
            <div className="flex items-center gap-1.5 font-semibold text-ok">
              <CheckCircle2 size={14} /> Pano çalışıyor
            </div>
            <dl className="mt-1 flex gap-5 text-muted">
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.jobs}</dd>
                <dt>ilan</dt>
              </div>
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.turkey}</dd>
                <dt>Türkiye</dt>
              </div>
              <div className="flex gap-1">
                <dd className="font-semibold text-ink">{probe.remote}</dd>
                <dt>uzaktan</dt>
              </div>
              {probe.internships > 0 && (
                <div className="flex gap-1">
                  <dd className="font-semibold text-ink">{probe.internships}</dd>
                  <dt>staj ilanı</dt>
                </div>
              )}
            </dl>
            {probe.sample.length > 0 && (
              <ul className="mt-1 text-[12px] text-muted">
                {probe.sample.map((t, i) => (
                  <li key={i} className="truncate">
                    {t}
                  </li>
                ))}
              </ul>
            )}
            {probe.jobs === 0 && <div className="mt-1 text-warning">Pano var ama şu an açık ilan yok.</div>}
          </div>
        )}
        {error && <div className="text-risk selectable">{error}</div>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Vazgeç
          </Button>
          <Button variant="outline" disabled={busy || !board.trim()} onClick={test}>
            <FlaskConical size={13} /> Test et
          </Button>
          <Button variant="primary" disabled={busy || !tested} onClick={add} title={tested ? "" : "Önce testi geçmeli"}>
            Ekle
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
