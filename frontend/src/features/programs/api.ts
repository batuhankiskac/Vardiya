// Bindings used by the Programlar screen (kept out of lib/api.ts to avoid merge conflicts).
import { fmtDate, tDynamic } from "../../i18n";

export { ProgramsService } from "../../../bindings/github.com/batuhankiskac/vardiya/services";
export type { ProgramView, ProgramInput, ProgramLink } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";
export type { Program, Window } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";
export { Type as ProgramType } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";

export const programTypes = ["summer_internship", "term_internship", "long_internship", "management_trainee", "new_grad"] as const;

/** Program type in the UI language (unknown types are shown as they are). */
export function typeLabel(type: string): string {
  return tDynamic(`programs.type.${type}`, undefined, type);
}

/** Short month name ("Oca" / "Jan"), month index 0-11. */
export function monthName(i: number): string {
  return fmtDate(new Date(2000, i, 1), { month: "short" });
}

/** Long month name ("Ocak" / "January"), month index 0-11. */
export function monthLongName(i: number): string {
  return fmtDate(new Date(2000, i, 1), { month: "long" });
}
