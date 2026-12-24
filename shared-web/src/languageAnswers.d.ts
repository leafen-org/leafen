/** How a language is written: its months and days, its ways of a day, a time, how long ago, a list and a number (languageWriting/). */
export type Writing = {
  names: string[][]; dates: Record<string, string>; styles: Record<string, string>; times: Record<string, string>; timeStyles: Record<string, string>;
  cycle: string; glue: Record<string, string>; ranges: Record<string, string>;
  relative: Record<string, { past: Record<string, string>; future: Record<string, string>; named: Record<string, string> }>;
  lists: Record<string, string[]>; numbers: { group: string; decimal: string; lakhs: boolean };
};

/** Whether the browser holds nothing of a language, or only a shell that has no names for its months. */
export function lacksLanguage(language: string): boolean;
/** Has Intl write a language by its table from now on, or in English where the table is null. */
export function writeLanguage(language: string, table: Writing | null): void;
/** The table a language is written by here, to hand to a frame; undefined for one the browser writes itself. */
export function languageWritten(language: string): { language: string; table: Writing | null } | undefined;
