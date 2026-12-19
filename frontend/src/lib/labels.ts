// Turkish UI labels for enum values coming from Go.

export const typeLabels: Record<string, string> = {
  internship: "Staj",
  new_grad: "Yeni mezun",
  full_time: "Tam zamanlı",
  part_time: "Yarı zamanlı",
  contract: "Sözleşmeli",
  unknown: "Belirsiz",
};

export const remoteLabels: Record<string, string> = {
  remote: "Uzaktan",
  hybrid: "Hibrit",
  onsite: "Ofiste",
  unknown: "Belirtilmemiş",
};

export const sourceLabels: Record<string, string> = {
  greenhouse: "Greenhouse",
  lever: "Lever",
  ashby: "Ashby",
  workable: "Workable",
  smartrecruiters: "SmartRecruiters",
  recruitee: "Recruitee",
  youthall: "Youthall",
  manual: "Elle eklendi",
  remotive: "Remotive",
  remoteok: "RemoteOK",
  arbeitnow: "Arbeitnow",
  himalayas: "Himalayas",
  weworkremotely: "We Work Remotely",
  hackernews: "HN Who is hiring",
  kariyer: "Kariyer.net",
  secretcv: "SecretCV",
  iskur: "İŞKUR",
  kariyerkapisi: "Kariyer Kapısı",
  "email:linkedin": "LinkedIn (e-posta)",
  "email:indeed": "Indeed (e-posta)",
  "email:glassdoor": "Glassdoor (e-posta)",
  "email:kariyernet": "Kariyer.net (e-posta)",
  "email:youthall": "Youthall (e-posta)",
};

/** Sources that are feeds of other employers' jobs: the UI says "via <source>" and links back (their terms ask for attribution). */
export const aggregatorSources = ["remotive", "remoteok", "arbeitnow", "himalayas", "weworkremotely", "hackernews"];

/** What the per-source "queries" list means for a source (hidden when absent). */
export const queryLabels: Record<string, { title: string; hint: string }> = {
  kariyer: { title: "Arama ifadeleri", hint: "Her satır ayrı bir Kariyer.net araması (örn. stajyer yazılım istanbul). Aramalar ≥2,5 sn arayla yapılır." },
  secretcv: { title: "Kategori sayfaları", hint: "Her satır ayrı bir SecretCV liste yolu (örn. is-ilanlari/staj-is-ilanlari). Yalnızca is-ilanlari/ altındaki yollar; arama ve sayfalama sorguları robots.txt gereği kullanılmaz." },
  iskur: { title: "Arama ifadeleri", hint: "Her satır ayrı bir İŞKUR açık iş ilanı araması (örn. yazılım). İlk sayfa (15 ilan) ve anahtar kelimeye uyan ilanların detayı okunur." },
  himalayas: { title: "Arama ifadeleri", hint: "Her satır ayrı bir Himalayas araması." },
  remotive: { title: "Kategoriler", hint: "Remotive kategori kodları (software-dev, data, devops, qa ...)." },
  weworkremotely: { title: "RSS kategorileri", hint: "weworkremotely.com/categories/<ad>.rss içindeki ad (remote-programming-jobs ...)." },
};

/** ATS types the "Şirket ekle" dialog accepts. */
export const addableATS: { value: string; label: string; hint: string }[] = [
  { value: "greenhouse", label: "Greenhouse", hint: "boards.greenhouse.io/<slug> veya job-boards.greenhouse.io/<slug>" },
  { value: "lever", label: "Lever", hint: "jobs.lever.co/<slug>" },
  { value: "ashby", label: "Ashby", hint: "jobs.ashbyhq.com/<slug>" },
  { value: "workable", label: "Workable", hint: "apply.workable.com/<slug>" },
  { value: "smartrecruiters", label: "SmartRecruiters", hint: "careers.smartrecruiters.com/<Şirket>" },
  { value: "recruitee", label: "Recruitee", hint: "<slug>.recruitee.com" },
];

export const roleLabels: Record<string, string> = {
  software: "Yazılım",
  data: "Veri ve yapay zekâ",
  "devops-cloud": "BT altyapı ve bulut",
  security: "Siber güvenlik",
  "hardware-embedded": "Donanım ve gömülü",
  "product-design": "Ürün ve tasarım",
  engineering: "Mühendislik",
  healthcare: "Sağlık",
  education: "Eğitim",
  "finance-accounting": "Finans ve muhasebe",
  "sales-marketing": "Satış ve pazarlama",
  "hr-admin": "İK ve idari işler",
  "customer-service": "Müşteri hizmetleri",
  legal: "Hukuk",
  "operations-logistics": "Operasyon ve lojistik",
  "manufacturing-trades": "Üretim ve teknik işler",
  "hospitality-retail": "Perakende, otel ve turizm",
  "media-creative": "Medya ve sanat",
  "public-social": "Kamu ve sosyal hizmet",
  other: "Diğer",
  // Legacy slug: only so old data still displays; never offered as a choice.
  business: "İş ve idari (eski)",
};

