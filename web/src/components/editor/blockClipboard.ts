import { setBlockRichTexts } from "@/lib/collaborativeText";
import { graphTextBlockTypes, type ContentGraph, type GraphBlock } from "@/contentGraph";
import { copyTextWithBlocks, writeTextWithBlocks } from "@/lib/clipboard";
import { clipboardServer, copiedBlockContent, copiedWords } from "@/lib/clipboardServer";
import { yTextToRichText } from "@/lib/collaborationCrdtCodec";
import { newId } from "@/lib/ids";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { spansToPlainText, type Block, type TextSpan } from "@/lib/types";
import { pageLinkTargetKnown } from "@/lib/pageLinkTargets";
import { withCurrentPersonName } from "@/lib/peopleDirectory";
import { blocksClipboardHtml, blocksTreeHtml, blocksCopyMarkdown } from "./blockMarkdown";
import { selectedRootsInOrder } from "./blockSelectionKeyboard";
import { syncedBlockSource, type SyncedBlockSource } from "./syncedBlockModel";
import { syncedOriginalShown, type SyncedCopySide } from "./syncedCopyPlaces";
import { contentWithOwnViews } from "./blockViewCopies";
import { tidyColumns } from "./columnLayoutModel";
import { editorBlockChildren, removeEditorBlocks } from "./editorGraphModel";
import { normalizePastedLink } from "./editorInputModel";
import { bareNameLinks, writtenBare } from "./autoLinkRule";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { CopiedLines } from "./nativeTiptapCopiedWords";
import { pastedLineBlocks } from "./pastedLine";
import { COPIED_DATABASE, COPIED_PAGE, copiedDatabase, CUT_PAGE, pastesServerBlocks } from "./serverPastedBlocks";
import { notionCopy, pastesTextOverHtml } from "./pastedHtmlChoice";
import { pastedHere } from "./cutBlocksBack";
import { planPastedBlocks } from "./pastedBlocksPlan";
import { pastedSyncedBlock } from "./syncedBlockClipboard";
import {
  parseInternalPastedBlocks, parsePastedHtml, parsePastedMarkdown, type PastedBlock,
} from "./markdownPaste";

import {
  EDITOR_CLIPBOARD_BOUNDS as CLIPBOARD_BOUNDS,
  EDITOR_MARKDOWN_BOUNDS as MARKDOWN_BOUNDS,
  EDITOR_PASTE_BOUNDS as PASTE_BOUNDS,
} from "./editorClipboardPolicy";

const textBlockTypes = new Set<string>(graphTextBlockTypes);

function blockSpans(adapter: Pick<NativeEditorGraphAdapter, "collaborationDocument">, block: GraphBlock): TextSpan[] {
  const document = adapter.collaborationDocument;
  if (!textBlockTypes.has(block.type) || !document) return [];
  return yTextToRichText(document.getText(`block:${block.id}`)) ?? [];
}

/**
 * What blocks are copied from: a page's graph, its lines' words and the
 * names of the pages they name now — the open page's editor, or a page's
 * graph read with its words for "페이지 내용 복사하기" (pageContentsCopy.ts).
 */
export type BlockCopySource = {
  graph: ContentGraph;
  pageId: string;
  workspaceId: string;
  spans(block: GraphBlock): TextSpan[];
  pageTitle(pageId: string): string | undefined;
  /** The page a linked comment is on, as its card shows it: none where the reader can't open it. */
  commentPage?(commentId: string): { pageId: string; title: string } | undefined;
  /** The page a synced copy here shows its original from, another page, as read: none where it can't be read. */
  syncedOriginal?(copy: GraphBlock, source: SyncedBlockSource): BlockCopySource | undefined;
};

function editorCopySource(adapter: NativeEditorGraphAdapter): BlockCopySource {
  const pageTitle = (pageId: string) => adapter.moveContext?.pages.find((page) => page.id === pageId)?.title.trim();
  // A copy's original on another page as its editor shows it (SyncedOriginalEditor), copies in it as theirs do.
  const shownFrom = (side: SyncedCopySide): BlockCopySource => ({
    graph: side.graph, pageId: side.pageId, workspaceId: side.workspaceId, spans: (block) => blockSpans(side, block), pageTitle,
    commentPage: (commentId) => {
      const target = pageLinkTargetKnown(adapter.session, side.pageId, "comment", commentId);
      return target?.available && target.pageId ? { pageId: target.pageId, title: pageTitle(target.pageId) || target.title || "" } : undefined;
    },
    syncedOriginal: (copy) => {
      const shown = syncedOriginalShown(side.pageId, copy.id);
      return shown ? shownFrom(shown) : undefined;
    },
  });
  return shownFrom(adapter);
}

