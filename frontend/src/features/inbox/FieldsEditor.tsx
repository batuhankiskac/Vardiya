import { useEffect, useRef, useState } from "react";
import { JobService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { SettledSelect, settleMs } from "../../components/ui/settled-select";
import { errText } from "../../lib/errors";
import { useQueue } from "../../lib/useQueue";
import { useWantedDay } from "../../lib/wantedDay";
import { remoteLabels, roleLabels, seniorityLabels, typeLabels } from "../../lib/labels";
import { endOfDaySuffix } from "../../lib/vocab.generated";
import { fmtDate, useT } from "../../i18n";

interface Props {
  job: model.Job;
  onChanged: () => void;
}

const opts = (m: Record<string, string>, blank?: string) => [...(blank !== undefined ? [{ value: "", label: blank }] : []), ...Object.entries(m).map(([value, label]) => ({ value, label }))];

const selectClass = "h-7 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[13px] text-ink focus:border-lacivert";

/**
 * Day / month / year picker for "YYYY-MM-DD" values ("" = no date). A native
 * `<input type="date">` follows the OS locale inside the Wails webview rather
 * than the UI language, so three selects are used instead. onChange fires once
 * all three parts are chosen, or with "" when all three are cleared; by keyboard when the
 * keys rest or the list is left, as in SettledSelect, and one save after the other.
 */
function DateSelect({ value, onChange }: { value: string; onChange: (v: string) => Promise<boolean> }) {
  const t = useT();
  const parse = (v: string) => {
    const [y = "", m = "", d = ""] = v.split("-");
    // A zero date ("0001-01-01") means "none".
    return Number(y) < 1900 ? { y: "", m: "", d: "" } : { y, m, d };
  };
  const [parts, setParts] = useState(() => parse(value));
  // A date the user has half chosen stays when the stored one changes behind it.
  // So does one on its way to the store: value is still an older one.
  useEffect(() => {
    if (waiting.current === null && sending.current === 0) follow(value);
    else missed.current = true;
  }, [value]);
  const follow = (v: string) => setParts((p) => ([p.y, p.m, p.d].filter(Boolean).length % 3 ? p : parse(v)));
  const missed = useRef(false);
  const lastOk = useRef(true);
  const waiting = useRef<string | null>(null);
  const sending = useRef(0);
  const timer = useRef(0);
  const byKey = useRef(false);
  const queue = useQueue();
  const commit = () => {
    window.clearTimeout(timer.current);
    const v = waiting.current;
    waiting.current = null;
    if (v === null) return;
    sending.current++;
    void queue(() => onChange(v)).then((ok) => {
      lastOk.current = ok; // of several saves the last one decides, though the wait of one before ends later
      const over = () => {
        if (--sending.current > 0 || waiting.current !== null) return;
        if (!lastOk.current) setParts(parse(stored.current));
        else if (missed.current) follow(stored.current);
        missed.current = false;
      };
      // The job is read again after a save: the answer to the one before may still come,
      // and the next part chosen would be stored with the old others.
      if (ok) window.setTimeout(over, 500);
      else over();
    });
  };
  const stored = useRef(value);
  stored.current = value;
  const latest = useRef(commit);
  latest.current = commit;
  useEffect(() => () => latest.current(), []); // closed before the time was up
  const choose = (v: string) => {
    waiting.current = v;
    window.clearTimeout(timer.current);
    if (byKey.current) timer.current = window.setTimeout(() => latest.current(), settleMs);
    else commit();
  };

  const thisYear = new Date().getFullYear();
  const storedYear = Number(parts.y) || thisYear;
  const years: number[] = [];
  for (let y = Math.min(thisYear - 1, storedYear); y <= Math.max(thisYear + 3, storedYear); y++) years.push(y);

  const day = useWantedDay();
  const pad = (n: number) => String(n).padStart(2, "0");
  const update = (next: { y: string; m: string; d: string }) => {
    // Clamp the day to the month's length (31 Feb -> 28/29 Feb).
    if (next.y && next.m && next.d) next = { ...next, d: pad(day.fit(next.y, next.m, next.d)) };
    setParts(next);
    if (next.y && next.m && next.d) choose(`${next.y}-${next.m}-${next.d}`);
    else if (!next.y && !next.m && !next.d) choose("");
    else {
      // Half chosen: the date passed on the way was not meant.
      waiting.current = null;
      window.clearTimeout(timer.current);
    }
  };

  return (
    <span className="flex flex-wrap items-center gap-1" role="group"
      onPointerDown={() => (byKey.current = false)}
      onKeyDown={(e) => {
        byKey.current = true;
        if (e.key === "Enter") commit();
      }}
      onBlur={(e) => {
        day.onBlur(e);
        commit();
      }}
    >
      <select className={selectClass} value={parts.d} onChange={(e) => (day.forget(), update({ ...parts, d: e.target.value }))} aria-label={t("inbox.fields.day")}>
        <option value="">–</option>
        {Array.from({ length: 31 }, (_, i) => pad(i + 1)).map((d) => (
          <option key={d} value={d}>
            {Number(d)}
          </option>
        ))}
      </select>
      <select className={selectClass} value={parts.m} onChange={(e) => update({ ...parts, m: e.target.value })} aria-label={t("inbox.fields.month")}>
        <option value="">–</option>
        {Array.from({ length: 12 }, (_, i) => (
          <option key={i} value={pad(i + 1)}>
            {fmtDate(new Date(2000, i, 1), { month: "long" })}
          </option>
        ))}
      </select>
      <select className={selectClass} value={parts.y} onChange={(e) => update({ ...parts, y: e.target.value })} aria-label={t("inbox.fields.year")}>
        <option value="">–</option>
        {years.map((y) => (
          <option key={y} value={String(y)}>
            {y}
          </option>
        ))}
      </select>
    </span>
  );
}

/** One labelled row. Module scope: a component defined during render remounts its inputs on every refresh. */
function Row({ manual, label, children }: { manual: boolean; label: string; children: React.ReactNode }) {
  const t = useT();
  return (
    <div className="contents">
      <div className="flex items-center gap-1.5 self-center text-[12px] text-muted">
        {label}
        {manual && <Badge tone="accent">{t("inbox.fields.manual")}</Badge>}
      </div>
      <div className="min-w-0" role="group" aria-label={label}>
        {children}
      </div>
    </div>
  );
}

/**
 * Text that is saved on blur or Enter. What the user types stays while a run in the
 * background changes the stored value; an untouched field follows it.
 */
function DraftInput({ value, placeholder, onSave }: { value: string; placeholder?: string; onSave: (v: string) => Promise<boolean> }) {
  const [draft, setDraft] = useState<string | null>(null);
  const sent = useRef(false);
  useEffect(() => {
    if (sent.current) setDraft(null);
    sent.current = false;
  }, [value]);
  const commit = () => {
    if (draft === null || sent.current) return;
    if (draft.trim() === value) return setDraft(null);
    sent.current = true;
    // After an error the same text can be sent again.
    void onSave(draft).then((ok) => {
      if (!ok) sent.current = false;
    });
  };
  return (
    <Input
      value={draft ?? value}
      placeholder={placeholder}
      onChange={(e) => {
        sent.current = false;
        setDraft(e.target.value);
      }}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === "Enter") e.currentTarget.blur();
        if (e.key === "Escape") {
          // Given up: leaving the field must not store the half-typed value.
          sent.current = true;
          setDraft(null);
          e.currentTarget.blur();
          sent.current = false;
        }
      }}
    />
  );
}

