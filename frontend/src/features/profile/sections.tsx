import { Plus, Trash2 } from "lucide-react";
import type { profile } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { CopyButton } from "../../components/CopyButton";
import { RolePicker } from "../../components/RolePicker";
import { careerStageHints, careerStageLabels, experienceTypeLabels, langLevelOptions, seniorityLabels, seniorityOrder, skillLevelLabels, typeLabels } from "../../lib/labels";
import { defaultSeniority, isStudentMode, stageOf } from "../../lib/stage";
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
  const b = p.basics;
  const links = b.links ?? [];
  return (
    <div className="space-y-3">
      <div className={grid2}>
        <Field label="Ad soyad">
          <Input value={b.name} onChange={(e) => set((d) => void (d.basics.name = e.target.value))} />
        </Field>
        <Field label="Şehir">
          <Input value={b.city} onChange={(e) => set((d) => void (d.basics.city = e.target.value))} />
        </Field>
        <Field label="Ülke (ISO kodu, boş = TR)">
          <Input value={b.country} placeholder="TR" maxLength={2} spellCheck={false} onChange={(e) => set((d) => void (d.basics.country = e.target.value.toUpperCase()))} />
        </Field>
        <Field label="Askerlik durumu" hint="isteğe bağlı">
          <Input value={b.militaryStatus} placeholder="Tamamlandı, tecilli, muaf…" onChange={(e) => set((d) => void (d.basics.militaryStatus = e.target.value))} />
        </Field>
        <Field label="E-posta">
          <Input value={b.email} onChange={(e) => set((d) => void (d.basics.email = e.target.value))} spellCheck={false} />
        </Field>
        <Field label="Telefon">
          <Input value={b.phone} onChange={(e) => set((d) => void (d.basics.phone = e.target.value))} />
        </Field>
      </div>
      <Field label="Özet" hint="İsteğe bağlı: kendini 2-3 cümleyle anlat. Vardiya yalnız burada yazanı kullanır.">
        <TextArea rows={3} value={b.summary} onChange={(e) => set((d) => void (d.basics.summary = e.target.value))} />
      </Field>
      <div>
        <div className="mb-1 text-[12px] text-muted">Bağlantılar (LinkedIn, portfolyo, kişisel site, Behance, GitHub…)</div>
        {links.map((l, i) => (
          <div key={i} className="mb-1.5 flex items-center gap-2">
            <Input className="w-[140px]" value={l.label} placeholder="Etiket (örn. LinkedIn)" onChange={(e) => set((d) => void (d.basics.links![i].label = e.target.value))} />
            <Input value={l.url} placeholder="https://…" spellCheck={false} onChange={(e) => set((d) => void (d.basics.links![i].url = e.target.value))} />
            <Button size="icon" variant="ghost" className="hover:text-danger" onClick={() => set((d) => void d.basics.links!.splice(i, 1))}>
              <Trash2 size={13} />
            </Button>
          </div>
        ))}
        <Button size="sm" variant="outline" onClick={() => set((d) => void (d.basics.links = [...(d.basics.links ?? []), { label: "", url: "" }]))}>
          <Plus size={12} />
          Bağlantı ekle
        </Button>
      </div>
    </div>
  );
}