/**
 * Copies blocks with what they hold, as Markdown text, as HTML and as Leafen
 * blocks, which paste back as the same blocks — a synced block, original or
 * copy, as a copy of its original, its text going to other apps. A line
 * whose words were
 * all copied (`line`) gives them as words are copied (copiedWords). Words
 * copied over lines (`chosen`, by line the words of it chosen when not all)
 * give the lines they run over, what those hold only where the words run.
 */
function editorBlockClipboard(adapter: NativeEditorGraphAdapter, blockIds: readonly string[], cut = false, line = false,
  chosen?: ReadonlyMap<string, TextSpan[] | null>) {
  return blockClipboard(editorCopySource(adapter), blockIds, cut, line, chosen);
}

/**
 * A page's blocks, every one of them in order, as other apps take their copy
 * in words: what "페이지 내용 복사하기" copies, the same words as ⌘C of
 * every block of the page. "" for a page with none.
 */
export function pageBlocksCopyText(source: BlockCopySource): string {
  const ids = editorBlockChildren(source.graph, null).map((block) => block.id);
  return ids.length ? blockClipboard(source, ids)?.markdown ?? "" : "";
}

function blockClipboard(from: BlockCopySource, blockIds: readonly string[], cut = false, line = false,
  chosen?: ReadonlyMap<string, TextSpan[] | null>) {
  const graph = from.graph;
  const roots = selectedRootsInOrder(graph, new Set(blockIds));
  if (roots.length === 0) return null;
  const modelBlocks: Block[] = [];
  // A page's line, or a link to one, copies as the page's title, which the
  // line shows from the workspace's pages rather than keeps.
  const linkedPageTitle = (src: BlockCopySource, block: GraphBlock) => {
    if (block.type !== "child_page" && block.type !== "link_to_page" && block.type !== "child_database") return undefined;
    const id = [block.content.childPageId, block.content.pageId].find((value): value is string => typeof value === "string" && value.trim() !== "");
    return (id && src.pageTitle(id)) || undefined;
  };
  // A block as other apps take its copy (blocksCopyMarkdown, blocksTreeHtml), from the page it is on, under the id
  // and holder it has in the copy.
  const model = (src: BlockCopySource, block: GraphBlock, index: number, id: string, parentId: string | null, rich: TextSpan[]) => {
    const source = block.type === "inline_database" ? src.graph.dataSources.find((candidate) => candidate.id === block.content.dataSourceId) : undefined;
    // Its text for other apps links to the database's own address.
    const databasePage = block.type === "inline_database" ? { childPageId: block.id } : {};
    // A link to a comment, too: its page's title, at the comment there.
    const commentId = block.type === "link_to_page" && typeof block.content.commentId === "string" ? block.content.commentId : "";
    const commentPage = commentId ? src.commentPage?.(commentId) : undefined;
    const linkedPage = commentPage ? { childPageId: commentPage.pageId } : {};
    // A page mention copies as its page's title now, which it shows rather than keeps; a person's as their name now.
    const shown = rich.map((span) => {
      const title = span.mention === "page" && span.pageId ? src.pageTitle(span.pageId) : "";
      return title ? { ...span, text: title } : withCurrentPersonName(span);
    });
    // Around suggested edits other apps take every word shown, and a paste
    // here the blocks as they were before them (copiedWords).
    modelBlocks.push({ id, pageId: src.pageId, parentId, type: block.type as Block["type"],
      content: { ...copiedBlockContent(block.content), ...databasePage, ...linkedPage, rich: copiedWords(shown, false) } as Block["content"],
      plainText: source ? source.title : (commentPage?.title || linkedPageTitle(src, block)) ?? spansToPlainText(rich), position: index });
    return { source, shown };
  };
  // A synced copy of an original on another page gives what the original holds where only text goes (⌘C of every
  // block and "페이지 내용 복사하기" alike), as its page shows it (BlockCopySource.syncedOriginal); nothing where it
  // can't be read, as for a guest not given the original's page, nor for a copy on the original's page or inside
  // what it shows. Its paste stays a copy.
  const original = (src: BlockCopySource, copy: GraphBlock, copyId: string, trail: readonly string[]) => {
    const source = syncedBlockSource(copy, src.pageId, src.graph.blocks);
    const shown = !source.copy || source.pageId === src.pageId || trail.includes(source.blockId) ? undefined : src.syncedOriginal?.(copy, source);
    const walk = (holder: string | null, parentId: string) => shown && editorBlockChildren(shown.graph, holder).forEach((block, index) => {
      const id = `${copyId}/${block.id}`;
      model(shown, block, index, id, parentId, shown.spans(block));
      if (block.type === "synced_block") original(shown, block, id, [...trail, source.blockId]);
      walk(block.id, id);
    });
    walk(source.page ? null : source.blockId, copyId);
  };
  // Each block names itself, for a paste on another server to link to it there (otherServerBlocks.ts).
  const pasted = (block: GraphBlock, index: number): PastedBlock & { id: string } => ({ id: block.id, ...pastedBlock(block, index) });
  const pastedBlock = (block: GraphBlock, index: number): PastedBlock => {
    const rich = chosen?.get(block.id) ?? from.spans(block);
    const { source, shown } = model(from, block, index, block.id, block.parentId, rich);
    const kept = copiedWords(shown, !line);
    const content = copiedBlockContent(block.content);
    // A table's rows go with it whole.
    const children = editorBlockChildren(graph, block.id)
      .filter((child) => !chosen || block.type === "table" || chosen.has(child.id)).map(pasted);
    if (block.type === "inline_database" && !block.content.linkedDatabaseSource) {
      // Cut, it names its workspace's trash: pasted, the same database comes back from it (moveCutDatabaseBlock), once a cut (cutPastes.ts).
      const cutOf = cut ? { cut: true, cutId: newId(), workspaceId: from.workspaceId } : {};
      return { type: "inline_database", content: { [COPIED_DATABASE]: { blockId: block.id, pageId: from.pageId, ...cutOf } } as Block["content"],
        ...(source ? { plainText: source.title } : {}) };
    }
    // A sub-page cut moves with it: pasted, the page comes back from the trash into the page pasted in (moveCutPageBlock).
    if (cut && block.type === "child_page" && block.content.childPageId === block.id) {
      return { type: "child_page", content: { ...block.content, rich, [CUT_PAGE]: block.id } as Block["content"], plainText: spansToPlainText(rich) };
    }
    // A sub-page copied names its page: pasted, the page is copied there (copyPageBlock).
    if (block.type === "child_page" && block.content.childPageId === block.id) {
      return { type: "child_page", content: { ...content, rich: kept, [COPIED_PAGE]: block.id } as Block["content"],
        plainText: spansToPlainText(copiedWords(rich, !line)), children };
    }
    if (block.type === "synced_block") {
      const source = syncedBlockSource(block, from.pageId, graph.blocks);
      // An original cut goes with its blocks: pasted, it is an original
      // holding them, so ⌘X, ⌘V moves one. Its
      // copies came loose as it went, so a copy of it pasted named a block no
      // longer there and showed that its original can't be had.
      if (cut && !source.copy) return { type: "synced_block", content: copiedBlockContent(block.content) as Block["content"], children };
      if (!chosen) original(from, block, block.id, []);
      return { type: "synced_block", content: { syncedBlockId: source.blockId, ...(source.pageId ? { syncedPageId: source.pageId } : {}) } as Block["content"] };
    }
    // A copied toggle pastes closed; a cut one comes back as it was.
    const closed = !cut && TOGGLE_BLOCK_TYPES.has(block.type as never) ? { collapsed: true } : {};
    // A linked database view goes by its database's name, its tabs with it; a page's mention, by its page's (pasted on another server, its link's words).
    return { type: block.type as Block["type"], content: { ...contentWithOwnViews(content, graph, block.id), rich: kept, ...closed } as Block["content"],
      plainText: source ? source.title : spansToPlainText(copiedWords(rich, !line)), children };
  };
  const blocks = roots.map(pasted);
  try {
    const rootsById = new Map(modelBlocks.map((block) => [block.id, block]));
    const markdown = blocksCopyMarkdown(roots.map((root) => rootsById.get(root.id)!), modelBlocks, MARKDOWN_BOUNDS);
    const copyId = newId();
    const html = blocksClipboardHtml(blocksTreeHtml(roots.map((root) => rootsById.get(root.id)!), modelBlocks, MARKDOWN_BOUNDS),
      MARKDOWN_BOUNDS, copyId, clipboardServer());
    // Words copied over lines carry no blocks: a page takes them back as words (nativeTiptapCopiedWords) — but for
    // lines among which the server makes one, a sub-page or a database, which words can't bring: as words, a sub-page
    // pasted on another page was a link to the first one, and cut, a link to a page in the trash.
    if (chosen && !pastesServerBlocks(blocks)) return { markdown, html, data: "" };
    // Where the blocks came from, for a paste in another page to sync with or link to them — its
    // workspace's own pages alone sync with them — and in which workspace and on which server, whose
    // pages and files they name (internalBlockPaste.ts). A cut says so: its blocks move, with nothing
    // left where they were to sync with or link to.
    // Words over lines say so too: the blocks hold more than was chosen of them.
    const source = { pageId: from.pageId, workspaceId: from.workspaceId, blockIds: roots.map((root) => root.id),
      ...cut ? { cut: true } : {}, ...chosen ? { words: true } : {} };
    // A line's words copied whole say so, for a field of words to take them as words (richTextCellLines.ts).
    const words = line ? { line: true } : {};
    // A page's title chosen with its lines is their first heading (titleBodyChoice.ts), in the text the copy goes with.
    const carried = (text: string, heading: readonly PastedBlock[] = []) =>
      JSON.stringify({ version: 2, copyId, text, blocks: [...heading, ...blocks], source, server: clipboardServer(), ...words });
    return { markdown, html, data: carried(markdown), carried };
  } catch {
    return null;
  }
}

