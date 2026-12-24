// A presentation's theme, as its side sheets show and change it (SlideThemes.tsx, ThemeColours.tsx): the one it has,
// those the engine has to give it, and the files one is taken from.
import { entriesOf, partOf } from "../zip";
import { zipOf } from "./bookFiles";
import { keepTheme, schemeOf } from "./fileTheme";

type Engine = (command: string, params?: object) => Promise<unknown>;
/** `colours` in the file's order (slots), each #RRGGBB; none where they aren't known. */
export type DeckTheme = { name: string; colours: string[]; major: string; minor: string };
/** The slots of a file's colour scheme, in the engine's order: text and ground 1 and 2, six accents, a link and one followed. */
export const slots = ["dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"];

/** The files a theme is taken from: a presentation, a template, a theme alone. */
export const themeTypes = [
  "application/vnd.openxmlformats-officedocument.presentationml.presentation", "application/vnd.openxmlformats-officedocument.presentationml.template",
  "application/vnd.ms-officetheme",
];

type Deck = { fonts?: { major?: string; minor?: string }; undo?: string | null; redo?: string | null };
/** The colours last read from the file, and the state of its undo list they were read at. */
let held: { at: string; colours: string[] } | null = null;

/**
 * The theme the slide shown has. The engine tells its colours as one of a theme's own variants; those of a theme with
 * a colour changed are read from the file as it is now, where they are asked for (`own`). The palettes show them too.
 */
export async function deckTheme(engine: Engine, own = false): Promise<DeckTheme> {
  const [deck, { theme = "", current, variants = [] }] = (await Promise.all([engine("document.inspect"), engine("design.variants")])) as [
    Deck, { theme?: string; current?: number | null; variants?: { colors: string[] }[] }];
  const colours = typeof current === "number" ? variants[current]?.colors ?? [] : own ? await coloursRead(engine, theme, deck) : [];
  if (colours.length) keepTheme({ name: theme, colours: colours.slice(0, 10).map((colour) => colour.replace("#", "").toUpperCase()) });
  return { name: theme, colours, major: deck.fonts?.major ?? "", minor: deck.fonts?.minor ?? "" };
}
async function coloursRead(engine: Engine, theme: string, { undo, redo }: Deck): Promise<string[]> {
  const at = JSON.stringify([theme, undo, redo]);
  // Two changes of a colour, one after another, look alike in the undo list.
  if (held?.at === at && undo !== "Colors" && redo !== "Colors") return held.colours;
  const { data = "" } = (await engine("file.saveBytes", { format: "pptx" })) as { data?: string };
  const bytes = Uint8Array.from(atob(data), (letter) => letter.charCodeAt(0));
  const parts = (entriesOf(bytes) ?? []).filter(({ name }) => /^ppt\/theme\/theme\d+\.xml$/u.test(name));
  const read = (await Promise.all(parts.map(async (part) => schemeOf(await partOf(bytes, part))))).filter((one) => one !== null);
  const colours = (read.find((one) => one.theme === theme) ?? read[0])?.colourOf;
  const made = colours ? slots.map((slot) => colours(slot)) : [];
  held = { at, colours: made.every(Boolean) ? made.map((colour) => `#${colour}`) : [] };
  return held.colours;
}

/** The themes the engine has to give. */
export async function themesOffered(engine: Engine): Promise<DeckTheme[]> {
  const { themes } = (await engine("design.themes")) as { themes: { name: string; colors: string[]; major: string; minor: string }[] };
  return themes.map(({ name, colors, major, minor }) => ({ name, colours: colors, major, minor }));
}
/** Whether a presentation's theme is one offered, as it is offered. */
export const sameTheme = (one: DeckTheme, other: DeckTheme): boolean =>
  one.name === other.name && one.major === other.major && one.minor === other.minor && one.colours.every((colour, at) => colour.toUpperCase() === other.colours[at]?.toUpperCase());

const lead = "theme/theme/theme1.xml";
/**
 * A file's bytes as the engine takes a theme from them. A theme file begins at a part that only lists its themes, where
 * the engine looks for the theme itself: one is made to begin at its first theme.
 */
export async function themeBytes(file: Uint8Array): Promise<Uint8Array> {
  const entries = entriesOf(file);
  if (!entries?.some(({ name }) => name === lead) || entries.some(({ name }) => name === "ppt/presentation.xml")) return file;
  const root = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" `
    + `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="${lead}"/></Relationships>`;
  return zipOf(await Promise.all(entries.filter(({ name }) => !name.endsWith("/")).map(async (entry): Promise<[string, Uint8Array]> =>
    [entry.name, entry.name === "_rels/.rels" ? new TextEncoder().encode(root) : await partOf(file, entry)])));
}
