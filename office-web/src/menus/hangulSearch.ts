// What the menus' search finds in the Hangul editor beside the menu bar's
// lines: every command of rhwp-studio's menus the office doesn't leave out
// (hangul-command-coverage.json), by the studio's own names in Korean and
// English, whatever the screen's language — so that a command the original
// has no line for ('블록 합계', '문단 띠', '찾아가기') is found by the name a
// Hangul writer knows it by. A command a line runs is found by that line.
import coverage from "./hangul-command-coverage.json";
import { studioName } from "./hangulLines";
import type { Found } from "./searchIndex";

type Entry = { reach?: string[]; omitted?: string };
const table = coverage.hwp as Record<string, Entry>;
const menus = coverage.menus as Record<string, { label: string; ko: string }>;

/** The menu bar's lines and the studio's commands, as one list, each command a line runs found by that line. */
export function hangulFound(lines: Found[], korean: boolean): Found[] {
  const byPlace = new Map(lines.flatMap((line): [string, Found][] => (line.place ? [[line.place, { ...line, also: [...line.also] }]] : [])));
  const own: Found[] = [];
  for (const [command, entry] of Object.entries(table)) {
    if (entry.omitted) continue;
    const name = studioName(command, korean);
    const other = studioName(command, !korean);
    const lineOf = (entry.reach ?? []).map((place) => byPlace.get(place)).find(Boolean);
    if (lineOf) lineOf.also.push(name, other);
    else {
      const menu = menus[command.split(":")[0]];
      own.push({ name, where: (korean ? menu?.ko : menu?.label) ?? "", also: [other], command });
    }
  }
  return [...lines.map((line) => (line.place && byPlace.get(line.place)) || line), ...own];
}
