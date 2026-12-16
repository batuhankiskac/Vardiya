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
};

export const roleLabels: Record<string, string> = {
  software: "Yazılım",
  data: "Veri / yapay zeka",
  "devops-cloud": "DevOps / bulut",
  security: "Güvenlik",
  "hardware-embedded": "Donanım / gömülü",
  "product-design": "Ürün / tasarım",
  business: "İş / ticari",
  other: "Diğer",
};

/** Role categories behind the "Sadece yazılım/teknik" toggle (mirrors roles.Technical in Go). */
export const technicalRoles = ["software", "data", "devops-cloud", "security", "hardware-embedded"];

export const seniorityLabels: Record<string, string> = {
  intern: "Stajyer",
  junior: "Junior",
  mid: "Mid",
  senior: "Senior",
  lead: "Lead",
  manager: "Yönetici",
  director: "Direktör",
  staff: "Staff",
  principal: "Principal",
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
  return map[value] ?? value;
}
