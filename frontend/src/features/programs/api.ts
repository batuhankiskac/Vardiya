// Bindings used by the Programlar screen (kept out of lib/api.ts to avoid merge conflicts).
import { fmtDate, tDynamic, type Dict } from "../../i18n";
import { Type as ProgramType } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";

export { ProgramsService } from "../../../bindings/github.com/batuhankiskac/vardiya/services";
export type { ProgramView, ProgramInput, ProgramLink } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";
export type { Program, Window } from "../../../bindings/github.com/batuhankiskac/vardiya/internal/programs/models";
export { ProgramType };

/** The Go program types (programs.Type const block, internal/programs/programs.go), in declaration order — derived from the generated enum, not copied. */
export const programTypes: readonly string[] = Object.values(ProgramType).filter((v) => v !== "");

/** Compile-time guard: every Go program type has a `programs.type.*` dictionary key, so a Go enum rename fails tsc instead of silently falling back to the raw value. */
export const programTypeLabelCoverage: Exclude<Exclude<`${ProgramType}`, "">, keyof Dict["programs"]["type"]> extends never ? true : never = true;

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