/**
 * What words copied over lines give other apps: the lines they run over as a
 * copy of those blocks gives them, as text (blocksCopyMarkdown) and as HTML
 * (blocksTreeHtml), the first's and the last's words only those chosen
 * (`words`); a block holding the line they start in is left out, its lines
 * among them taken out of it; a table is whole (its HTML is its block
 * copy's, `<h2>`, `<ul><li>`). Null when the page has none of the lines.
 * With a sub-page or a database among them they carry the lines as blocks
 * too, each of only the words chosen of it, for a page here to paste: the
 * copied page comes as a copy, and a `cut` one itself, back from the trash.
 */
export function copiedLines(adapter: NativeEditorGraphAdapter, lines: readonly { id: string; words: TextSpan[] | null }[], cut = false): CopiedLines | null {
  const chosen = new Map(lines.map((line) => [line.id, line.words]));
  const copied = editorBlockClipboard(adapter, [...chosen.keys()], cut, false, chosen);
  if (!copied) return null;
  const { markdown, html, carried } = copied;
  return { markdown, html, ...(carried ? { blocks: (text, title) => carried(text, title === undefined ? []
    : [{ type: "heading_1", content: { rich: title ? [{ text: title }] : [] } as Block["content"], plainText: title }]) } : {}) };
}

