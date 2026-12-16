// Bindings used by the Programlar screen (kept out of lib/api.ts to avoid merge conflicts).
export { ProgramsService } from "../../../bindings/github.com/batuhankiskac/vardiya/services";
export type { ProgramView, ProgramInput, ProgramLink } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";
export type { Program, Window } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";
export { Type as ProgramType } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";

export const typeLabels: Record<string, string> = {
  summer_internship: "Yaz stajı",
  term_internship: "Dönem içi staj",
  long_internship: "Uzun dönem staj",
  management_trainee: "MT",
  new_grad: "Yeni mezun",
};

export const monthNames = ["Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"];
export const monthLongNames = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"];
