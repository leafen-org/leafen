// The paragraph styles of a Word file as Format › Paragraph styles and the
// toolbar's list have them: each applied by its name or brought to what is
// picked, and Options — the person's own default styles, kept with their
// account (the drive's settings, documentStyles): saved from this document, put
// on this one, or the document's styles set back to the editor's own.
import { t, type MessageKey } from "../i18n";
import { saidOf } from "../refusals";
import { fileStyles, type FileStyle, type LineSpacing } from "./fileStyles";
import { styleLooks } from "./styleLooks";
import type { Do, Doing, Here, Line, Tool } from "./types";

/** A style's line, its command or style, its keys, and the name its lines give it where that is other than the line's, as Subtitle's. */
const headings: [MessageKey, string, string, string?, MessageKey?][] = [
  ["style.normal", "para.normal", "Normal", "Mod+Shift+N"],
  ["style.title", "", "Title"],
  ["style.subtitle", "", "Subtitle", undefined, "style.subtitleName"],
  ["style.heading1", "para.heading1", "Heading1", "Mod+Alt+1"],
  ["style.heading2", "para.heading2", "Heading2", "Mod+Alt+2"],
  ["style.heading3", "para.heading3", "Heading3", "Mod+Alt+3"],
  ["style.heading4", "", "Heading4"],
  ["style.heading5", "", "Heading5"],
  ["style.heading6", "", "Heading6"],
];
const apply = (command: string, style: string): Do => (doing) => (command ? doing.run(command) : doing.run("para.style", { style }));

/** A style's list: applied by its name, or brought to what is picked. */
const styleLines = ([label, command, style, keys, named = label]: (typeof headings)[number]): Line[] => [
  { label: "style.apply", textAt: () => t("style.applyNamed", { name: t(named) }), do: apply(command, style), keys, on: (here) => here.style === style },
  { label: "style.update", textAt: () => t("style.updateNamed", { name: t(named) }), do: (doing) => doing.run("styles.updateToMatch", { style }) },
];

type Saved = { styles?: Record<string, { chr?: Record<string, unknown>; para?: Record<string, unknown> }> };

/** The drive's settings, read as a line is pressed (the menus are read where no server is, to list what they reach). */
const settings = () => import("../driveSettings");

/** What a style that says nothing of it has, said when it is saved: put on a style that has it otherwise, it is as saved. Its indents are left: a numbered heading's are its number's. */
const plain: FileStyle = {
  chr: { bold: false, italic: false, strike: false, caps: false, smallCaps: false, color: "auto" },
  para: { align: "left", spaceBefore: 0, spaceAfter: 0, lineSpacing: { rule: "multiple", value: 1 } },
};

/** Save as my default styles: this document's, whole, read of the file as the engine writes it now. */
const save: Do = async (doing) => {
  const { documentStyles, keepDocumentStyles } = await settings();
  const file = await doing.made?.("leafen-styles.docx", "file.save", { copy: true });
  if (!file) return;
  const found = await fileStyles(file);
  const styles = Object.fromEntries(headings.flatMap(([, , id]) => {
    const style = found.get(id);
    return style ? [[id, { chr: { ...plain.chr, ...style.chr }, para: { ...plain.para, ...style.para } }]] : [];
  }));
  const failed = (error: unknown) => doing.tell?.(t("home.failed", { message: saidOf(error) }));
  try {
    const before = await documentStyles();
    await keepDocumentStyles({ styles });
    doing.tell?.(t("style.defaultSaved"), () => void keepDocumentStyles(before).catch(failed));
  } catch (error) {
    failed(error);
  }
};

/** What was done to the document's styles said, with its undoing. */
const changed = (doing: Doing) => doing.tell?.(t("style.changed"), () => void doing.run("edit.undo"));
/** Reset styles: the document's styles the editor's own again. */
const reset: Do = async (doing) => {
  await doing.run("design.styleSet", { name: "default" });
  changed(doing);
};
/** A line's height as the engine takes it: styles saved before were kept with that of so many lines as the number alone. */
const heightOf = (kept: unknown): LineSpacing | unknown => (typeof kept === "number" ? { rule: "multiple", value: kept } : kept);
/** Use my default styles: those saved put on this document's styles of the same names; the editor's own where none are saved. */
const use: Do = async (doing) => {
  const { styles } = ((await (await settings()).documentStyles()) as Saved | null) ?? {};
  if (!styles) return reset(doing);
  const there = new Set((((await doing.run("styles.list")) ?? []) as { id: string }[]).map(({ id }) => id));
  for (const [, , style] of headings) {
    const { chr, para } = styles[style] ?? {};
    if (!there.has(style) || (!chr && !para)) continue;
    await doing.run("styles.modify", { style, ...(chr ? { chr } : {}), ...(para ? { para: "lineSpacing" in para ? { ...para, lineSpacing: heightOf(para.lineSpacing) } : para } : {}) });
  }
  changed(doing);
};

/** Paragraph styles' Options, in the menu as on the toolbar's list. */
const styleOptions: Line = { label: "style.options", sub: [
  { label: "style.saveDefault", do: save, finishing: ["file.save"] },
  { label: "style.useDefault", do: use, finishing: ["styles.list"] },
  { label: "style.reset", do: reset },
] };

/** Format › Paragraph styles' lines of the styles, and their Options. */
export const styleMenu: Line[] = [...headings.map((heading): Line => ({ label: heading[0], sub: styleLines(heading) })), "line", styleOptions];

/** The headings the toolbar's list has at least. */
const fewest = 3;
/** The deepest heading the document has, as last read: its list offers the one under it too. */
let deepest = 0;
const nth = (style?: string) => Number(/^Heading([1-6])$/u.exec(style ?? "")?.[1] ?? 0);

/**
 * The toolbar's styles: text, title, subtitle and the headings down to the one under the deepest used, three at least and
 * the one the caret is in, each with its list, and the options — each by the name its lines give it.
 */
const styleList = (here: Here): Line[] => [
  ...headings.filter(([, , style]) => nth(style) <= Math.max(fewest, deepest + 1) || here.style === style).map((heading): Line => ({
    label: heading[4] ?? heading[0], do: apply(heading[1], heading[2]), on: (now) => now.style === heading[2], lit: (now) => now.style === heading[2], sub: styleLines(heading),
  })),
  styleOptions,
];

export const stylesTool: Tool = { shown: (here) => here.style ?? "", label: "tool.styles", width: 122, lines: styleList, looks: async (doing) => {
  // Read as the list opens: how deep the document's headings go, each line drawn as its style.
  const [by, outline] = await Promise.all([styleLooks(doing, headings.map(([, , id]) => id)), doing.run("outline.state")]);
  deepest = Math.max(0, ...((outline as { levels?: number[] } | undefined)?.levels ?? []).filter((level) => level <= 6));
  return Object.fromEntries(headings.flatMap(([label, , id, , named = label]) => [[label, by[id]], [named, by[id]]]));
} };
