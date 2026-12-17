// Format › Bullets & numbering's List options and Checklist menu of a Word
// file, as Google Docs' (word.ts): the mark of the level the caret's list
// item is at, numbering restarted or continued from the list before, another
// bullet, a number's prefix and suffix; and the checklist's two kinds.
import { toggleChecklist } from "./checklist";
import { quietly, type Do, type Doing, type DrawnTile, type Here, type Line } from "./types";

type Level = { format?: string; text?: string; font?: string | null };
type List = { num?: number; levels?: Level[] };
type Spot = { story: string; path: number[]; off: number };
type Numbered = { resolved?: { numbering?: { level?: number; num?: number } | null } } | null;

const listed = (here: Here) => Boolean(here.list);
const numbered = (here: Here) => Boolean(here.list?.numbered);

/** The level the caret's item is at made another mark: a number's, written as "1.", or a bullet's own character. */
const marked = (format: string, bullet?: string): Do => async (doing) => {
  const level = doing.here?.().list?.level ?? 0;
  const list = (await doing.run("list.get", {})) as List | undefined;
  if (!list?.levels) return;
  const levels = list.levels.map((one, at) => (at !== level ? one
    : format === "bullet" ? { ...one, format, text: bullet, font: null }
    : { ...one, format, text: `%${level + 1}.`, font: null }));
  await doing.run("list.define", { levels, num: list.num });
};
/** A checklist's item, as the toolbar makes one: struck through as it is ticked, or not. */
export const checklistOf = (strike: boolean): Do => (doing) => toggleChecklist({ execute: doing.run }, strike);
const checklistTiles: DrawnTile[] = [
  { label: "checklist.strike", picture: "checkStrike", do: checklistOf(true) },
  { label: "checklist.plain", picture: "checkPlain", do: checklistOf(false) },
];
/** Format › Bullets & numbering › Checklist menu, and the toolbar's list beside its Checklist. */
export const checklistLines: Line[] = [{ label: "format.checklistMenu", drawn: { columns: 2, tiles: checklistTiles } }];

/** The paragraphs from the caret's on that are of its list, one after another, and the list's number the one before them has. */
async function neighbours(doing: Doing): Promise<{ story: string; first: number[]; last: number[]; before: number | null } | null> {
  const { focus } = ((await doing.run("document.selection")) ?? {}) as { focus?: Spot };
  if (!focus || focus.path.length !== 1) return null;
  const numOf = async (index: number) => (((await quietly(doing)("document.paragraph", { path: [index] }).catch(() => null)) as Numbered)?.resolved?.numbering?.num ?? null);
  const own = await numOf(focus.path[0]);
  if (own === null) return null;
  let last = focus.path[0];
  for (let index = last + 1; index < last + 500; index++) {
    if ((await numOf(index)) !== own) break;
    last = index;
  }
  let before: number | null = null;
  for (let index = focus.path[0] - 1; index >= 0 && index > focus.path[0] - 500 && before === null; index--) {
    const num = await numOf(index);
    if (num !== null && num !== own) before = num;
  }
  return { story: focus.story, first: focus.path, last: [last], before };
}
/** The caret's item and those after it in its list made the list's before it, counting on from it. */
const continued: Do = async (doing) => {
  const found = await neighbours(doing);
  if (!found || found.before === null) return;
  const list = (await doing.run("list.get", { num: found.before })) as List | undefined;
  if (!list?.levels) return;
  const end = ((await doing.run("document.paragraph", { path: found.last })) as { paragraph?: { text?: string } } | undefined)?.paragraph?.text ?? "";
  await doing.run("select.range", { anchor: { story: found.story, path: found.first, off: 0 }, focus: { story: found.story, path: found.last, off: new TextEncoder().encode(end).length } });
  await doing.run("list.define", { levels: list.levels, num: found.before });
};
/** A number's words before and after it, as its level writes it: "(" and ")" about "%1". */
const prefixSuffix: Do = async (doing) => {
  const level = doing.here?.().list?.level ?? 0;
  const list = (await doing.run("list.get", {})) as List | undefined;
  if (!list?.levels) return;
  const mark = `%${level + 1}`;
  const text = list.levels[level]?.text || `${mark}.`;
  const at = text.indexOf(mark);
  doing.ask({
    title: "list.prefixSuffix",
    fields: [{ name: "prefix", label: "ask.prefix", value: at < 0 ? "" : text.slice(0, at), optional: true }, { name: "suffix", label: "ask.suffix", value: at < 0 ? "" : text.slice(at + mark.length), optional: true }],
    press: "ask.ok",
    then: ({ prefix = "", suffix = "" }) => doing.run("list.define", { levels: list.levels!.map((one, n) => (n === level ? { ...one, text: `${prefix}${mark}${suffix}` } : one)), num: list.num }),
  });
};
/** More bullets: a character to mark the level with. */
const moreBullets: Do = (doing) => doing.ask({
  title: "list.moreBullets", fields: [{ name: "char", label: "ask.symbol", placeholder: "✓ ✦ ➤ ◆ ♦ ❖" }], press: "ask.insert",
  then: ({ char }) => char.trim() && marked("bullet", [...char.trim()][0])(doing),
});

/** Format › Bullets & numbering › List options, greyed outside a list as the original's. */
export const listOptionsLine: Line = {
  label: "format.listOptions",
  off: (here) => !listed(here),
  sub: [
    { label: "format.listOptions", drawn: { columns: 5, tiles: ([["list.decimal", "decimal", "1"], ["list.upperLetterMark", "upperLetter", "A"], ["list.lowerLetterMark", "lowerLetter", "a"],
      ["list.upperRomanMark", "upperRoman", "I"], ["list.lowerRomanMark", "lowerRoman", "i"]] as const).map(([label, format, glyph]) => ({ label, glyph, do: marked(format) })) } },
    "line",
    { label: "format.listOptions", drawn: { columns: 5, tiles: ([["list.bulletDisc", "●"], ["list.bulletCircle", "○"], ["list.bulletSquare", "■"], ["list.bulletArrow", "➢"], ["list.bulletStar", "★"]] as const)
      .map(([label, glyph]) => ({ label, glyph, do: marked("bullet", glyph) })) } },
    "line",
    { label: "format.listOptions", drawn: { columns: 5, tiles: [{ label: "list.checklistItem", glyph: "☑", do: checklistOf(true) }] } },
    "line",
    { label: "list.restart", do: (doing) => doing.run("para.restartNumbering"), off: (here) => !numbered(here) },
    { label: "list.continue", do: continued, off: (here) => !numbered(here) },
    { label: "list.moreBullets", do: moreBullets },
    { label: "list.prefixSuffix", do: prefixSuffix, off: (here) => !numbered(here) },
  ],
};
