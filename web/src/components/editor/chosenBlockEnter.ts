import type { Dispatch, SetStateAction } from "react";
import type { GraphBlock } from "@/contentGraph";
import { requestEditorBlockCommand } from "./editorCommands";
import type { EditorSelection, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { focusBlockControl, focusEditable, getEditable } from "./focus";
import { blockCaptionShown } from "./blockCaptionModel";
import { requestBlockSetup } from "./blockSetup";
import { enterKeepsView } from "./pageViewChoice";

// What Enter and a link do to a chosen block (useBlockSelectionKeys.ts).

const pageLinkTypes = new Set(["child_page", "child_database", "link_to_page"]);

/** A chosen page, database or link block opens what it links to, as its link does. */
export function openLinkedPage(block: GraphBlock) {
  if (!pageLinkTypes.has(block.type)) return false;
  const row = document.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(block.id)}"]`)?.firstElementChild;
  const link = row?.querySelector<HTMLAnchorElement>("a[href]:not([target])");
  if (!link) return false;
  link.click();
  return true;
}

/**
 * Enter goes to the end of a text block's text or a table's first cell,
 * opens a file's or an embed's replace window, a bookmark's link window or
 * a math block's editor (the block staying chosen), lets go of an inline
 * database but its table, board, list or gallery (enterKeepsView), and starts
 * a new line after any other block, a picture's, a page's or a link's too
 * (a picture chosen by a click: Enter puts an empty line under it and the
 * next letter typed goes there). A chosen tab's name keeps its choice and
 * does nothing: its tab neither opens nor gains a tab after it.
 */
export function enterChosenBlock(anchor: GraphBlock, adapter: NativeEditorGraphAdapter, root: HTMLElement | null,
  setSelection: Dispatch<SetStateAction<EditorSelection>>) {
  if (anchor.parentId && adapter.graph.blocks.some((block) => block.id === anchor.parentId && block.type === "tab")) return;
  if (anchor.type === "equation") {
    requestBlockSetup(anchor.id);
    return;
  }
  if (anchor.type !== "inline_database" || !enterKeepsView(root, anchor.id)) setSelection(new Set());
  if (anchor.type === "inline_database") return;
  if (anchor.type === "file" || anchor.type === "embed" || anchor.type === "bookmark") {
    if (anchor.content.fileId || anchor.content.url) requestEditorBlockCommand(anchor.id, "mediaReplace");
    else requestBlockSetup(anchor.id);
    return;
  }
  const firstRow = anchor.type === "table" ? document.querySelector(`[data-block-id="${CSS.escape(anchor.id)}"] [data-native-table-cell]`)
    ?.closest("[data-block-id]")?.getAttribute("data-block-id") : null;
  if (firstRow && focusBlockControl(firstRow, "[data-native-table-cell]")) return;
  if (getEditable(anchor.id)) {
    focusEditable(anchor.id, "end");
    return;
  }
  // A picture's caption takes the caret at its end, with no new line (the
  // captioned picture chosen by a click: the next letter typed goes after
  // the caption's last word).
  if (blockCaptionShown(anchor) && focusBlockControl(anchor.id, "[data-native-caption]")) return;
  const created = adapter.insertAfter(anchor.id, "paragraph");
  if (created) focusEditable(created.id, "start");
}
