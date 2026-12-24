// A workbook's theme: its name, its twelve colours — those its cells, tables and charts are drawn in where they were
// given one of the theme's — and its two fonts, and the themes offered for it (SheetThemes.tsx). The engine tells
// what the workbook has now; the palettes show the same (fileTheme.ts), told here as it changes.
import type { MessageKey } from "../i18n";
import { fileTheme, keepTheme, themesHad } from "./fileTheme";

type Engine = (command: string, params?: object) => Promise<unknown>;
/**
 * `colours` in the engine's order: light and dark 1, light and dark 2, six accents, a link and one followed. `told`:
 * the engine tells them and the fonts as they are now, so that they can be changed one at a time.
 */
export type BookTheme = { name: string; colours: string[]; heading: string; body: string; told: boolean };

/** The themes offered, by the names the engine and the file keep them under. */
export const themes: { name: string; colours: string[] }[] = ([
  ["Craft", "FFFFFF 000000 E8E8E8 0E2841 156082 E97132 196B24 0F9ED5 A02B93 4EA72E 467886 96607D"],
  ["Slate", "FFFFFF 1F2328 EEF1F4 3B4652 4F6D8A 8AA1B8 C27C4C 6F9A72 9D6C9B D3B25A 2F6FB0 7A5C8F"],
  ["Meadow", "FFFFFF 16241A EEF4EA 2E4A33 4D8B3F 9BC53D E4B33A 2E8C83 C4643C 7B6A9E 2B7A57 6E7F3A"],
  ["Ember", "FFFFFF 2A1A14 F6EEE8 5A2E1E D9532B F2994A F2C94C 8C3B2E 4A6FA5 6F8F4E B5472A 8C6A5A"],
  ["Ocean", "FFFFFF 0B1E2D E8F1F7 123A5A 1F78B4 33A6CC 52C7B8 3B5BA5 F2A65A 8E6CB8 1A6FA8 6A7FB0"],
  ["Orchid", "FFFFFF 24152B F3EDF6 4B2C5E 8E44AD C56CF0 F78FB3 3DC1D3 F5CD79 63CDDA 7E3FA0 B066B0"],
  ["Graphite", "FFFFFF 111111 EDEDED 333333 595959 7F7F7F A5A5A5 3C78D8 CC4125 6AA84F 3C78D8 8E7CC3"],
] as const).map(([name, colours]) => ({ name, colours: colours.split(" ") }));

/** The colours a person changes, by their places, with their names. */
export const parts: [at: number, label: MessageKey, n?: number][] = [
  [1, "theme.text"], [0, "theme.chartBackground"], ...[1, 2, 3, 4, 5, 6].map((n): [number, MessageKey, number] => [n + 3, "theme.accent", n]), [10, "theme.link"],
];
/** The name a theme of the person's own is kept under. */
export const OWN = "Custom";

/** The file's order of a theme's colours (fileTheme.ts), dark before light, and the engine's. */
const swapped = ([light1, dark1, light2, dark2, ...others]: string[]) => [dark1, light1, dark2, light2, ...others];

/** The theme the workbook has now. */
export async function bookTheme(engine: Engine): Promise<BookTheme> {
  const told = (await engine("document.inspect")) as { theme?: string; themeColors?: string[]; themeFonts?: { major?: string; minor?: string } };
  const [name, read] = [told.theme ?? "", fileTheme()];
  const colours = told.themeColors ?? themes.find((one) => one.name === name)?.colours ?? themesHad.get(name)
    ?? (read ? [...swapped(read.colours), ...themes[0].colours.slice(10)] : themes[0].colours);
  themesHad.set(name, colours);
  return { name, colours, heading: told.themeFonts?.major ?? "", body: told.themeFonts?.minor ?? "", told: Boolean(told.themeColors) };
}
/** The theme the file came with, or the person's own, where the workbook has had one since it opened: none of those offered. */
export const ownTheme = (): { name: string; colours: string[] } | null => {
  const [name, colours] = [...themesHad].filter(([had]) => !themes.some((one) => one.name === had)).at(-1) ?? [];
  return name !== undefined && colours ? { name, colours } : null;
};
/** Has the palettes show a theme's colours. */
export const showTheme = ({ name, colours }: BookTheme): void => keepTheme({ name, colours: swapped(colours).slice(0, 10) });

/** Gives the workbook a theme, or a font or a colour of its own; the palettes show its colours from then on. */
export async function putTheme(engine: Engine, theme: BookTheme): Promise<void> {
  themesHad.set(theme.name, theme.colours);
  await engine("pageLayout.theme", {
    name: theme.name, colors: theme.colours.map((colour) => `#${colour}`), ...(theme.heading ? { majorFont: theme.heading } : {}), ...(theme.body ? { minorFont: theme.body } : {}) });
  showTheme(theme);
}