/** Copies blocks; "refused" where they are more, or nested deeper, than one copy takes (editorClipboardPolicy.ts), the clipboard as it was. */
export async function copyEditorBlocks(adapter: NativeEditorGraphAdapter, blockIds: readonly string[], cut = false): Promise<boolean | "refused"> {
  const value = editorBlockClipboard(adapter, blockIds, cut);
  return value ? copyTextWithBlocks(value.markdown, value.data, value.html, CLIPBOARD_BOUNDS) : "refused";
}

// Lines whose words, copied whole, carry the line itself.
const WHOLE_LINE_TYPES = new Set<string>(["paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "bulleted_list_item",
  "numbered_list_item", "to_do", "quote", "toggle", "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4"]);

/**
 * The line whose words a text selection takes all of, when ⌘A chose them, as
 * the copy then carries the line: pasted, it becomes a line of its own
 * after the one the caret is in, while part of a line goes into it ("날짜
 * 〈date〉 끝" by ⌘A, ⌘C, then ⌘V at another line's end). All of a line's
 * words dragged over copy as words, which the caller sees to (lineChosenByKey). Only a line
 * holding no blocks, outside a table's cells; null otherwise.
 */
export function wholeLineCopied(root: HTMLElement | null, adapter: NativeEditorGraphAdapter): string | null {
  const selection = document.getSelection();
  if (!root || !selection || selection.isCollapsed || selection.rangeCount !== 1) return null;
  const range = selection.getRangeAt(0);
  const start = range.startContainer instanceof Element ? range.startContainer : range.startContainer.parentElement;
  const field = start?.closest<HTMLElement>("[data-rt-editable]");
  if (!field || !root.contains(field) || field.closest("[data-native-table-cell]") || !field.contains(range.endContainer)) return null;
  const id = field.closest<HTMLElement>("[data-block-id]")?.dataset.blockId;
  const block = id ? adapter.graph.blocks.find((candidate) => candidate.id === id) : undefined;
  if (!id || !block || !WHOLE_LINE_TYPES.has(block.type) || editorBlockChildren(adapter.graph, id).length > 0) return null;
  // No words before the selection or after it in the line.
  const before = document.createRange(), after = document.createRange();
  before.setStart(field, 0);
  before.setEnd(range.startContainer, range.startOffset);
  after.setStart(range.endContainer, range.endOffset);
  after.setEnd(field, field.childNodes.length);
  const words = (part: Range) => part.toString().replace(/[\u200b\ufeff]/g, "");
  return words(before) || words(after) ? null : id;
}

