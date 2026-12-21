// Smart chips, as the original's lines where it has them: Insert › Smart
// chips in a document and a sheet, a document table's column types, a
// sheet's look of its people chips and Data › Data extraction. An Office
// file has no chips of its own, so each is what Word and Excel keep and open
// the same: a person, a file or a space a link with its name, a dropdown or
// a date a content control, a variable a document property its fields show
// (variables.ts).
import type { Call } from "../engineCalls";
import { t } from "../i18n";
import type { Chip, ChipKind } from "./chipSources";
import { setColumn, type ColumnKind } from "./chipColumns";
import { answered, eachOnce, linksNow, linksPicked } from "./chipCells";
import { placeholderChips } from "./placeholderChips";
import { quietly, under, type Do, type Doing, type Line } from "./types";

/** Puts a chip in where the person is: a document's caret, a sheet's cell. */
export const putChip = (doing: Doing, chip: Chip, sheet: boolean) =>
  doing.run("insert.link", sheet ? { target: chip.url, text: chip.name } : { url: chip.url, text: chip.name });

const pick = (kind: ChipKind, sheet = false): Do => (doing) => doing.chips?.pick(kind, (chip) => putChip(doing, chip, sheet));

/** A dropdown chip: a drop-down list the person picks from, its first choice shown, as the original's. */
export const dropdown = (doing: Doing, items: string[]) => doing.run("developer.dropDown", { items })
  .then(() => doing.run("developer.properties", { placeholder: t("chips.choose") }))
  .then(() => items.length && doing.run("developer.chooseItem", { index: 0 }));

/** Insert › Smart chips of a document, in the original's order (calendar events, places, votes and timers aren't Office's). */
export const wordChipLines: Line[] = [
  { label: "insert.date", do: (doing) => doing.run("insert.dateTime", { format: t("date.format") }) },
  { label: "chips.person", do: pick("person") },
  { label: "chips.file", do: pick("file") },
  { label: "chips.space", do: pick("space") },
  under("insert.placeholderChips", placeholderChips),
  "line",
  { label: "chips.dropdown", do: (doing) => doing.chips?.dropdown((items) => dropdown(doing, items)), finishing: ["developer.properties", "developer.chooseItem"] },
  { label: "chips.variable", do: (doing) => doing.chips?.panel("variables") },
];

/** Tools › Variables, the side sheet of the document's variables. */
export const variablesLine: Line = { label: "chips.variables", do: (doing) => doing.chips?.panel("variables") };

/** Format › Table › Set column type, as the original's: its cells all of a kind at once, what is in them kept. */
const column = (kind: ColumnKind): Line => ({
  label: `column.${kind}`,
  on: () => columnNow() === kind,
  do: (doing) => (kind === "dropdown" ? doing.chips?.dropdown((items) => setColumn(doing, kind, items)) : setColumn(doing, kind)),
  finishing: ["caret.set", "developer.properties"],
});
export const columnTypeLine: Line = under("column.type", [column("none"), "line", column("date"), column("dropdown"), column("file"), column("person")]);

/** What the cell the caret is in is, as its content control says: what Set column type checks. */
let columnKind: ColumnKind = "none";
export const columnNow = () => columnKind;
export const tellColumn = (kind: ColumnKind) => void (columnKind = kind);

/** Insert › Smart chips of a sheet: people and files (calendar events, places, Finance and ratings aren't Excel's). */
export const sheetChipLines: Line[] = [{ label: "chips.person", do: pick("person", true) }, { label: "chips.file", do: pick("file", true) }];

/** How a sheet's people chips show their person, as the original's Format › Smart chips. */
export type Look = "name" | "lastFirst" | "email";
const looks: Look[] = ["name", "lastFirst", "email"];
/** The person in the cell picked, where it has one: the heading of the list, and which look it has. */
let chosenPerson: { chip: Chip; look: Look | null } | null = null;
export const tellPerson = (person: typeof chosenPerson) => void (chosenPerson = person);

/** A person's name as a look shows it: "Last, First" of the words of a name, the last first. */
export function shownAs(person: Chip, look: Look): string {
  if (look === "email") return person.email ?? person.name;
  const words = person.name.trim().split(/\s+/u);
  return look === "lastFirst" && words.length > 1 ? `${words[words.length - 1]}, ${words.slice(0, -1).join(" ")}` : person.name;
}
/** The look a chip's words have. */
export const lookOf = (person: Chip, words: string): Look | null => looks.find((look) => shownAs(person, look) === words) ?? null;

/** A cell's column and row by its name. */
export function place(name: string): [number, number] {
  const [, column = "A", row = "1"] = /^\$?([A-Z]+)\$?(\d+)$/u.exec(name.trim().toUpperCase()) ?? [];
  return [[...column].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0), Number(row)];
}
export function letters(column: number): string {
  let made = "";
  for (let n = column; n > 0; n = Math.floor((n - 1) / 26)) made = String.fromCharCode(65 + ((n - 1) % 26)) + made;
  return made;
}

/** Shows the people chips picked in a look, every one of them: their words are their person's name, "Last, First" or address. */
const restyle = (look: Look): Do => async (doing) => {
  // Asked quietly, and what the engine still refuses at the end asked so that the person is told why.
  const [engine, asking] = [quietly(doing), { told: doing.run }];
  const picked = await linksPicked(engine, asking);
  const chips = (picked?.links ?? []).flatMap((link) => {
    const email = /^mailto:(.+)$/iu.exec(link.target)?.[1];
    return email ? [{ ...link, email }] : [];
  });
  // None picked: nothing changes, nor the look ticked.
  if (!picked || !chips.length) return;
  // Each person asked of the drive once, however many chips name them.
  const people = await eachOnce(chips.map(({ email }) => email), async (email) => (await doing.chips?.person(decodeURIComponent(email))) ?? null);
  // The drive has been asked who they are meanwhile: only those still there are written again, and only where their words change.
  const still = (await linksNow(engine, picked.sheet, chips.map(({ cell }) => cell), asking)) ?? [];
  await answered(engine, chips.flatMap((chip, n): Call[] => {
    const person = still[n] === chip.target ? people.get(chip.email) : null;
    const words = person ? shownAs(person, look) : chip.text;
    return person && words !== chip.text ? [["insert.link", { sheet: picked.sheet, cell: chip.cell, target: person.url, text: words }]] : [];
  }), asking);
  if (chosenPerson) chosenPerson = { ...chosenPerson, look };
};
const lookLabels: Record<Look, "chips.lookName" | "chips.lookLastFirst" | "chips.lookEmail"> = { name: "chips.lookName", lastFirst: "chips.lookLastFirst", email: "chips.lookEmail" };
/** Format › Smart chips of a sheet: the people chip picked, and the three looks. */
export const sheetChipLooks: Line = under("insert.smartChips", [
  { label: "chips.personChip", heading: true, textAt: () => (chosenPerson ? chosenPerson.chip.name : t("chips.personChip")) },
  ...looks.map((look): Line => ({ label: lookLabels[look], on: () => chosenPerson?.look === look, do: restyle(look) })),
]);

/** Data › Data extraction, the side sheet that draws a chip's facts out into the cells beside it. */
export const extractLine: Line = { label: "chips.extract", do: (doing) => doing.chips?.panel("extract") };
