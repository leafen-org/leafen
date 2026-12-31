import type { Editor } from "@tiptap/core";
import { Fragment, type Node } from "@tiptap/pm/model";
import type { Transaction } from "@tiptap/pm/state";
import type { NativeProjectedBlock } from "./nativeTiptapBinding";
import { insideNotDrawn } from "./closedToggleLines";
import { nativeTiptapTextFields } from "./nativeTiptapTextFields";

// What a line's start and end join with (nativeTiptapMergeKeys): the text
// looked for either way, and how a joined line's block is taken out.

export const TEXT_NODES = new Set(["nativeText", "nativeCode"]);
export const PASSED_OVER = new Set([
  "divider", "image", "video", "audio", "file", "pdf", "bookmark", "link_preview", "embed", "child_page", "link_to_page",
]);
export const STRUCTURE = new Set(["synced_block", "column_list", "column"]);
export const COLUMNS = new Set(["column_list", "column"]);

export type Blocks = readonly NativeProjectedBlock[];
export type MergeOptions = {
  withNextUndo(step: (forward: boolean) => void): void;
  pageId(): string;
  undo(): void;
  /** Takes a block out by the graph's rules, with a change to the text, as one Undo. */
  removeWith(blockId: string, change: () => void): void;
};
/** Where joined text goes: a line's text or a table's cell. */
export type Spot = { node: NativeProjectedBlock["node"]; contentFrom: number };
export type Database = { database: NativeProjectedBlock };
/** A block's caption: joined into looking back, pulled in with its block taken out looking on. */
export type Caption = Spot & { block: NativeProjectedBlock; field: "caption" };

/**
 * A Mermaid block showing its diagram alone: its code shows no text, and the
 * joins pass over it as over a picture: ⌫ at the start of the line under
 * one puts the line at the end of the line over it, ⌦ at the end of the line
 * over it pulls the line under it, and ⌫ at its caption's start joins the
 * text before the block.
 */
export function hiddenCode(block: NativeProjectedBlock) {
  const props = block.container.attrs.props as Record<string, unknown> | undefined;
  return block.node.type.name === "nativeCode" && String(props?.language ?? "").trim() === "mermaid" && props?.previewFormat === "preview";
}

/** Whether a line isn't drawn, a block around it not drawing its own (insideNotDrawn): the joins pass over it, and it takes no words out of sight. */
export function hidden(byId: Map<string, NativeProjectedBlock>, block: NativeProjectedBlock) {
  const around: NativeProjectedBlock[] = [];
  for (let at = block.projectionParentId; at; at = around[0]!.projectionParentId) {
    const holder = byId.get(at);
    if (!holder) break;
    around.unshift(holder);
  }
  return around.some(({ container }, index) => insideNotDrawn(container, index + 1));
}

export function within(byId: Map<string, NativeProjectedBlock>, block: NativeProjectedBlock, ancestorId: string) {
  for (let id = block.projectionParentId; id; id = byId.get(id)?.projectionParentId ?? null) if (id === ancestorId) return true;
  return false;
}

/** A block's caption as a place to join, when it shows one. */
function captionOf(block: NativeProjectedBlock): Caption | undefined {
  const caption = nativeTiptapTextFields([block]).find((field) => field.field === "caption");
  return caption ? { ...caption, field: "caption" } : undefined;
}

