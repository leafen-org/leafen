// The words of the window that lets other Leafens take something by a link (takeLink.tsx), and of the page its link opens.
import { useEffect, useState } from "react";
import { askedPieces, askedText, readAskedWords, seen } from "./askedWords";
import { lineWords, type LineOf, type LineValues, valueInLine } from "./countedWords";
import { languageRead } from "./sharedWords";
import type { Contents, Count, Need, Said } from "./takeLinkAsks";
import { tellsApart } from "./takeLinkTells";
import en from "./locales/en/takeLink.json";

type Bundle = Partial<typeof en>;
const bundles = import.meta.glob<Bundle>(["./locales/*/takeLink.json", "!./locales/en/takeLink.json"], { import: "default" });
type Line = LineOf<keyof typeof en & string>;
export type TakeLinkWords = { (line: Line, values?: LineValues): string; language: string };

function wordsOf(own: Bundle, language: string): TakeLinkWords {
  const say = (line: Line, values: LineValues = {}) =>
    lineWords(own, en, language, line, values.count).replace(/\{(\w+)\}/gu, (whole, name: string) => valueInLine(values, name, language) ?? whole);
  return Object.assign(say, { language });
}

/** The words of a language, each read once, as it is first asked for: English's where its own don't come. */
const read = new Map<string, TakeLinkWords>();
async function readWords(language: string): Promise<TakeLinkWords> {
  const known = read.get(language);
  if (known) return known;
  const bundle = [language, language.split("-")[0]].map((named) => bundles[`./locales/${named}/takeLink.json`]).find(Boolean);
  const own = await bundle?.().catch(() => null);
  const words = wordsOf(own ?? en, language);
  if (own || !bundle) read.set(language, words);
  return words;
}

/** The words in a language, or in the one the page reads in; null until they are read. */
export function useTakeLinkWords(language?: string): TakeLinkWords | null {
  const named = languageRead(language), [words, setWords] = useState(() => read.get(named) ?? null);
  useEffect(() => {
    let live = true;
    void readWords(named).then((now) => live && setWords(() => now));
    return () => void (live = false);
  }, [named]);
  return words;
}

/** Why a link gives nothing, in the words the page reads in; the server's sentence for what they don't have, and till they are read. */
export function useWhySaid(why: Said | undefined, language: string): string {
  const [line, setLine] = useState("");
  useEffect(() => {
    let live = true;
    setLine("");
    if (why) void readAskedWords(language).then((words) => live && setLine(askedText(askedPieces(why, words) ?? [])));
    return () => void (live = false);
  }, [why, language]);
  return line || seen(why?.text ?? "");
}

const counted = (line: string): line is Line => `${line}_other` in en;
/** Several of them in one line, apart by a dot. */
export const listed = (all: string[]): string => all.join(" · ");

/** "12 pages · 3 databases"; what this version has no words for, a later service's say, is told by how many: nothing goes, or stays, unsaid. */
export function countsSaid(counts: Count[] | undefined, say: TakeLinkWords): string {
  const some = (counts ?? []).filter(({ of, n }) => n > 0 && !tellsApart.has(of)), known = some.filter(({ of }) => counted(`count.${of}`));
  const others = some.filter((one) => !known.includes(one)).reduce((all, { n }) => all + n, 0);
  return listed([...known.map(({ of, n }) => say(`count.${of}` as Line, { count: n })), ...(others ? [say("count.others", { count: others })] : [])]);
}

/** The counts of several things in one. */
export function together(all: (Count[] | undefined)[]): Count[] {
  const counts = new Map<string, number>();
  for (const { of, n } of all.flatMap((one) => one ?? [])) counts.set(of, (counts.get(of) ?? 0) + n);
  return [...counts].map(([of, n]) => ({ of, n }));
}

/** And what of them comes in turned off. */
export function shutTogether(goes: Contents[]): NonNullable<Contents["shut"]> {
  const all: NonNullable<Contents["shut"]> = {};
  for (const { shut } of goes) for (const what of ["automation", "sends", "frame"] as const) if (shut?.[what]) all[what] = (all[what] ?? 0) + shut[what];
  return all;
}

/** What comes in turned off where it is taken to, for whoever takes it to turn on. */
export function shutSaid(shut: Contents["shut"], say: TakeLinkWords): string {
  return listed((["automation", "sends", "frame"] as const).flatMap((what) => (shut?.[what] ? [say(`shut.${what}`, { count: shut[what] })] : [])));
}

/** What the Leafen it goes to has to have: its services and apps, each once. */
export function needsSaid(needs: Need[], say: TakeLinkWords): string {
  const names = needs.map(({ service, app, plugin }) => {
    const line = `service.${service}`;
    return app?.name ?? plugin?.name ?? (service && line in en ? say(line as Line) : service ?? "");
  });
  return listed([...new Set(names.filter(Boolean))]);
}

/** How long ago, as a person says it: "3 days ago". */
export function longAgo(at: number, language: string, now = Date.now()): string {
  const seconds = Math.max(0, Math.round((now - at) / 1_000)), format = new Intl.RelativeTimeFormat(language, { numeric: "auto" });
  for (const [unit, long] of [["year", 31_536_000], ["month", 2_592_000], ["day", 86_400], ["hour", 3_600], ["minute", 60]] as const) {
    if (seconds >= long) return format.format(-Math.floor(seconds / long), unit);
  }
  return format.format(0, "minute");
}