export function EducationSection({ p, set }: SectionProps) {
  // Class year only makes sense while studying.
  const student = isStudentMode(p);
  return (
    <CardList
      title="Eğitim"
      items={p.education ?? []}
      onChange={(v) => set((d) => void (d.education = v))}
      addLabel="Okul ekle"
      empty={() => ({ id: "", school: "", degree: "Lisans", field: "", start: "", end: "", gpa: 0, gpaScale: 4, classYear: 0, notes: "" })}
      heading={(e) => [e.school, e.field].filter(Boolean).join(", ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className="space-y-3">
          <div className={grid2}>
            <Field label="Okul">
              <Input value={e.school} onChange={(ev) => u({ school: ev.target.value })} />
            </Field>
            <Field label="Bölüm">
              <Input value={e.field} onChange={(ev) => u({ field: ev.target.value })} />
            </Field>
            <Field label="Derece (Lisans, Yüksek lisans, Lise, Ön lisans…)">
              <Input value={e.degree} onChange={(ev) => u({ degree: ev.target.value })} />
            </Field>
            {(student || !!e.classYear) && (
              <Field label="Sınıf (boşsa başlangıç tarihinden hesaplanır)">
                <NumberInput value={e.classYear} min={0} max={7} onChange={(v) => u({ classYear: v })} placeholder="otomatik" />
              </Field>
            )}
            <Field label="Başlangıç (YYYY-AA)">
              <Input value={e.start} placeholder="2023-09" onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label="Bitiş (boş = devam ediyor)">
              <Input value={e.end} placeholder="2027-06" onChange={(ev) => u({ end: ev.target.value })} />
            </Field>
            <Field label="Not ortalaması">
              <NumberInput value={e.gpa} step={0.01} min={0} onChange={(v) => u({ gpa: v })} />
            </Field>
            <Field label="Ölçek">
              <NumberInput value={e.gpaScale} step={1} min={0} onChange={(v) => u({ gpaScale: v })} placeholder="4" />
            </Field>
          </div>
          <Field label="Notlar (dersler, onur belgesi…)">
            <TextArea rows={2} value={e.notes} onChange={(ev) => u({ notes: ev.target.value })} />
          </Field>
        </div>
      )}
    />
  );
}

