import { useEffect, useState } from "react";
import { SystemService, UpdateService, type update } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";

type Result = update.Result;

/** Settings → Güncellemeler: manual check, daily auto-check switch, link to the release page. No auto-install. */
export function UpdateSection() {
  const [version, setVersion] = useState("");
  const [auto, setAuto] = useState(true);
  const [res, setRes] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    SystemService.Info()
      .then((i) => setVersion(i.version))
      .catch(() => {});
    UpdateService.AutoEnabled()
      .then(setAuto)
      .catch(() => {});
    UpdateService.Latest()
      .then((r) => r.status && setRes(r))
      .catch(() => {});
  }, []);

  const check = () => {
    setBusy(true);
    setError("");
    UpdateService.Check()
      .then(setRes)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="border-y border-grid">
      <div className="flex flex-wrap items-center gap-3 border-b border-grid py-3 text-[13px]">
        <span>Sürüm {version || "…"}</span>
        <Button variant="outline" onClick={check} disabled={busy}>
          {busy ? "Denetleniyor…" : "Güncellemeleri denetle"}
        </Button>
        {res?.status === "up-to-date" && <span className="text-[12px] text-muted">Güncelsin ({res.latest}).</span>}
        {res?.status === "unavailable" && <span className="text-[12px] text-muted">Denetlenemedi (çevrimdışı olabilirsin ya da sürüm sayfası henüz herkese açık değil).</span>}
        {res?.status === "available" && (
          <>
            <span className="text-[12px] font-semibold text-lacivert">Vardiya {res.latest} çıktı.</span>
            <Button variant="primary" onClick={() => UpdateService.OpenRelease().catch((e) => setError(errText(e)))}>
              Sürüm sayfasını aç
            </Button>
          </>
        )}
        {res?.status === "available" && res.notes && <p className="basis-full whitespace-pre-line text-[12px] text-muted">{res.notes}</p>}
        {error && <span className="basis-full text-[12px] text-risk selectable">{error}</span>}
      </div>
      <label className="flex cursor-default items-start gap-2 py-3 text-[13px]">
        <input
          type="checkbox"
          className="mt-0.5"
          checked={auto}
          onChange={(e) => {
            const next = e.target.checked;
            setAuto(next);
            UpdateService.SetAutoEnabled(next).catch(() => setAuto(!next));
          }}
        />
        <span>
          Açılışta günde bir kez yeni sürümü denetle
          <span className="block text-[12px] text-muted">
            GitHub'ın herkese açık sürüm bilgisine tek bir istek yapılır; kişisel veri gönderilmez. Hiçbir şey kendiliğinden indirilmez veya kurulmaz.
          </span>
        </span>
      </label>
    </div>
  );
}