/** The text a line joins, looking one way from it; null stops the key there. */
export function joinTarget(blocks: Blocks, from: NativeProjectedBlock, step: 1 | -1): NativeProjectedBlock | Caption | Spot | Database | null {
  const byId = new Map(blocks.map((block) => [block.id, block]));
  for (let index = blocks.indexOf(from) + step; index >= 0 && index < blocks.length; index += step) {
    const candidate = blocks[index], kind = String(candidate.container.attrs.kind);
    if (hidden(byId, candidate)) continue;
    // Looking back, the line's own parents are not before it, but for a
    // callout's text and one with none, and its column and columns: a
    // column's first line joins the last line of the column before it, the
    // first column's the text before the columns (⌫ at the second of two
    // columns' start, the middle of three's and the first column's: a
    // letter then goes in where the texts met; a column left with nothing
    // goes); a synced block's first line the text before it.
    if (step < 0 && within(byId, from, candidate.id) && kind !== "callout" && !STRUCTURE.has(kind)) return null;
    // Looking back, a block's caption is the text before it, the nearest there
    // is, a code block's before its code: ⌫ on an empty line under a
    // captioned picture, video, file, bookmark or embed puts the caret at the
    // caption's end, the line gone; a line's words join the caption of a
    // picture or of a code block, its code shown or not, a letter then going
    // where they met. Looking on, a picture's or a diagram shown alone's
    // caption is the next text, and the block goes with the caption pulled in
    // (⌦ at the end of the line over a captioned picture pulls its caption and
    // takes the picture out, one Undo bringing both back); a code shown comes
    // before its caption.
    const caption = step < 0 || PASSED_OVER.has(kind) || hiddenCode(candidate) ? captionOf(candidate) : undefined;
    if (caption) return caption;
    if (TEXT_NODES.has(candidate.node.type.name) && !hiddenCode(candidate)) return candidate;
    if (step < 0 && candidate.node.type.name === "nativeTableCells") {
      return nativeTiptapTextFields([candidate]).filter((field) => typeof field.field === "number").at(-1) ?? null;
    }
    if (kind === "inline_database") return { database: candidate };
    if (PASSED_OVER.has(kind) || STRUCTURE.has(kind) || kind === "callout" || hiddenCode(candidate)) continue;
    return null;
  }
  return null;
}

/**
 * Whether ⌃⌥⌫ at a line's start or ⌥⌦ at its end joins this: only a line's
 * text or the page's title. Code, an inline database and a table are left
 * alone.
 */
export const wordJoins = (target: NativeProjectedBlock | Caption | Spot | Database) => "container" in target && target.node.type.name === "nativeText";

/**
 * Takes a line's block out, the lines under it taking its place; a block's
 * only line leaves no empty line under it (Delete at a line's end joins its
 * one nested line, none left).
 */
export function takeOut(tr: Transaction, later: NativeProjectedBlock) {
  const start = later.contentFrom - 2, children = later.container.lastChild;
  const $start = tr.doc.resolve(start), holder = $start.depth > 1 ? $start.node($start.depth - 1) : null;
  // The last line a callout with no text of its own holds takes the callout along.
  if (holder?.attrs.kind === "callout" && holder.firstChild?.type.name === "nativeWidget" && $start.parent.childCount === 1
    && children?.type.name !== "nativeChildren") {
    // The page keeps a line of its own.
    if (tr.doc.childCount === 1) tr.replaceWith(0, tr.doc.content.size, later.container.type.create({ ...later.container.attrs, kind: "paragraph", props: {} },
      later.container.type.schema.nodes.nativeText.create()));
    else tr.delete($start.before($start.depth - 1), $start.after($start.depth - 1));
    return;
  }
  const lines = children?.type.name === "nativeChildren" ? children.content : Fragment.empty;
  // The schema wants a block's lines to hold one, so its last going takes the lines with it.
  if (!lines.size && $start.parent.type.name === "nativeChildren" && $start.parent.childCount === 1) {
    tr.delete($start.before(), $start.after());
    return;
  }
  tr.replaceWith(start, start + later.container.nodeSize, lines);
}

/** Whether a block is a callout with no text of its own and this line is inside it. */
export function heldBy(holder: NativeProjectedBlock, line: NativeProjectedBlock) {
  return holder.container.attrs.kind === "callout" && holder.node.type.name === "nativeWidget" && line.projectionParentId === holder.id;
}

/** Whether a line is all a synced block or a column holds. */
export function holdsItsHolder(doc: Node, later: NativeProjectedBlock) {
  const $start = doc.resolve(later.contentFrom - 2);
  return $start.depth > 1 && $start.parent.childCount === 1 && later.container.lastChild?.type.name !== "nativeChildren"
    && ["synced_block", "column"].includes(String($start.node($start.depth - 1).attrs.kind));
}

/** Whether taking out `later`'s column leaves one of two, `earlier` being in the other. */
export function endsColumns(doc: Node, earlier: NativeProjectedBlock | Spot, later: NativeProjectedBlock) {
  const $start = doc.resolve(later.contentFrom - 2), depth = $start.depth - 2;
  return depth > 0 && $start.node(depth + 1).attrs.kind === "column" && $start.node(depth).childCount === 2
    && earlier.contentFrom > $start.start(depth) && earlier.contentFrom < $start.end(depth);
}


export function mergeOptions(editor: Editor) {
  return editor.extensionManager.extensions.find((extension) => extension.name === "nativeMergeKeys")?.options as MergeOptions | undefined;
}