export function ExperienceSection({ p, set }: SectionProps) {
  return (
    <CardList
      title="Deneyim"
      items={p.experience ?? []}
      onChange={(v) => set((d) => void (d.experience = v))}
      addLabel="Deneyim ekle"
      empty={() => ({ id: "", company: "", role: "", type: "", location: "", start: "", end: "", bullets: [] })}
      heading={(e) => [e.role, e.company].filter(Boolean).join(" @ ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div>
          <div className={grid2}>
            <Field label="Kurum">
              <Input value={e.company} onChange={(ev) => u({ company: ev.target.value })} />
            </Field>
            <Field label="Pozisyon">
              <Input value={e.role} onChange={(ev) => u({ role: ev.target.value })} />
            </Field>
            <Field label="Tür">
              <Select value={e.type} onValueChange={(v) => u({ type: v })} options={Object.entries(experienceTypeLabels).map(([value, label]) => ({ value, label }))} />
            </Field>
            <Field label="Yer">
              <Input value={e.location} onChange={(ev) => u({ location: ev.target.value })} />
            </Field>
            <Field label="Başlangıç (YYYY-AA)">
              <Input value={e.start} onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label="Bitiş (boş = devam ediyor)">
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
  return (
    <CardList
      title="Projeler ve çalışmalar"
      items={p.projects ?? []}
      onChange={(v) => set((d) => void (d.projects = v))}
      addLabel="Proje ekle"
      empty={() => ({ id: "", name: "", url: "", start: "", end: "", tech: [], bullets: [] })}
      heading={(e) => e.name}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div>
          <div className={grid2}>
            <Field label="Ad (proje, portfolyo işi, gönüllü çalışma…)">
              <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
            </Field>
            <Field label="Bağlantı">
              <Input value={e.url} placeholder="https://… (portfolyo, Behance, GitHub, kişisel site)" spellCheck={false} onChange={(ev) => u({ url: ev.target.value })} />
            </Field>
            <Field label="Başlangıç">
              <Input value={e.start} onChange={(ev) => u({ start: ev.target.value })} />
            </Field>
            <Field label="Bitiş">
              <Input value={e.end} onChange={(ev) => u({ end: ev.target.value })} />
            </Field>
          </div>
          <Field label="Araçlar ve teknolojiler (virgülle)" className="mt-3">
            <TagsInput value={e.tech} onChange={(tech) => u({ tech })} />
          </Field>
          <BulletsEditor bullets={e.bullets} onChange={(bullets) => u({ bullets })} />
        </div>
      )}
    />
  );
}

export function SkillsSection({ p, set }: SectionProps) {
  const groups = p.skills ?? [];
  return (
    <div>
      <h2 className="mb-2 text-[18px] font-bold">Beceriler</h2>
      <p className="mb-3 text-[12px] text-subtle">Seviyeyi kendin belirle; eşleştirme bu seviyeyi değiştirmez. Takma adlar ilandaki farklı yazımları yakalar (örn. Postgres, PostgreSQL).</p>
      <div className="space-y-3">
        {groups.map((g, gi) => (
          <div key={gi} className="border-t border-grid">
            <div className="flex items-center gap-2 py-1.5">
              <Input className="max-w-[240px]" value={g.name} placeholder="Grup adı (Diller, Araçlar…)" onChange={(e) => set((d) => void (d.skills![gi].name = e.target.value))} />
              <span className="flex-1" />
              <Toolbar index={gi} count={groups.length} onMove={(dl) => set((d) => void (d.skills = moved(d.skills!, gi, dl)))} onRemove={() => set((d) => void d.skills!.splice(gi, 1))} />
            </div>
            <div className="space-y-1.5 pb-3 pl-3">
              {(g.items ?? []).map((s, si) => (
                <div key={s.id || `ns-${si}`} className="flex items-center gap-2">
                  <Input className="w-[160px]" value={s.name} placeholder="Beceri" onChange={(e) => set((d) => void (d.skills![gi].items![si].name = e.target.value))} />
                  <Select
                    className="w-[130px]"
                    value={s.level}
                    onValueChange={(v) => set((d) => void (d.skills![gi].items![si].level = v))}
                    options={Object.entries(skillLevelLabels).map(([value, label]) => ({ value, label }))}
                  />
                  <div className="min-w-0 flex-1">
                    <TagsInput value={s.aliases} placeholder="Takma adlar (virgülle)" onChange={(a) => set((d) => void (d.skills![gi].items![si].aliases = a))} />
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
                Beceri ekle
              </Button>
            </div>
          </div>
        ))}
      </div>
      <Button size="sm" variant="outline" className="mt-2" onClick={() => set((d) => void (d.skills = [...(d.skills ?? []), { name: "", items: [] }]))}>
        <Plus size={12} />
        Grup ekle
      </Button>
    </div>
  );
}

export function LanguagesSection({ p, set }: SectionProps) {
  return (
    <div className="space-y-6">
      <CardList
        title="Diller"
        items={p.languages ?? []}
        onChange={(v) => set((d) => void (d.languages = v))}
        addLabel="Dil ekle"
        empty={() => ({ id: "", language: "", level: "", note: "" })}
        heading={(e) => [e.language, e.level].filter(Boolean).join(", ")}
        idOf={(e) => e.id}
        render={(e, u) => (
          <div className={grid3}>
            <Field label="Dil">
              <Input value={e.language} onChange={(ev) => u({ language: ev.target.value })} />
            </Field>
            <Field label="Seviye (A1–C2 ya da native)">
              <Select value={e.level} onValueChange={(v) => u({ level: v })} options={langLevelOptions.map((v) => ({ value: v, label: v || "Belirtilmemiş" }))} />
            </Field>
            <Field label="Not (sertifika vb.)">
              <Input value={e.note} onChange={(ev) => u({ note: ev.target.value })} />
            </Field>
          </div>
        )}
      />
      <CardList
        title="Sertifikalar"
        items={p.certifications ?? []}
        onChange={(v) => set((d) => void (d.certifications = v))}
        addLabel="Sertifika ekle"
        empty={() => ({ id: "", name: "", issuer: "", date: "", url: "" })}
        heading={(e) => e.name}
        idOf={(e) => e.id}
        render={(e, u) => (
          <div className={grid2}>
            <Field label="Ad">
              <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
            </Field>
            <Field label="Veren kurum">
              <Input value={e.issuer} onChange={(ev) => u({ issuer: ev.target.value })} />
            </Field>
            <Field label="Tarih (YYYY-AA)">
              <Input value={e.date} onChange={(ev) => u({ date: ev.target.value })} />
            </Field>
            <Field label="Bağlantı">
              <Input value={e.url} spellCheck={false} onChange={(ev) => u({ url: ev.target.value })} />
            </Field>
          </div>
        )}
      />
    </div>
  );
}

export function LicencesSection({ p, set }: SectionProps) {
  return (
    <CardList
      title="Ehliyet ve lisanslar"
      items={p.licences ?? []}
      onChange={(v) => set((d) => void (d.licences = v))}
      addLabel="Ehliyet / lisans ekle"
      empty={() => ({ id: "", name: "", class: "", issuer: "", date: "", expires: "" })}
      heading={(e) => [e.name, e.class].filter(Boolean).join(" ")}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className={grid3}>
          <Field label="Ad (Sürücü belgesi, SRC, Hemşirelik ruhsatı…)">
            <Input value={e.name} onChange={(ev) => u({ name: ev.target.value })} />
          </Field>
          <Field label="Sınıf (B, C, E…)">
            <Input value={e.class} onChange={(ev) => u({ class: ev.target.value })} />
          </Field>
          <Field label="Veren kurum">
            <Input value={e.issuer} onChange={(ev) => u({ issuer: ev.target.value })} />
          </Field>
          <Field label="Alınış tarihi (YYYY-AA)">
            <Input value={e.date} onChange={(ev) => u({ date: ev.target.value })} />
          </Field>
          <Field label="Geçerlilik sonu (YYYY-AA)">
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
  const pr = p.preferences;
  const stage = stageOf(p);
  const student = isStudentMode(p);
  const seniority = pr.seniorityLevels ?? [];
  return (
    <div className="space-y-4">
      <h2 className="text-[18px] font-bold">Tercihler</h2>
      <p className="text-[12px] text-subtle">Bu seçimler eşleştirmede sert filtre olarak kullanılır: ilan bilgisi yoksa elemez, yalnızca açıkça çelişiyorsa eler.</p>
      <Field label="Kariyer aşaması" hint={careerStageHints[stage]}>
        <Select
          value={pr.careerStage ?? ""}
          onValueChange={(v) =>
            set((d) => {
              d.preferences.careerStage = v;
              // Keep the wanted levels in step with the stage until the user has chosen their own.
              if (v && !(d.preferences.seniorityLevels ?? []).length) d.preferences.seniorityLevels = defaultSeniority(v as never);
            })
          }
          options={[{ value: "", label: "Otomatik (eğitim ve deneyimden)" }, ...Object.entries(careerStageLabels).map(([value, label]) => ({ value, label }))]}
        />
      </Field>
      <Field label="Hedef iş unvanları (virgülle)">
        <TagsInput value={pr.targetRoles} placeholder="Hemşire, Muhasebe uzmanı, Satış danışmanı, Yazılım geliştirici" onChange={(v) => set((d) => void (d.preferences.targetRoles = v))} />
      </Field>
      <div>
        <div className="mb-1 text-[12px] text-muted">Rol kategorileri (boş = hepsi)</div>
        <RolePicker columns={3} value={pr.roleCategories ?? []} onChange={(v) => set((d) => void (d.preferences.roleCategories = v))} />
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">Kıdem düzeyleri (boş = aşamana göre otomatik)</div>
        <div className="grid grid-cols-4">
          {seniorityOrder.map((k) => (
            <Checkbox key={k} label={seniorityLabels[k]} checked={seniority.includes(k)} onChange={(on) => set((d) => void (d.preferences.seniorityLevels = toggle(d.preferences.seniorityLevels, k, on)))} />
          ))}
        </div>
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">Çalışma türleri (boş = hepsi)</div>
        <div className="grid grid-cols-3">
          {typeChoices
            .filter((k) => student || (k !== "internship" && k !== "new_grad") || (pr.employmentTypes ?? []).includes(k))
            .map((k) => (
              <Checkbox key={k} label={typeLabels[k]} checked={(pr.employmentTypes ?? []).includes(k)} onChange={(on) => set((d) => void (d.preferences.employmentTypes = toggle(d.preferences.employmentTypes, k, on)))} />
            ))}
        </div>
      </div>
      <div className={grid2}>
        <Field label="Şehirler (virgülle, boş = hepsi)">
          <TagsInput value={pr.cities} placeholder="Ankara, İzmir, Bursa" onChange={(v) => set((d) => void (d.preferences.cities = v))} />
        </Field>
        <Field label="En erken başlangıç (YYYY-AA)">
          <Input value={pr.earliestStart} placeholder="2027-02" onChange={(e) => set((d) => void (d.preferences.earliestStart = e.target.value))} />
        </Field>
        <Field label="Maaş beklentisi" hint="isteğe bağlı, serbest metin">
          <Input value={pr.salaryExpectation} placeholder="Örn. 60.000 TL net" onChange={(e) => set((d) => void (d.preferences.salaryExpectation = e.target.value))} />
        </Field>
        <Field label="İhbar süresi" hint="isteğe bağlı">
          <Input value={pr.noticePeriod} placeholder="Örn. 2 hafta, hemen" onChange={(e) => set((d) => void (d.preferences.noticePeriod = e.target.value))} />
        </Field>
        {student && (
          <>
            <Field label="Staj süresi en az (ay)">
              <NumberInput value={pr.internshipMonthsMin} min={0} onChange={(v) => set((d) => void (d.preferences.internshipMonthsMin = v))} />
            </Field>
            <Field label="Staj süresi en çok (ay)">
              <NumberInput value={pr.internshipMonthsMax} min={0} onChange={(v) => set((d) => void (d.preferences.internshipMonthsMax = v))} />
            </Field>
          </>
        )}
      </div>
      <div className="flex flex-col">
        <Checkbox label="Uzaktan çalışabilirim (şehir dışı uzaktan ilanları elemez)" checked={pr.remoteOk} onChange={(v) => set((d) => void (d.preferences.remoteOk = v))} />
        <Checkbox label="Taşınmaya açığım" checked={pr.willingToRelocate} onChange={(v) => set((d) => void (d.preferences.willingToRelocate = v))} />
        <Checkbox label="Seyahate açığım" checked={pr.willingToTravel} onChange={(v) => set((d) => void (d.preferences.willingToTravel = v))} />
        <Checkbox label="Vardiyalı çalışabilirim" checked={pr.shiftWorkOk} onChange={(v) => set((d) => void (d.preferences.shiftWorkOk = v))} />
        {student && <Checkbox label="Okulum zorunlu staj istiyor" checked={pr.mandatoryInternship} onChange={(v) => set((d) => void (d.preferences.mandatoryInternship = v))} />}
      </div>
      <div>
        <div className="mb-1 text-[12px] text-muted">Başvuru dilleri</div>
        <div className="flex gap-4">
          {[
            ["tr", "Türkçe"],
            ["en", "İngilizce"],
          ].map(([k, l]) => (
            <Checkbox key={k} label={l} checked={(pr.applicationLanguages ?? []).includes(k)} onChange={(on) => set((d) => void (d.preferences.applicationLanguages = toggle(d.preferences.applicationLanguages, k, on)))} />
          ))}
        </div>
      </div>
    </div>
  );
}

export function AnswersSection({ p, set }: SectionProps) {
  return (
    <CardList
      title="Cevap bankası"
      items={p.answerBank ?? []}
      onChange={(v) => set((d) => void (d.answerBank = v))}
      addLabel="Soru ekle"
      empty={() => ({ id: "", question: "", answer: "" })}
      heading={(e) => e.question}
      idOf={(e) => e.id}
      render={(e, u) => (
        <div className="space-y-2">
          <Field label="Sık sorulan soru">
            <Input value={e.question} placeholder="Ne zaman çalışmaya başlayabilirsiniz?" onChange={(ev) => u({ question: ev.target.value })} />
          </Field>
          <div className="flex items-end gap-2">
            <Field label="Cevabın" className="flex-1">
              <TextArea rows={2} value={e.answer} onChange={(ev) => u({ answer: ev.target.value })} />
            </Field>
            <CopyButton text={e.answer} />
          </div>
        </div>
      )}
    />
  );
}
