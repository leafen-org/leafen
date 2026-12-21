// Where a document shows its variables (VariablesPanel.tsx): each chip a field that shows one of the document's
// properties (DOCPROPERTY), in its body, a table's cell, a header, a footer, a note or a text box. Counted as the
// engine tells the document, which moves nothing, so that it may be while a person types; renamed and taken out
// where they are, the caret put back where it was (engineCalls.ts aside), each the one undo it is asked as.
import { aside, together, type Call, type Control } from "./engineCalls";

type Field = { instr?: string; code?: string; type?: string };
type Block = { index: number; type: string; objects?: Field[]; cells?: string[][] };
type Inspected = { blocks?: Block[]; parts?: { id: number; fields?: Field[] }[] };
type Pos = { story: unknown; path: number[]; off: number };
type Found = { instr: string; pos: Pos };

/** The name as a field may hold it: no quote in it, as a field's own words stand between two. */
export const variableName = (name: string) => name.replace(/"/gu, "").trim();
/** A field that shows a variable, as Word writes one. */
export const variableField = (name: string) => `DOCPROPERTY "${variableName(name)}" \\* MERGEFORMAT`;
/** The variable a field's code shows, or null for another kind of field. */
export function shownBy(code: string | undefined): string | null {
  const found = /^\s*DOCPROPERTY\s+(?:"([^"]*)"|(\S+))/iu.exec(code ?? "");
  return found ? (found[1] ?? found[2]).trim() : null;
}
const same = (one: string, other: string) => one.toLowerCase() === other.toLowerCase();

/** How many chips show each variable, by its name lowered. Null where the engine doesn't tell its fields, as for one who only reads. */
export async function countChips(control: Control): Promise<Map<string, number> | null> {
  const told = (await control.execute("document.inspect").catch(() => null)) as Inspected | null;
  if (!told?.blocks) return null;
  const codes = [...told.blocks.flatMap(({ objects = [] }) => objects), ...(told.parts ?? []).flatMap(({ fields = [] }) => fields)].map((field) => field.instr ?? field.code);
  // A table's cells are told by their words alone: the paragraphs of those with any are read for their fields.
  const within = told.blocks.filter(({ type }) => type === "table").flatMap(({ index, cells = [] }) => cells.flatMap((row, r) => row.flatMap((words, c) =>
    (words ? words.split("\n").map((_, p): Call => ["document.paragraph", { path: [index, r, c, p] }]) : []))));
  const quiet: Control = { execute: (command, parameters) => control.execute(command, parameters).catch(() => null) };
  for (const read of (await together(quiet, within)) as ({ paragraph?: { objects?: Field[] } } | null)[]) codes.push(...(read?.paragraph?.objects ?? []).map(({ instr }) => instr));
  const counts = new Map<string, number>();
  for (const code of codes) {
    const name = shownBy(code)?.toLowerCase();
    if (name) counts.set(name, (counts.get(name) ?? 0) + 1);
  }
  return counts;
}

/** Every chip of a variable, in the document's order, part after part. */
async function chipsOf(control: Control, name: string): Promise<Found[]> {
  const told = (await control.execute("document.inspect").catch(() => null)) as Inspected | null;
  const parts = (told?.parts ?? []).filter(({ fields = [] }) => fields.some(({ code }) => same(shownBy(code) ?? "", name)));
  const stories = ["body", ...parts.map(({ id }) => ({ part: id }))];
  const answers = await aside(control, stories.map((story): Call[] => [["caret.set", { pos: { story, path: [0], off: 0 } }], ["select.all"], ["fields.selected"]]));
  return answers.flatMap((each) => ((each[2] as Found[] | null) ?? []).filter(({ instr }) => same(shownBy(instr) ?? "", name)));
}

/** A field stands in its paragraph as one letter, three bytes long as the engine counts. */
const whole = ({ pos }: Found): Call => ["select.range", { anchor: pos, focus: { ...pos, off: pos.off + 3 } }];

/**
 * Gives a variable another name, in the document's properties and in each of
 * its chips. Where a chip can't be given it, the old name stays beside the
 * new one, so that no chip shows a variable there isn't.
 */
export async function renameVariable(control: Control, one: Control, from: string, to: string, value: string): Promise<void> {
  const chips = await chipsOf(control, from);
  const code = variableField(to);
  // The new name is there before a chip shows it.
  const answers = await aside(one, [[["file.properties", { custom: { [to]: value } }]], ...chips.map((chip): Call[] => [whole(chip), ["fields.setCode", { code }]])]);
  const all = answers.length === chips.length + 1 && answers.slice(1).every((each) => each[1] !== null);
  // Where only the letters' case is another, it is the same property written again.
  const gone = all && !same(from, to) ? { [from]: null } : {};
  await together(one, [["file.properties", { custom: { ...gone, [to]: value } }], ["references.updateFields", { all: true }]]);
}

/** Takes a variable out of the document, with each of its chips. */
export async function removeVariable(control: Control, one: Control, name: string): Promise<void> {
  const chips = await chipsOf(control, name);
  // The last first: a chip taken out moves those after it in its paragraph.
  await aside(one, [...chips].reverse().map((chip): Call[] => [whole(chip), ["text.delete"]]));
  await one.execute("file.properties", { custom: { [name]: null } });
}
