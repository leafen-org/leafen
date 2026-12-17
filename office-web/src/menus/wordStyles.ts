// Format › Paragraph styles › Options of a Word file, as Google Docs': the
// person's own default styles, kept with their account (the drive's
// settings, documentStyles) as the original keeps them — saved from this
// document, put on this one, or the document's styles set back to the
// editor's own.
import type { Do, Line } from "./types";

/** The paragraph styles the original's list has, by the engine's ids. */
const kept = ["Normal", "Title", "Subtitle", "Heading1", "Heading2", "Heading3", "Heading4", "Heading5", "Heading6"];
/** What of a style's formatting is the characters', the rest being the paragraph's. */
const characters = new Set(["bold", "italic", "underline", "strike", "color", "font", "fontEastAsia", "size", "caps", "smallCaps", "highlight", "spacing"]);

type Style = { id: string; format?: Record<string, unknown> };
type Saved = { styles?: Record<string, { chr?: Record<string, unknown>; para?: Record<string, unknown> }> };

/** The drive's settings, read as a line is pressed (the menus are read where no server is, to list what they reach). */
const settings = () => import("../driveSettings");

/** Save as my default styles: this document's, as the engine has them. */
const save: Do = async (doing) => {
  const all = ((await doing.run("styles.manage", {})) ?? []) as Style[];
  const styles: NonNullable<Saved["styles"]> = {};
  for (const { id, format = {} } of all.filter((one) => kept.includes(one.id))) {
    const chr = Object.fromEntries(Object.entries(format).filter(([name]) => characters.has(name)));
    const para = Object.fromEntries(Object.entries(format).filter(([name]) => !characters.has(name)));
    styles[id] = { chr, para };
  }
  await (await settings()).keepDocumentStyles({ styles });
};
/** Use my default styles: those saved put on this document's styles of the same names. */
const use: Do = async (doing) => {
  const documentStyles = (await (await settings()).documentStyles()) as Saved | null;
  for (const [style, { chr, para }] of Object.entries(documentStyles?.styles ?? {})) {
    if (kept.includes(style)) await doing.run("styles.modify", { style, ...(chr && Object.keys(chr).length ? { chr } : {}), ...(para && Object.keys(para).length ? { para } : {}) });
  }
};
/** Reset styles: the document's styles the editor's own again. */
const reset: Do = (doing) => doing.run("design.styleSet", { name: "default" });

/** Paragraph styles' Options, in the menu as on the toolbar's list. */
export const styleOptions: Line = { label: "style.options", sub: [
  { label: "style.saveDefault", do: save, finishing: ["styles.manage"] },
  { label: "style.useDefault", do: use },
  { label: "style.reset", do: reset },
] };
