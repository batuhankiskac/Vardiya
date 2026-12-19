/**
 * Dictionary shape types.
 *
 * Turkish (`tr/`) is the source of truth: its object literals define every key.
 * Other languages are checked against it with `satisfies Messages<typeof trNs>`,
 * so a missing or extra key in `en/` is a compile error.
 */

/** A count-dependent message. `one` is used when Intl.PluralRules says "one" (English: 1), else `other`. */
export interface Plural {
  one: string;
  other: string;
}

/** Same shape as T with every leaf string widened to `string` (and plural objects kept as Plural). */
export type Messages<T> = {
  [K in keyof T]: T[K] extends string ? string : T[K] extends Plural ? Plural : Messages<T[K]>;
};

/** Dotted paths of every leaf (string or Plural) in T: "settings.language.title". */
export type Leaves<T, P extends string = ""> = {
  [K in keyof T & string]: T[K] extends string ? `${P}${K}` : T[K] extends Plural ? `${P}${K}` : Leaves<T[K], `${P}${K}.`>;
}[keyof T & string];

/** Interpolation values. `count` also selects the plural form and is number-formatted. */
export type Vars = Record<string, string | number>;