/** Role groups for pickers (onboarding, profile, filters). Mirrors roles.All in Go; `business` is legacy and omitted. */
export const roleGroups: { title: string; roles: string[] }[] = [
  { title: "Teknoloji", roles: ["software", "data", "devops-cloud", "security", "hardware-embedded", "product-design"] },
  { title: "Sağlık ve eğitim", roles: ["healthcare", "education"] },
  { title: "İş ve finans", roles: ["finance-accounting", "sales-marketing", "hr-admin", "customer-service", "legal"] },
  { title: "Saha ve hizmet", roles: ["operations-logistics", "manufacturing-trades", "hospitality-retail"] },
  { title: "Diğer alanlar", roles: ["engineering", "media-creative", "public-social", "other"] },
];

/** Flat list in group order: the single source for every role picker. */
export const roleOrder: string[] = roleGroups.flatMap((g) => g.roles);

/** Seniority levels in ascending order (mirrors profile.SeniorityLevels). */
export const seniorityOrder = ["intern", "junior", "mid", "senior", "lead", "manager", "director"];

export const seniorityLabels: Record<string, string> = {
  intern: "Stajyer",
  junior: "Başlangıç (junior)",
  mid: "Orta düzey",
  senior: "Kıdemli",
  lead: "Takım lideri",
  manager: "Yönetici",
  director: "Direktör",
  staff: "Staff",
  principal: "Principal",
};

export const careerStageLabels: Record<string, string> = {
  student: "Öğrenciyim",
  new_grad: "Yeni mezunum",
  experienced: "Deneyimliyim",
  career_change: "Kariyer değiştiriyorum",
};

export const careerStageHints: Record<string, string> = {
  student: "Okuyorum; staj ve ilk iş arıyorum.",
  new_grad: "Yakın zamanda mezun oldum.",
  experienced: "Çalışma deneyimim var; yeni bir iş arıyorum.",
  career_change: "Başka bir alandan geçiyorum.",
};

export const extractionLabels: Record<string, string> = {
  "": "Ayrıştırılmadı",
  queued: "Sırada",
  done: "Ayrıştırıldı",
  failed: "Ayrıştırma hatası",
};

export const evidenceFieldLabels: Record<string, string> = {
  employment_type: "Tür",
  remote: "Çalışma şekli",
  deadline: "Son başvuru",
  seniority: "Kıdem",
  class_years: "Sınıf",
  gpa_min: "Not ortalaması",
  graduation_window: "Mezuniyet",
  languages: "Dil",
};

export const stateLabels: Record<string, string> = {
  new: "Yeni",
  saved: "Kaydedildi",
  hidden: "Gizlendi",
  preparing: "Hazırlanıyor",
  applied: "Başvuruldu",
  interview: "Mülakat",
  offer: "Teklif",
  rejected: "Reddedildi",
};

const countryNames = new Intl.DisplayNames(["tr"], { type: "region" });

/** ISO-2 code -> Turkish country name ("TR" -> "Türkiye"). */
export function countryLabel(code: string): string {
  if (!code) return "";
  try {
    return countryNames.of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}

export function label(map: Record<string, string>, value: string): string {
  if (map === sourceLabels && value.startsWith("email:") && !(value in map)) return value.slice(6) + " (e-posta)";
  return map[value] ?? value;
}

export const matchStatusLabels: Record<string, string> = {
  "": "Eşleştirilmedi",
  filtered_out: "Elendi",
  prefiltered: "Ön elemeden geçti",
  ranked: "Puanlandı",
};

/** Hard-filter names (internal/match/filters.go). */
export const filterLabels: Record<string, string> = {
  employment_type: "Çalışma türü",
  location: "Konum",
  role_category: "Rol",
  class_year: "Sınıf",
  graduation: "Mezuniyet",
  language: "Dil",
  gpa: "Not ortalaması",
  deadline: "Son başvuru",
  seniority: "Kıdem",
};

export const rubricStatusLabels: Record<string, string> = {
  met: "Karşılıyor",
  partial: "Kısmen",
  not_met: "Karşılamıyor",
  unknown: "Belirsiz",
};

export const rubricWeightLabels: Record<string, string> = { must: "şart", should: "beklenen", nice: "artı" };

export const skillLevelLabels: Record<string, string> = {
  "": "Seviye yok",
  beginner: "Başlangıç",
  intermediate: "Orta",
  advanced: "İleri",
};

export const langLevelOptions = ["", "A1", "A2", "B1", "B2", "C1", "C2", "native"];

export const experienceTypeLabels: Record<string, string> = {
  "": "Belirtilmemiş",
  internship: "Staj",
  part_time: "Yarı zamanlı",
  full_time: "Tam zamanlı",
  freelance: "Serbest",
  volunteer: "Gönüllü",
  apprenticeship: "Çıraklık / kalfalık",
  seasonal: "Sezonluk",
  self_employed: "Kendi işim",
};

/** Color tone of a 0-100 fit score. */
export function scoreTone(score: number): "success" | "accent" | "warning" | "neutral" {
  if (score >= 75) return "success";
  if (score >= 60) return "accent";
  if (score >= 40) return "warning";
  return "neutral";
}
