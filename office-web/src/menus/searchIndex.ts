// What the menus' search finds (Help › Search the menus, Alt+/): the lines of
// the menu bar by their words on the screen, and every command of the engine
// the office doesn't leave out (command-coverage.json) by the names Word's,
// Excel's and PowerPoint's ribbons give it, in English and Korean, whatever the
// screen's language — so that a command the menus have no place for is found by
// the name its person knows it by (the user's choice, 2026-12-14). A check that
// each such command is found by its own names uses `engineCommands` and `find`
// as the search does.
import type { Kind } from "../engine";
import { chartKinds } from "./sheetCharts";
import { themes } from "./sheetTheme";
import { transitionKeys } from "./slideMotion";
import { linesOf, menuOff, type Do, type Here, type Lines, type Menu, type Page } from "./types";

/**
 * One thing found: what it is called on the screen, where it is, and what doing it runs; a menu line's `place`
 * is the table's name for it (reach.ts), by its menus' label keys.
 */
export type Found = { name: string; where: string; also: string[]; do?: Do; command?: string; needs?: string[]; place?: string };

/** A command as the table keeps it. */
export type Covered = { label: string; ko?: string; ribbon?: string; koRibbon?: string; aka?: string[]; reach?: string[]; omitted?: string; needs?: string[] };
export type Coverage = Record<Kind, Record<string, Covered>>;

/** Words as they are matched: in one case and form, without spaces and the marks between words. */
const plain = (text: string) => text.toLowerCase().normalize("NFKC").replace(/[\s.…·&/()'’-]+/gu, "");

/** Names lines of the menus went by before, or go by elsewhere: a line, and what is under it, is still found by them. */
const alsoCalled: Partial<Record<string, string[]>> = {
  "insert.smartChips": ["Smart chips", "스마트 칩"],
  "insert.blocks": ["Building blocks", "문서 블록"],
  "insert.wordArt": ["Word art", "WordArt", "워드아트"],
};

/** What is chosen in the side sheet a line opens, by its words' keys: the line is found by each. */
const inItsSheet: Partial<Record<string, string[]>> = {
  "format.conditional": ["rule.greater", "rule.less", "rule.equal", "rule.contains", "rule.blank", "rule.filled", "rule.between", "rule.duplicate", "rule.expression", "rule.scale", "rule.bars", "rule.clear"],
  "insert.chart": chartKinds.flatMap(({ kinds }) => kinds.map(({ label }) => label)),
  "slides.transition": [...transitionKeys, "transition.all"],
  "slides.theme": ["slides.importTheme"],
};
/** The names in it that are no word of the screens': the themes offered. */
const namedInIt: Partial<Record<string, string[]>> = {
  "format.theme": themes.map((theme) => theme.name),
  "slides.theme": ["DeckCraft", "Harbor", "Ember", "Meadow", "Nocturne", "Paper", "Coral Reef", "Slate"],
};

/** The menu bar's lines that do something where the person is, each with its path of menus. */
export function menuLines(menus: Menu[], here: Here, page: Page, say: (key: string) => string): Found[] {
  const found: Found[] = [];
  const walk = (lines: Lines, path: string[], place: string, above: string[]) => {
    for (const line of linesOf(lines, here)) {
      if (line === "line" || line.off?.(here, page) || line.hidden?.(page)) continue;
      // By the words the line shows where the person is ("Delete row 3", a theme builder's New layout), as the menu does.
      const name = line.textAt?.(here) ?? line.text ?? say(line.label);
      const at = `${place} › ${line.label}${line.text ? `(${line.text})` : ""}`;
      const also = [...above, ...(alsoCalled[line.label] ?? []), ...(line.sub ? [] : [...(inItsSheet[line.label] ?? []).map(say), ...(namedInIt[line.label] ?? [])])];
      for (const { layout, do: put } of line.drawn?.tiles ?? []) if (layout) found.push({ name: layout, where: path.join(" › "), also, do: put, place: `${at}(${layout})` });
      if (line.sub) walk(line.sub, [...path, name], at, also);
      else if (line.do) found.push({ name, where: path.join(" › "), also, do: line.do, place: at });
    }
  };
  // A menu greyed where the person is finds none of its lines, as it opens none.
  for (const menu of menus) if (!menuOff(menu, here)) walk(menu.lines, [say(menu.label)], `menu:${menu.label}`, []);
  return found;
}

/** The engine's commands the office doesn't leave out, named in the screen's language where the table has it. */
export function engineCommands(coverage: Coverage, kind: Kind, korean: boolean): Found[] {
  return Object.entries(coverage[kind] ?? {}).filter(([, entry]) => !entry.omitted).map(([command, entry]) => ({
    name: (korean && entry.ko) || entry.label,
    where: (korean && entry.koRibbon) || entry.ribbon || "",
    also: [entry.label, entry.ko ?? "", entry.ribbon ?? "", entry.koRibbon ?? "", ...(entry.aka ?? [])],
    command,
    ...(entry.needs ? { needs: entry.needs } : {}),
  }));
}

/**
 * The menu lines and the engine's commands, as one list: a command a menu line runs (the table's place for it is
 * that line's) is found by that line, its own names and its ribbon's added to the line's; any other is found by
 * itself, whatever line has its name, the two told apart by where each is.
 */
export function together(lines: Found[], commands: Found[], coverage: Coverage, kind: Kind): Found[] {
  const byPlace = new Map<string, Found>(lines.flatMap((line): [string, Found][] => (line.place ? [[line.place, { ...line, also: [...line.also] }]] : [])));
  const own: Found[] = [];
  for (const command of commands) {
    const places = coverage[kind]?.[command.command ?? ""]?.reach ?? [];
    const lineOf = places.map((place) => byPlace.get(place)).find(Boolean);
    if (lineOf) lineOf.also.push(command.name, ...command.also);
    else own.push(command);
  }
  return [...lines.map((line) => (line.place && byPlace.get(line.place)) || line), ...own];
}

/** What a search finds, the best first: a name that starts with it, then one that has it, then other names or places that do. */
export function find(items: Found[], query: string, most = 12): Found[] {
  const wanted = plain(query);
  const words = query.split(/\s+/u).map(plain).filter(Boolean);
  if (!wanted) return [];
  const rank = (item: Found) => {
    const name = plain(item.name);
    if (name.startsWith(wanted)) return 0;
    if (name.includes(wanted)) return 1;
    const others = item.also.map(plain);
    if (others.some((other) => other.startsWith(wanted))) return 2;
    if (others.some((other) => other.includes(wanted))) return 3;
    const all = [name, plain(item.where), ...others].join(" ");
    return words.length > 1 && words.every((word) => all.includes(word)) ? 4 : -1;
  };
  // One called by just these words comes first, then the shorter.
  const exact = (item: Found) => (plain(item.name) === wanted || item.also.some((other) => plain(other) === wanted) ? 0 : 1);
  return items.map((item) => ({ item, rank: rank(item), exact: exact(item) })).filter(({ rank: at }) => at >= 0)
    .sort((a, b) => a.rank - b.rank || a.exact - b.exact || a.item.name.length - b.item.name.length).slice(0, most).map(({ item }) => item);
}