export function writeEditorBlockClipboard(target: DataTransfer, adapter: NativeEditorGraphAdapter, blockIds: readonly string[], cut = false, line = false) {
  const value = editorBlockClipboard(adapter, blockIds, cut, line);
  return value ? writeTextWithBlocks(target, value.markdown, value.data, value.html, CLIPBOARD_BOUNDS) : false;
}

/** Whether a paste brings copied databases and nothing else, which no line of text can take. */
export function holdsOnlyCopiedDatabases(data: DataTransfer) {
  try {
    const pasted = parseInternalPastedBlocks(data, PASTE_BOUNDS);
    return pasted.length > 0 && pasted.every((block) => copiedDatabase(block) !== null);
  } catch {
    return false;
  }
}

/** What a paste onto selected blocks brings: blocks — `copied` ones, this page's or Notion's, not text or another app's HTML read as blocks —, or a lone link. */
export type SelectionPaste = { blocks: PastedBlock[]; copied: boolean } | { url: string };

/**
 * Reads a paste onto selected blocks as Leafen blocks, then HTML its text
 * would lose something of (pastedHtmlChoice.ts), then Markdown text; a lone
 * link stays a link.
 */
export function readSelectionPaste(data: DataTransfer): SelectionPaste | null {
  // A synced block's "copy" pastes a synced copy of its original here too, as at a caret (nativeTiptapProductKeys); read
  // as its HTML it was a link line named for the block (pasted onto a chosen block, or with no caret).
  const synced = pastedSyncedBlock(data);
  if (synced) return { blocks: [{ type: "synced_block", content: { syncedBlockId: synced.blockId, syncedPageId: synced.pageId } }], copied: true };
  try {
    const internal = parseInternalPastedBlocks(data, PASTE_BOUNDS);
    const html = internal.length === 0 && !pastesTextOverHtml(data) ? data.getData("text/html") : "";
    const htmlBlocks = html ? parsePastedHtml(html, PASTE_BOUNDS, undefined, notionCopy(data)) : [];
    const text = data.getData("text/plain");
    if (internal.length === 0 && htmlBlocks.length === 0) {
      if (!text.trim()) return null;
      // A lone bare name is a link by its top-level domain, as in a paste's words (bareNameLinks).
      const lone = text.trim();
      const url = lone.includes("\n") || (writtenBare(lone) && !bareNameLinks(lone, "pasted")) ? "" : normalizePastedLink(text);
      if (url) return { url };
    }
    // One line is read as a line (pastedLine.ts), several as Markdown, as the body's paste reads them.
    const blocks = internal.length > 0 ? internal : htmlBlocks.length > 0 ? htmlBlocks
      : text.trimEnd().includes("\n") ? parsePastedMarkdown(text, PASTE_BOUNDS, { softLineBreaks: true })
        : pastedLineBlocks(text, PASTE_BOUNDS);
    return blocks.length > 0 ? { blocks, copied: internal.length > 0 || (htmlBlocks.length > 0 && notionCopy(data) !== false) } : null;
  } catch {
    return null;
  }
}

/**
 * Puts a typed line in place of selected blocks: it goes where the first
 * selected block was and the selected blocks go away, as one change. Returns
 * the last block put in, or null when nothing changed.
 */
export function replaceSelectedBlocks(adapter: NativeEditorGraphAdapter, selection: ReadonlySet<string>, pasted: readonly PastedBlock[]) {
  const document = adapter.collaborationDocument;
  const roots = selectedRootsInOrder(adapter.graph, selection);
  if (!document || roots.length === 0 || pasted.length === 0) return null;
  const plan = planPastedBlocks(adapter.graph, roots[0]!.id, pastedHere(pasted, adapter));
  const removed = removeEditorBlocks(plan.graph, roots.map((root) => root.id));
  const tidied = tidyColumns(removed.graph, roots.flatMap((root) => root.parentId ? [root.parentId] : []));
  const operations = [...plan.operations, ...removed.operations, ...tidied.operations];
  if (!adapter.changeLayout(() => ({ graph: tidied.graph, operations }))) return null;
  setBlockRichTexts(document, plan.texts);
  return plan.ids.at(-1) ?? null;
}