/**
 * Hand edit of extracted fields (SetUserField). A value saved here is pinned:
 * extraction and board refreshes never overwrite it, and the matcher's hard
 * filters use it.
 */
export function FieldsEditor({ job, onChanged }: Props) {
  const t = useT();
  const [error, setError] = useState("");
  const src = job.fieldSrc ?? {};
  const req = job.requirements;

  const save = (field: string, value: string) => {
    setError("");
    return JobService.SetUserField(job.id, field, value).then(
      () => {
        onChanged();
        return true;
      },
      (e) => {
        setError(errText(e));
        return false;
      },
    );
  };

  const text = (field: string, value: string, placeholder?: string) => (
    <DraftInput key={`${job.id} ${field}`} value={value} placeholder={placeholder} onSave={(v) => save(field, v)} />
  );

  return (
    <div className="@container mt-3 border-l-2 border-lacivert py-1 pl-3">
      <p className="mb-2 max-w-[72ch] text-[12px] text-muted">{t("inbox.fields.hint")}</p>
      <div className="grid gap-x-3 gap-y-1.5 @[340px]:grid-cols-[150px_minmax(0,1fr)]">
        <Row manual={src.employment_type === "user"} label={t("inbox.fields.type")}>
          <SettledSelect aria-label={t("inbox.fields.type")} value={job.employmentType} onCommit={(v) => save("employment_type", v)} options={opts(typeLabels)} />
        </Row>
        <Row manual={src.remote === "user"} label={t("inbox.fields.workMode")}>
          <SettledSelect aria-label={t("inbox.fields.workMode")} value={job.remote} onCommit={(v) => save("remote", v)} options={opts(remoteLabels)} />
        </Row>
        <Row manual={src.city === "user"} label={t("inbox.fields.city")}>
          {text("city", job.city)}
        </Row>
        <Row manual={src.country === "user"} label={t("inbox.fields.country")}>
          {text("country", job.country, "TR")}
        </Row>
        <Row manual={src.seniority === "user"} label={t("inbox.fields.seniority")}>
          <SettledSelect aria-label={t("inbox.fields.seniority")} value={job.seniority} onCommit={(v) => save("seniority", v)} options={opts(seniorityLabels, t("inbox.fields.unknown"))} />
        </Row>
        <Row manual={src.language === "user"} label={t("inbox.fields.language")}>
          <SettledSelect aria-label={t("inbox.fields.language")}
            value={job.language}
            onCommit={(v) => save("language", v)}
            options={[
              { value: "", label: t("inbox.fields.unknown") },
              { value: "tr", label: t("inbox.fields.langTr") },
              { value: "en", label: t("inbox.fields.langEn") },
              { value: "other", label: t("inbox.fields.langOther") },
            ]}
          />
        </Row>
        <Row manual={src.role_category === "user"} label={t("inbox.fields.role")}>
          <SettledSelect aria-label={t("inbox.fields.role")} value={job.roleCategory} onCommit={(v) => save("role_category", v)} options={opts(roleLabels, t("inbox.fields.unknown"))} />
        </Row>
        <Row manual={src.deadline === "user"} label={t("inbox.fields.deadline")}>
          <DateSelect key={job.id} value={job.deadlineAt.slice(0, 10)} onChange={(v) => save("deadline", v ? `${v}${endOfDaySuffix}` : "")} />
        </Row>
        {/* Student-style requirements only appear when the posting actually states them. */}
        {(!!req.classYears || src.class_years === "user") && (
          <Row manual={src.class_years === "user"} label={t("inbox.fields.classYears")}>
            {text("class_years", req.classYears, t("inbox.fields.classYearsExample"))}
          </Row>
        )}
        {(!!req.graduationWindow || src.graduation_window === "user") && (
          <Row manual={src.graduation_window === "user"} label={t("inbox.fields.graduation")}>
            {text("graduation_window", req.graduationWindow, t("inbox.fields.graduationExample"))}
          </Row>
        )}
        {(req.gpaMin > 0 || src.gpa_min === "user") && (
          <Row manual={src.gpa_min === "user"} label={t("inbox.fields.gpa")}>
            {text("gpa_min", req.gpaMin ? String(req.gpaMin) : "", "2.5")}
          </Row>
        )}
      </div>
      {error && <div className="selectable mt-2 text-[13px] text-risk">{error}</div>}
    </div>
  );
}
