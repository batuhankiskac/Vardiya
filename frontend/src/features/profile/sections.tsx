import { Plus, Trash2 } from "lucide-react";
import type { profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { CopyButton } from "../../components/CopyButton";
import { RolePicker } from "../../components/RolePicker";
import { careerStageHints, careerStageLabels, experienceTypeLabels, langLevelOptions, seniorityLabels, seniorityOrder, skillLevelLabels, typeLabels } from "../../lib/labels";
import { useT } from "../../i18n";
import { defaultSeniority, useDraftStage } from "../../lib/stage";
import { BulletsEditor } from "./BulletsEditor";
import { CardList, Field, IdTag, NumberInput, TagsInput, TextArea, Toolbar, moved } from "./fields";

type P = profile.Profile;
interface SectionProps {
  p: P;
  set: (fn: (draft: P) => void) => void;
}

const grid2 = "grid grid-cols-2 gap-3";
const grid3 = "grid grid-cols-3 gap-3";

export function BasicsSection({ p, set }: SectionProps) {
  const t = useT();
  const b = p.basics;
  const links = b.links ?? [];
  return (
    <div className="space-y-3">
      <div className={grid2}>
        <Field label={t("profile.basics.name")}>
          <Input value={b.name} onChange={(e) => set((d) => void (d.basics.name = e.target.value))} />
        </Field>
        <Field label={t("profile.basics.city")}>
          <Input value={b.city} onChange={(e) => set((d) => void (d.basics.city = e.target.value))} />
        </Field>
        <Field label={t("profile.basics.country")}>
          <Input value={b.country} placeholder="TR" maxLength={2} spellCheck={false} onChange={(e) => set((d) => void (d.basics.country = e.target.value.toUpperCase()))} />
        </Field>
        <Field label={t("profile.basics.military")} hint={t("profile.basics.optional")}>
          <Input value={b.militaryStatus} placeholder={t("profile.basics.militaryPlaceholder")} onChange={(e) => set((d) => void (d.basics.militaryStatus = e.target.value))} />
        </Field>
        <Field label={t("profile.basics.email")}>
          <Input value={b.email} onChange={(e) => set((d) => void (d.basics.email = e.target.value))} spellCheck={false} />
        </Field>
        <Field label={t("profile.basics.phone")}>
          <Input value={b.phone} onChange={(e) => set((d) => void (d.basics.phone = e.target.value))} />
        </Field>
      </div>
      <Field label={t("profile.basics.summary")} hint={t("profile.basics.summaryHint")}>
        <TextArea rows={3} value={b.summary} onChange={(e) => set((d) => void (d.basics.summary = e.target.value))} />
      </Field>
      <div>
        <div className="mb-1 text-[12px] text-muted">{t("profile.basics.links")}</div>
        {links.map((l, i) => (
          <div key={i} className="mb-1.5 flex items-center gap-2">
            <Input className="w-[140px]" value={l.label} placeholder={t("profile.basics.linkLabel")} onChange={(e) => set((d) => void (d.basics.links![i].label = e.target.value))} />
            <Input value={l.url} placeholder="https://…" spellCheck={false} onChange={(e) => set((d) => void (d.basics.links![i].url = e.target.value))} />
            <Button size="icon" variant="ghost" className="hover:text-danger" onClick={() => set((d) => void d.basics.links!.splice(i, 1))}>
              <Trash2 size={13} />
            </Button>
          </div>
        ))}
        <Button size="sm" variant="outline" onClick={() => set((d) => void (d.basics.links = [...(d.basics.links ?? []), { label: "", url: "" }]))}>
          <Plus size={12} />
          {t("profile.basics.addLink")}
        </Button>
      </div>
    </div>
  );
}

export function EducationSection({ p, set }: SectionProps) {
  const t = useT();
  // Class year only makes sense while studying.
  const { studentMode: student } = useDraftStage(p);
  return (
    <CardList
      title={t("profile.edu.title")}
      items={p.education ?? []}
      onChange={(v) => set((d) => void (d.education = v))}
      addLabel={t("profile.edu.add")}
      empty={() => ({ id: "", school: "", degree: t("profile.edu.defaultDegree"), field: "", start: "", end: "", gpa: 0, gpaScale: 4, classYear: 0, notes: "" })}
      heading={(e) => [e.school, e.field].filter(Boolean).join(", ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className="space-y-3">
          <div className={grid2}>
            <Field label={t("profile.edu.school")}>
              <Input value={e.school} onChange={(ev) => u({ school: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.field")}>
              <Input value={e.field} onChange={(ev) => u({ field: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.degree")}>
              <Input value={e.degree} onChange={(ev) => u({ degree: ev.target.value })} />
            </Field>
            {(student || !!e.classYear) && (
              <Field label={t("profile.edu.classYear")}>
                <NumberInput value={e.classYear} min={0} max={7} onChange={(v) => u({ classYear: v })} placeholder={t("profile.edu.auto")} />
              </Field>
            )}
            <Field label={t("profile.edu.start")}>
              <Input value={e.start} placeholder="2023-09" onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.end")}>
              <Input value={e.end} placeholder="2027-06" onChange={(ev) => u({ end: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.gpa")}>
              <NumberInput value={e.gpa} step={0.01} min={0} onChange={(v) => u({ gpa: v })} />
            </Field>
            <Field label={t("profile.edu.scale")}>
              <NumberInput value={e.gpaScale} step={1} min={0} onChange={(v) => u({ gpaScale: v })} placeholder="4" />
            </Field>
          </div>
          <Field label={t("profile.edu.notes")}>
            <TextArea rows={2} value={e.notes} onChange={(ev) => u({ notes: ev.target.value })} />
          </Field>
        </div>
      )}
    />
  );
}

export function ExperienceSection({ p, set }: SectionProps) {
  const t = useT();
  return (
    <CardList
      title={t("profile.exp.title")}
      items={p.experience ?? []}
      onChange={(v) => set((d) => void (d.experience = v))}
      addLabel={t("profile.exp.add")}
      empty={() => ({ id: "", company: "", role: "", type: "", location: "", start: "", end: "", bullets: [] })}
      heading={(e) => [e.role, e.company].filter(Boolean).join(" @ ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div>
          <div className={grid2}>
            <Field label={t("profile.exp.company")}>
              <Input value={e.company} onChange={(ev) => u({ company: ev.target.value })} />
            </Field>
            <Field label={t("profile.exp.role")}>
              <Input value={e.role} onChange={(ev) => u({ role: ev.target.value })} />
            </Field>
            <Field label={t("profile.exp.type")}>
              <Select value={e.type} onValueChange={(v) => u({ type: v })} options={Object.entries(experienceTypeLabels).map(([value, label]) => ({ value, label }))} />
            </Field>
            <Field label={t("profile.exp.location")}>
              <Input value={e.location} onChange={(ev) => u({ location: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.start")}>
              <Input value={e.start} onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label={t("profile.edu.end")}>
              <Input value={e.end} onChange={(ev) => u({ end: ev.target.value })} />
            </Field>
          </div>
          <BulletsEditor bullets={e.bullets} onChange={(bullets) => u({ bullets })} />
        </div>
      )}
    />
  );
}

export function ProjectsSection({ p, set }: SectionProps) {
  const t = useT();
  return (
    <CardList
      title={t("profile.proj.title")}
      items={p.projects ?? []}
      onChange={(v) => set((d) => void (d.projects = v))}
      addLabel={t("profile.proj.add")}
      empty={() => ({ id: "", name: "", url: "", start: "", end: "", tech: [], bullets: [] })}
      heading={(e) => e.name}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div>
          <div className={grid2}>
            <Field label={t("profile.proj.name")}>
              <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
            </Field>
            <Field label={t("profile.proj.link")}>
              <Input value={e.url} placeholder={t("profile.proj.linkPlaceholder")} spellCheck={false} onChange={(ev) => u({ url: ev.target.value })} />
            </Field>
            <Field label={t("profile.proj.start")}>
              <Input value={e.start} onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label={t("profile.proj.end")}>
              <Input value={e.end} onChange={(ev) => u({ end: ev.target.value })} />
            </Field>
          </div>
          <Field label={t("profile.proj.tech")} className="mt-3">
            <TagsInput value={e.tech} onChange={(tech) => u({ tech })} />
          </Field>
          <BulletsEditor bullets={e.bullets} onChange={(bullets) => u({ bullets })} />
        </div>
      )}
    />
  );
}

export function SkillsSection({ p, set }: SectionProps) {
  const t = useT();
  const groups = p.skills ?? [];
  return (
    <div>
      <h2 className="mb-2 text-[18px] font-bold">{t("profile.skills.title")}</h2>
      <p className="mb-3 text-[12px] text-subtle">{t("profile.skills.hint")}</p>
      <div className="space-y-3">
        {groups.map((g, gi) => (
          <div key={gi} className="border-t border-grid">
            <div className="flex items-center gap-2 py-1.5">
              <Input className="max-w-[240px]" value={g.name} placeholder={t("profile.skills.groupName")} onChange={(e) => set((d) => void (d.skills![gi].name = e.target.value))} />
              <span className="flex-1" />
              <Toolbar index={gi} count={groups.length} onMove={(dl) => set((d) => void (d.skills = moved(d.skills!, gi, dl)))} onRemove={() => set((d) => void d.skills!.splice(gi, 1))} />
            </div>
            <div className="space-y-1.5 pb-3 pl-3">
              {(g.items ?? []).map((s, si) => (
                <div key={s.id || `ns-${si}`} className="flex flex-wrap items-center gap-2">
                  <Input className="w-[160px]" value={s.name} placeholder={t("profile.skills.skill")} onChange={(e) => set((d) => void (d.skills![gi].items![si].name = e.target.value))} />
                  <Select
                    className="w-[130px]"
                    value={s.level}
                    onValueChange={(v) => set((d) => void (d.skills![gi].items![si].level = v))}
                    options={Object.entries(skillLevelLabels).map(([value, label]) => ({ value, label }))}
                  />
                  <div className="min-w-[140px] flex-1">
                    <TagsInput value={s.aliases} placeholder={t("profile.skills.aliases")} onChange={(a) => set((d) => void (d.skills![gi].items![si].aliases = a))} />
                  </div>
                  <IdTag id={s.id} />
                  <Toolbar
                    index={si}
                    count={(g.items ?? []).length}
                    onMove={(dl) => set((d) => void (d.skills![gi].items = moved(d.skills![gi].items!, si, dl)))}
                    onRemove={() => set((d) => void d.skills![gi].items!.splice(si, 1))}
                  />
                </div>
              ))}
              <Button size="sm" variant="ghost" onClick={() => set((d) => void (d.skills![gi].items = [...(d.skills![gi].items ?? []), { id: "", name: "", level: "", aliases: [] }]))}>
                <Plus size={12} />
                {t("profile.skills.addSkill")}
              </Button>
            </div>
          </div>
        ))}
      </div>
      <Button size="sm" variant="outline" className="mt-2" onClick={() => set((d) => void (d.skills = [...(d.skills ?? []), { name: "", items: [] }]))}>
        <Plus size={12} />
        {t("profile.skills.addGroup")}
      </Button>
    </div>
  );
}

export function LanguagesSection({ p, set }: SectionProps) {
  const t = useT();
  return (
    <div className="space-y-6">
      <CardList
        title={t("profile.langs.title")}
        items={p.languages ?? []}
        onChange={(v) => set((d) => void (d.languages = v))}
        addLabel={t("profile.langs.add")}
        empty={() => ({ id: "", language: "", level: "", note: "" })}
        heading={(e) => [e.language, e.level].filter(Boolean).join(", ")}
        idOf={(e) => e.id}
        render={(e, u) => (
          <div className={grid3}>
            <Field label={t("profile.langs.language")}>
              <Input value={e.language} onChange={(ev) => u({ language: ev.target.value })} />
            </Field>
            <Field label={t("profile.langs.level")}>
              <Select value={e.level} onValueChange={(v) => u({ level: v })} options={langLevelOptions.map((v) => ({ value: v, label: v || t("profile.langs.unspecified") }))} />
            </Field>
            <Field label={t("profile.langs.note")}>
              <Input value={e.note} onChange={(ev) => u({ note: ev.target.value })} />
            </Field>
          </div>
        )}
      />
      <CardList
        title={t("profile.certs.title")}
        items={p.certifications ?? []}
        onChange={(v) => set((d) => void (d.certifications = v))}
        addLabel={t("profile.certs.add")}
        empty={() => ({ id: "", name: "", issuer: "", date: "", url: "" })}
        heading={(e) => e.name}
        idOf={(e) => e.id}
        render={(e, u) => (
          <div className={grid2}>
            <Field label={t("profile.certs.name")}>
              <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
            </Field>
            <Field label={t("profile.certs.issuer")}>
              <Input value={e.issuer} onChange={(ev) => u({ issuer: ev.target.value })} />
            </Field>
            <Field label={t("profile.certs.date")}>
              <Input value={e.date} onChange={(ev) => u({ date: ev.target.value })} />
            </Field>
            <Field label={t("profile.proj.link")}>
              <Input value={e.url} spellCheck={false} onChange={(ev) => u({ url: ev.target.value })} />
            </Field>
          </div>
        )}
      />
    </div>
  );
}

export function LicencesSection({ p, set }: SectionProps) {
  const t = useT();
  return (
    <CardList
      title={t("profile.lic.title")}
      items={p.licences ?? []}
      onChange={(v) => set((d) => void (d.licences = v))}
      addLabel={t("profile.lic.add")}
      empty={() => ({ id: "", name: "", class: "", issuer: "", date: "", expires: "" })}
      heading={(e) => [e.name, e.class].filter(Boolean).join(" ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className={grid3}>
          <Field label={t("profile.lic.name")}>
            <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
          </Field>
          <Field label={t("profile.lic.class")}>
            <Input value={e.class} onChange={(ev) => u({ class: ev.target.value })} />
          </Field>
          <Field label={t("profile.certs.issuer")}>
            <Input value={e.issuer} onChange={(ev) => u({ issuer: ev.target.value })} />
          </Field>
          <Field label={t("profile.lic.date")}>
            <Input value={e.date} onChange={(ev) => u({ date: ev.target.value })} />
          </Field>
          <Field label={t("profile.lic.expires")}>
            <Input value={e.expires} onChange={(ev) => u({ expires: ev.target.value })} />
          </Field>
        </div>
      )}
    />
  );
}

const typeChoices = ["internship", "new_grad", "full_time", "part_time", "contract"];

function toggle(list: string[] | null, v: string, on: boolean): string[] {
  const cur = list ?? [];
  return on ? (cur.includes(v) ? cur : [...cur, v]) : cur.filter((x) => x !== v);
}

export function PreferencesSection({ p, set }: SectionProps) {
  const t = useT();
  const pr = p.preferences;
  const { stage, studentMode: student } = useDraftStage(p);
  const seniority = pr.seniorityLevels ?? [];
  return (
    <div className="space-y-4">
      <h2 className="text-[18px] font-bold">{t("profile.prefs.title")}</h2>
      <p className="text-[12px] text-subtle">{t("profile.prefs.hint")}</p>
      <Field label={t("profile.prefs.stage")} hint={careerStageHints[stage]}>
        <Select
          value={pr.careerStage ?? ""}
          onValueChange={(v) =>
            set((d) => {
              const levels = d.preferences.seniorityLevels ?? [];
              const before = d.preferences.careerStage ? defaultSeniority(d.preferences.careerStage as never) : [];
              d.preferences.careerStage = v;
              // Keep the wanted levels in step with the stage until the user has chosen their own.
              const own = levels.length > 0 && !(levels.length === before.length && before.every((l) => levels.includes(l)));
              if (!own) d.preferences.seniorityLevels = v ? defaultSeniority(v as never) : [];
            })
          }
          options={[{ value: "", label: t("profile.prefs.stageAuto") }, ...Object.entries(careerStageLabels).map(([value, label]) => ({ value, label }))]}
        />
      </Field>
      <Field label={t("profile.prefs.targetRoles")}>
        <TagsInput value={pr.targetRoles} placeholder={t("profile.prefs.targetRolesPlaceholder")} onChange={(v) => set((d) => void (d.preferences.targetRoles = v))} />
      </Field>
      <div>
        <div className="mb-1 text-[12px] text-muted">{t("profile.prefs.roleCategories")}</div>
        <RolePicker columns={3} value={pr.roleCategories ?? []} onChange={(v) => set((d) => void (d.preferences.roleCategories = v))} />
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">{t("profile.prefs.seniority")}</div>
        <div className="grid grid-cols-4">
          {seniorityOrder.map((k) => (
            <Checkbox key={k} label={seniorityLabels[k]} checked={seniority.includes(k)} onChange={(on) => set((d) => void (d.preferences.seniorityLevels = toggle(d.preferences.seniorityLevels, k, on)))} />
          ))}
        </div>
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">{t("profile.prefs.types")}</div>
        <div className="grid grid-cols-3">
          {typeChoices
            .filter((k) => student || (k !== "internship" && k !== "new_grad") || (pr.employmentTypes ?? []).includes(k))
            .map((k) => (
              <Checkbox key={k} label={typeLabels[k]} checked={(pr.employmentTypes ?? []).includes(k)} onChange={(on) => set((d) => void (d.preferences.employmentTypes = toggle(d.preferences.employmentTypes, k, on)))} />
            ))}
        </div>
      </div>
      <div className={grid2}>
        <Field label={t("profile.prefs.cities")}>
          <TagsInput value={pr.cities} placeholder={t("profile.prefs.citiesPlaceholder")} onChange={(v) => set((d) => void (d.preferences.cities = v))} />
        </Field>
        <Field label={t("profile.prefs.earliestStart")}>
          <Input value={pr.earliestStart} placeholder="2027-02" onChange={(e) => set((d) => void (d.preferences.earliestStart = e.target.value))} />
        </Field>
        <Field label={t("profile.prefs.salary")} hint={t("profile.prefs.salaryHint")}>
          <Input value={pr.salaryExpectation} placeholder={t("profile.prefs.salaryPlaceholder")} onChange={(e) => set((d) => void (d.preferences.salaryExpectation = e.target.value))} />
        </Field>
        <Field label={t("profile.prefs.notice")} hint={t("profile.basics.optional")}>
          <Input value={pr.noticePeriod} placeholder={t("profile.prefs.noticePlaceholder")} onChange={(e) => set((d) => void (d.preferences.noticePeriod = e.target.value))} />
        </Field>
        {student && (
          <>
            <Field label={t("profile.prefs.internMin")}>
              <NumberInput value={pr.internshipMonthsMin} min={0} onChange={(v) => set((d) => void (d.preferences.internshipMonthsMin = v))} />
            </Field>
            <Field label={t("profile.prefs.internMax")}>
              <NumberInput value={pr.internshipMonthsMax} min={0} onChange={(v) => set((d) => void (d.preferences.internshipMonthsMax = v))} />
            </Field>
          </>
        )}
      </div>
      <div className="flex flex-col">
        <Checkbox label={t("profile.prefs.remote")} checked={pr.remoteOk} onChange={(v) => set((d) => void (d.preferences.remoteOk = v))} />
        <Checkbox label={t("profile.prefs.relocate")} checked={pr.willingToRelocate} onChange={(v) => set((d) => void (d.preferences.willingToRelocate = v))} />
        <Checkbox label={t("profile.prefs.travel")} checked={pr.willingToTravel} onChange={(v) => set((d) => void (d.preferences.willingToTravel = v))} />
        <Checkbox label={t("profile.prefs.shift")} checked={pr.shiftWorkOk} onChange={(v) => set((d) => void (d.preferences.shiftWorkOk = v))} />
        {student && <Checkbox label={t("profile.prefs.mandatoryIntern")} checked={pr.mandatoryInternship} onChange={(v) => set((d) => void (d.preferences.mandatoryInternship = v))} />}
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">{t("profile.prefs.appLangs")}</div>
        <div className="flex gap-4">
          {[
            ["tr", t("profile.prefs.langTr")],
            ["en", t("profile.prefs.langEn")],
          ].map(([k, l]) => (
            <Checkbox key={k} label={l} checked={(pr.applicationLanguages ?? []).includes(k)} onChange={(on) => set((d) => void (d.preferences.applicationLanguages = toggle(d.preferences.applicationLanguages, k, on)))} />
          ))}
        </div>
      </div>
    </div>
  );
}

export function AnswersSection({ p, set }: SectionProps) {
  const t = useT();
  return (
    <CardList
      title={t("profile.answers.title")}
      items={p.answerBank ?? []}
      onChange={(v) => set((d) => void (d.answerBank = v))}
      addLabel={t("profile.answers.add")}
      empty={() => ({ id: "", question: "", answer: "" })}
      heading={(e) => e.question}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className="space-y-2">
          <Field label={t("profile.answers.question")}>
            <Input value={e.question} placeholder={t("profile.answers.questionPlaceholder")} onChange={(ev) => u({ question: ev.target.value })} />
          </Field>
          <div className="flex items-end gap-2">
            <Field label={t("profile.answers.answer")} className="flex-1">
              <TextArea rows={2} value={e.answer} onChange={(ev) => u({ answer: ev.target.value })} />
            </Field>
            <CopyButton text={e.answer} />
          </div>
        </div>
      )}
    />
  );
}
