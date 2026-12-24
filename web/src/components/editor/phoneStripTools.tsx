import type { ComponentType } from "react";
import { DotsHorizontal, type LeafenIconProps, TurnIntoIcon } from "@/icons/leafen";
import type { PhoneTool } from "./PhoneSelectionTools";
import styles from "./NativePhoneToolbar.module.css";

// A phone's editing strip: every
// tool its own cell, an icon alone, no list's chevron and no cell of several.
// It has no AI or dictation tool: no built-in AI, dictation left to the
// keyboard's own.

/** What writes: +, Aa, turn into, picture, "@", undo (redo beside it while there is one to redo), comment. */
const WRITE = ["add", "textStyle", "turn", "image", "mention", "undo", "redo", "comment"];
/** Deleting the line, at the end where no thumb lands on it by mistake, and ⋯. */
const END = ["delete", "more"];
/** A text line's tools, scrolled along: what writes, what moves it, then the end. */
const LINE = [...WRITE, "indent", "outdent", "moveUp", "moveDown", ...END];
/** A list item's: its nesting first, out before in, then as a line's. */
const LIST = ["outdent", "indent", "moveUp", "moveDown", ...WRITE, ...END];
/** A page title's: the picture and "@" alone. */
const TITLE = ["image", "mention"];

/**
 * The lines a list item's order is for: bulleted, numbered, to-do and toggle
 * lines alike.
 */
const LIST_LINES = new Set(["bulleted_list_item", "numbered_list_item", "to_do", "toggle"]);

/** Marks drawn for a tool the wider screens write as a word. */
const MARKS: Record<string, ComponentType<LeafenIconProps>> = { turn: TurnIntoIcon, more: DotsHorizontal };

/**
 * A phone's caret tools from the wider screens' (`tools`, by key), in the
 * app's order for the field the caret is in, and its "Aa" (`textStyle`),
 * which turns the strip to the line's marks.
 */
export function phoneStripTools(tools: readonly PhoneTool[], at: { title: boolean; blockType?: string; textStyle(): void }) {
  const byKey = new Map(tools.map(tool => [tool.key, tool]));
  byKey.set("textStyle", { key: "textStyle", label: <span className={styles.textStyle} aria-hidden="true">Aa</span>, run: at.textStyle });
  const order = at.title ? TITLE : at.blockType && LIST_LINES.has(at.blockType) ? LIST : LINE;
  return order.flatMap(key => {
    const tool = byKey.get(key);
    // Redo stands only while there is something to redo: it comes with an undo and goes once all is redone or typed over.
    if (!tool || key === "redo" && tool.disabled) return [];
    const icon = MARKS[key] ?? tool.icon;
    return [{ ...tool, icon, label: icon ? undefined : tool.label, arrow: false, group: undefined }];
  });
}
