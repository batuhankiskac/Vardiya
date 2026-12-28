import { useState, type ReactNode } from "react";
import { ChevronDown, ChevronRight, RotateCcw } from "lucide-react";
import { model } from "../../lib/api";
import { Checkbox } from "../../components/ui/checkbox";
import { Select } from "../../components/ui/select";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { Button } from "../../components/ui/button";
import { countryLabel, label, remoteLabels, roleGroups, roleLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { employmentTypes, type RemoteValue } from "../../lib/vocab.generated";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { fmtNumber, useT } from "../../i18n";

type ListKey = "types" | "remote" | "cities" | "countries" | "companies" | "sources" | "roleCategories";

interface Props {
  filter: model.JobFilter;
  facets: model.Facets;
  onChange: (f: model.JobFilter) => void;
  onReset: () => void;
}

// Fixed order for the small enum facets so rows do not jump around as
// counts change; zero-count values stay visible (and checkable). The type
// facet uses the Go declaration order (model.EmploymentType, generated). The
// remote display order is UI policy (most flexible first) — it deliberately
// differs from the Go declaration order — so it stays a hand list, guarded
// below against the generated model.Remote values.
const remoteOrder = ["remote", "hybrid", "onsite", "unknown"] as const satisfies readonly RemoteValue[];

/** Compile-time guard: the remote display order must cover every generated model.Remote value, so a Go enum change fails tsc here instead of silently drifting (satisfies above rejects values Go does not have). */
export const remoteOrderCoverage: Exclude<RemoteValue, (typeof remoteOrder)[number]> extends never ? true : never = true;

function Section({ title, children, extra }: { title: string; children: ReactNode; extra?: ReactNode }) {
  return (
    <section className="border-b border-grid px-2 py-2.5 last:border-b-0">
      <div className="mb-1 flex items-center justify-between px-1.5">
        <h3 className="text-[13px] font-semibold">{title}</h3>
        {extra}
      </div>
      {children}
    </section>
  );
}

export function FilterPanel({ filter, facets, onChange, onReset }: Props) {
  const t = useT();
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const selected = (key: ListKey) => (filter[key] ?? []) as string[];
  const toggle = (key: ListKey, value: string, on: boolean) => {
    const cur = selected(key);
    let next = on ? [...cur, value] : cur.filter((v) => v !== value);
    // "" (no field known) of "Fits me" has no tick of its own.
    if (key === "roleCategories" && next.every((v) => v === "")) next = [];
    onChange({ ...filter, [key]: next } as model.JobFilter);
  };

  const ordered = (list: model.FacetCount[], order: readonly string[]) => {
    const counts = new Map(list.map((f) => [f.value, f.count]));
    // Values outside the fixed order (a Go enum widened later) stay visible at
    // the end instead of silently disappearing; today there are none.
    const extra = list.filter((f) => !order.includes(f.value));
    return [...order.map((value) => ({ value, label: value, count: counts.get(value) ?? 0 })), ...extra.map((f) => ({ value: f.value, label: f.value, count: f.count }))];
  };

  const facetList = (key: ListKey, list: model.FacetCount[], render: (f: model.FacetCount) => string, limit = 8) => {
    // Selected values are always shown, even with zero results.
    const sel = selected(key);
    const present = new Set(list.map((f) => f.value));
    const rows = [...list, ...sel.filter((v) => !present.has(v)).map((v) => ({ value: v, label: v, count: 0 }))];
    const open = expanded[key];
    const shown = open ? rows : rows.filter((f, i) => i < limit || sel.includes(f.value));
    return (
      <>
        {shown.map((f) => (
          <Checkbox
            key={f.value}
            checked={sel.includes(f.value)}
            onChange={(on) => toggle(key, f.value, on)}
            label={render(f)}
            count={f.count}
          />
        ))}
        {rows.length > limit && (
          <button
            type="button"
            className="ml-1.5 h-6 rounded-sm text-[12px] font-semibold text-lacivert cursor-default hover:underline"
            onClick={() => setExpanded({ ...expanded, [key]: !open })}
          >
            {open ? t("inbox.filter.showLess") : t("inbox.filter.showAll", { n: fmtNumber(rows.length) })}
          </button>
        )}
        {rows.length === 0 && <div className="px-1.5 text-[12px] text-subtle">{t("inbox.filter.noValues")}</div>}
      </>
    );
  };

  const stateValue = filter.states?.length ? filter.states[0] : "";
  const roles = selected("roleCategories");
  const roleCounts = new Map((facets.roles ?? []).map((f) => [f.value, f.count]));
  // A role group is open when toggled open, or (until toggled) when it holds a selection or any jobs.
  const groupOpen = (title: string, members: string[]) =>
    title in expanded ? expanded[title] : members.some((r) => roles.includes(r) || (roleCounts.get(r) ?? 0) > 0);
  // Jobs still carrying the legacy "business" slug stay filterable.
  const legacyCount = roleCounts.get("business") ?? 0;
  const active =
    (["types", "remote", "cities", "countries", "companies", "sources", "roleCategories"] as ListKey[]).some((k) => selected(k).length > 0) ||
    !!stateValue ||
    !filter.hideClosed ||
    !!filter.hideSuspicious ||
    !filter.hideStale;

  return (
    <div className="flex w-[216px] shrink-0 flex-col border-r border-grid bg-paper">
      <div className={cn("flex shrink-0 items-center justify-between px-3", headerClass)} style={dragStyle}>
        <span className="text-[15px] font-bold">{t("inbox.filter.title")}</span>
        {active && (
          <Button size="sm" variant="ghost" onClick={onReset} style={noDragStyle} title={t("inbox.filter.resetTitle")}>
            <RotateCcw size={12} />
            {t("inbox.filter.reset")}
          </Button>
        )}
      </div>
      <Separator />
      <ScrollArea className="flex-1 pb-4">
        <Section title={t("inbox.filter.view")}>
          <div className="px-1.5 pb-1">
            <Select
              aria-label={t("inbox.filter.view")}
              value={stateValue}
              onValueChange={(v) => onChange({ ...filter, states: v ? [v as model.UserState] : [] } as model.JobFilter)}
              options={[
                { value: "", label: t("inbox.filter.allJobs") },
                { value: "saved", label: t("inbox.filter.savedJobs") },
                { value: "hidden", label: t("inbox.filter.hiddenJobs") },
              ]}
            />
          </div>
          <Checkbox
            checked={filter.hideClosed}
            onChange={(on) => onChange({ ...filter, hideClosed: on } as model.JobFilter)}
            label={t("inbox.filter.hideClosed")}
          />
          <Checkbox
            checked={!!filter.hideSuspicious}
            onChange={(on) => onChange({ ...filter, hideSuspicious: on } as model.JobFilter)}
            label={t("inbox.filter.hideSuspicious")}
          />
          <Checkbox
            checked={filter.hideStale}
            onChange={(on) => onChange({ ...filter, hideStale: on } as model.JobFilter)}
            label={t("inbox.filter.hideStale")}
          />
        </Section>
        <Section title={t("inbox.filter.roleField")}>
          {roleGroups.map((g) => {
            const open = groupOpen(g.title, g.roles);
            const nSel = g.roles.filter((r) => roles.includes(r)).length;
            return (
              <div key={g.title}>
                <button
                  type="button"
                  aria-expanded={open}
                  onClick={() => setExpanded({ ...expanded, [g.title]: !open })}
                  className="flex h-6 w-full items-center gap-1 rounded-sm px-1 text-left text-[12px] font-semibold text-muted cursor-default hover:bg-hover hover:text-ink"
                >
                  {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                  <span className="flex-1">{g.title}</span>
                  {nSel > 0 && <span className="text-lacivert">{nSel}</span>}
                </button>
                {open &&
                  g.roles.map((r) => (
                    <Checkbox
                      key={r}
                      checked={roles.includes(r)}
                      onChange={(on) => toggle("roleCategories", r, on)}
                      label={roleLabels[r]}
                      count={roleCounts.get(r) ?? 0}
                    />
                  ))}
              </div>
            );
          })}
          {(legacyCount > 0 || roles.includes("business")) && (
            <Checkbox checked={roles.includes("business")} onChange={(on) => toggle("roleCategories", "business", on)} label={label(roleLabels, "business")} count={legacyCount} />
          )}
        </Section>
        <Section title={t("inbox.filter.type")}>
          {ordered(facets.types ?? [], employmentTypes).map((f) => (
            <Checkbox
              key={f.value}
              checked={selected("types").includes(f.value)}
              onChange={(on) => toggle("types", f.value, on)}
              label={label(typeLabels, f.value)}
              count={f.count}
            />
          ))}
        </Section>
        <Section title={t("inbox.filter.workMode")}>
          {ordered(facets.remote ?? [], remoteOrder).map((f) => (
            <Checkbox
              key={f.value}
              checked={selected("remote").includes(f.value)}
              onChange={(on) => toggle("remote", f.value, on)}
              label={label(remoteLabels, f.value)}
              count={f.count}
            />
          ))}
        </Section>
        <Section title={t("inbox.filter.country")}>{facetList("countries", facets.countries ?? [], (f) => countryLabel(f.value), 6)}</Section>
        <Section title={t("inbox.filter.city")}>{facetList("cities", facets.cities ?? [], (f) => f.label)}</Section>
        <Section title={t("inbox.filter.company")}>{facetList("companies", facets.companies ?? [], (f) => f.label)}</Section>
        <Section title={t("inbox.filter.source")}>{facetList("sources", facets.sources ?? [], (f) => label(sourceLabels, f.value))}</Section>
      </ScrollArea>
    </div>
  );
}
