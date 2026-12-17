// The theme colours of the file open, as the original's palettes show them: a
// sheet's eight (its dark and light text and six accents), a presentation's
// ten under its theme's name. Read from the file's theme part when it opens.
import { entriesOf, partOf } from "../zip";

export type FileTheme = { name: string; colours: string[] };

let kept: FileTheme | null = null;

/** The theme of the file open, or null where it has none or is not read yet. */
export const fileTheme = () => kept;

const parts: Record<string, string> = { xlsx: "xl/theme/theme1.xml", pptx: "ppt/theme/theme1.xml", docx: "word/theme/theme1.xml" };

/** Reads the theme of the bytes opened; one that cannot be read leaves none. */
export async function readTheme(kind: string, bytes: Uint8Array): Promise<void> {
  kept = null;
  try {
    const entry = entriesOf(bytes)?.find(({ name }) => name === parts[kind]);
    if (!entry) return;
    const xml = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
    const scheme = xml.getElementsByTagNameNS("*", "clrScheme")[0];
    if (!scheme) return;
    const colourOf = (slot: string) => {
      const at = scheme.getElementsByTagNameNS("*", slot)[0];
      const value = at?.getElementsByTagNameNS("*", "srgbClr")[0]?.getAttribute("val") ?? at?.getElementsByTagNameNS("*", "sysClr")[0]?.getAttribute("lastClr");
      return value && /^[0-9A-Fa-f]{6}$/u.test(value) ? value.toUpperCase() : null;
    };
    const slots = ["dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6"];
    const colours = slots.map(colourOf);
    if (colours.some((colour) => !colour)) return;
    kept = { name: scheme.getAttribute("name") ?? "", colours: colours as string[] };
  } catch {
    kept = null;
  }
}
