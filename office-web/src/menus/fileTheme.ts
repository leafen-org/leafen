// The theme colours of the file open, as the palettes show them: a sheet's
// eight (its dark and light text and six accents), a presentation's ten under
// its theme's name. Read from the file's theme part when it opens.
import { entriesOf, partOf } from "../zip";

export type FileTheme = { name: string; colours: string[] };

let kept: FileTheme | null = null;

/** The theme of the file open, or null where it has none or is not read yet. */
export const fileTheme = () => kept;
/** The theme given the file since it opened: what the palettes show from then on. */
export const keepTheme = (theme: FileTheme): void => void (kept = theme);
/** The colours of the themes the file has had since it opened, by their names: one undone to is known again. */
export const themesHad = new Map<string, string[]>();

const parts: Record<string, string> = { xlsx: "xl/theme/theme1.xml", pptx: "ppt/theme/theme1.xml", docx: "word/theme/theme1.xml" };

const letters = new TextDecoder();
/** A theme part's name and the colours of its scheme, by the names of their slots: null where a colour can't be told. */
export function schemeOf(part: Uint8Array): { theme: string; scheme: string; colourOf: (slot: string) => string | null } | null {
  const xml = new DOMParser().parseFromString(letters.decode(part), "application/xml");
  const scheme = xml.getElementsByTagNameNS("*", "clrScheme")[0];
  if (!scheme) return null;
  const colourOf = (slot: string) => {
    const at = scheme.getElementsByTagNameNS("*", slot)[0];
    const value = at?.getElementsByTagNameNS("*", "srgbClr")[0]?.getAttribute("val") ?? at?.getElementsByTagNameNS("*", "sysClr")[0]?.getAttribute("lastClr");
    return value && /^[0-9A-Fa-f]{6}$/u.test(value) ? value.toUpperCase() : null;
  };
  return { theme: xml.documentElement.getAttribute("name") ?? "", scheme: scheme.getAttribute("name") ?? "", colourOf };
}

/** Reads the theme of the bytes opened; one that cannot be read leaves none. */
export async function readTheme(kind: string, bytes: Uint8Array): Promise<void> {
  kept = null;
  themesHad.clear();
  try {
    const entry = entriesOf(bytes)?.find(({ name }) => name === parts[kind]);
    const read = entry && schemeOf(await partOf(bytes, entry));
    if (!read) return;
    const colours = ["dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6"].map(read.colourOf);
    if (colours.some((colour) => !colour)) return;
    kept = { name: read.scheme, colours: colours as string[] };
  } catch {
    kept = null;
  }
}
