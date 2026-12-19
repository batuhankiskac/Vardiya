import { useState } from "react";
import { JobService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { remoteLabels, roleLabels, seniorityLabels, typeLabels } from "../../lib/labels";

interface Props {
  job: model.Job;
  onChanged: () => void;
}

const opts = (m: Record<string, string>, blank?: string) => [...(blank !== undefined ? [{ value: "", label: blank }] : []), ...Object.entries(m).map(([value, label]) => ({ value, label }))];

/**
 * Hand edit of extracted fields (SetUserField). A value saved here is pinned:
 * extraction and board refreshes never overwrite it, and the matcher's hard
 * filters use it.
 */
export function FieldsEditor({ job, onChanged }: Props) {
  const [error, setError] = useState("");
  const src = job.fieldSrc ?? {};
  const req = job.requirements;

  const save = (field: string, value: string) => {
    setError("");
    JobService.SetUserField(job.id, field, value).then(onChanged, (e) => setError(errText(e)));
  };

  const Row = ({ field, label, children }: { field: string; label: string; children: React.ReactNode }) => (
    <div className="contents">
      <div className="flex items-center gap-1.5 self-center text-[12px] text-muted">
        {label}
        {src[field] === "user" && <Badge tone="accent">elle</Badge>}
      </div>
      <div>{children}</div>
    </div>
  );
  const text = (field: string, value: string, placeholder?: string) => (
    <Input key={field + value} defaultValue={value} placeholder={placeholder} onBlur={(e) => e.target.value.trim() !== value && save(field, e.target.value)} onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()} />
  );

  return (
    <div className="mt-3 border-l-2 border-lacivert py-1 pl-3">
      <p className="mb-2 max-w-[72ch] text-[12px] text-muted">Elle girdiğin değer kalıcıdır: yeniden ayrıştırma ve pano yenilemesi bunu ezmez; sert filtreler bu değerleri kullanır.</p>
      <div className="grid grid-cols-[150px_1fr] gap-x-3 gap-y-1.5">
        <Row field="employment_type" label="Çalışma türü">
          <Select value={job.employmentType} onValueChange={(v) => save("employment_type", v)} options={opts(typeLabels)} />
        </Row>
        <Row field="remote" label="Çalışma şekli">
          <Select value={job.remote} onValueChange={(v) => save("remote", v)} options={opts(remoteLabels)} />
        </Row>
        <Row field="city" label="Şehir">
          {text("city", job.city)}
        </Row>
        <Row field="country" label="Ülke (iki harf)">
          {text("country", job.country, "TR")}
        </Row>
        <Row field="seniority" label="Kıdem">
          <Select value={job.seniority} onValueChange={(v) => save("seniority", v)} options={opts(seniorityLabels, "Belirsiz")} />
        </Row>
        <Row field="language" label="İlan dili">
          <Select
            value={job.language}
            onValueChange={(v) => save("language", v)}
            options={[
              { value: "", label: "Belirsiz" },
              { value: "tr", label: "Türkçe" },
              { value: "en", label: "İngilizce" },
              { value: "other", label: "Diğer" },
            ]}
          />
        </Row>
        <Row field="role_category" label="Rol kategorisi">
          <Select value={job.roleCategory} onValueChange={(v) => save("role_category", v)} options={opts(roleLabels, "Belirsiz")} />
        </Row>
        <Row field="deadline" label="Son başvuru">
          <Input type="date" key={job.deadlineAt} defaultValue={job.deadlineAt.slice(0, 10)} onChange={(e) => save("deadline", e.target.value ? `${e.target.value}T20:59:59Z` : "")} />
        </Row>
        {/* Student-style requirements only appear when the posting actually states them. */}
        {(!!req.classYears || src.class_years === "user") && (
          <Row field="class_years" label="Sınıf koşulu">
            {text("class_years", req.classYears, "3-4. sınıf")}
          </Row>
        )}
        {(!!req.graduationWindow || src.graduation_window === "user") && (
          <Row field="graduation_window" label="Mezuniyet koşulu">
            {text("graduation_window", req.graduationWindow, "2026 mezunu")}
          </Row>
        )}
        {(req.gpaMin > 0 || src.gpa_min === "user") && (
          <Row field="gpa_min" label="En düşük not ort.">
            {text("gpa_min", req.gpaMin ? String(req.gpaMin) : "", "2.5")}
          </Row>
        )}
      </div>
      {error && <div className="selectable mt-2 text-[13px] text-risk">{error}</div>}
    </div>
  );
}
