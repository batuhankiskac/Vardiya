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
