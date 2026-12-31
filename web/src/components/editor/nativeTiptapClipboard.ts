import { Extension, selectionToInsertionEnd } from "@tiptap/core";
import { Fragment, Slice, type Node, type Schema } from "@tiptap/pm/model";
import { Plugin, Selection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import type { GraphBlockType } from "@/contentGraph";
import { sanitizeTextSpans } from "@/lib/textOperations";
import type { TextSpan } from "@/lib/types";
import { composedWords } from "@/lib/composedPastes";
import { tableClipboardWords } from "@/components/database/tableClipboardModel";
import { LEAFEN_WORDS_MIME, readTextWithMime } from "@/lib/clipboard";
import { EDITOR_CLIPBOARD_BOUNDS, EDITOR_PASTE_BOUNDS } from "./editorClipboardPolicy";
import { parseInlineMarkdown, parseInternalPastedBlocks, parsePastedHtml, parsePastedMarkdown, type PastedBlock } from "./markdownPaste";
import { nativeTiptapBody } from "./nativeTiptapBody";
import { blocksWithOwnIdsMeta, nativeTiptapInstance, newNativeTiptapAttrs } from "./nativeTiptapIdentity";
import { admitNativeTiptapClipboard, admitNativeTiptapSlice } from "./nativeTiptapPasteBudget";
import { fragmentToNativeRichText, nativeRichTextToFragment } from "./nativeTiptapInline";
import { singleLineCaptionSpans } from "./blockCaptionModel";
import { graphWireBounds } from "@/contentGraphWire.generated";
import { PASTE_CHARACTERS, firstSpanCharacters, fitsField, spansTaken } from "@/lib/pasteBound";
import { dispatchPastedBlocksMenu, dispatchPastedUrlMenu, pastedAddress } from "./textBlockClipboardModel";
import { internalPasteSource } from "./internalBlockPaste";
import { pastesServerBlocks } from "./serverPastedBlocks";
import type { ServerPastePlace } from "./nativeTiptapServerPaste";
import { readPastedLine } from "./pastedLine";
import { typedRuleAfter } from "./nativeTiptapInputRules";
import { fieldPastedHtml } from "./copiedMentions";
import { notionCopy, pastesTextOverHtml } from "./pastedHtmlChoice";
import { LINE_KINDS, pastedLineSpans } from "./pastedHtmlLine";
import { pastedHere, type PastePage } from "./cutBlocksBack";
import { queueBroughtFile } from "./pastedFileCopies";
import { admitPasteLines } from "./pasteSizeLimit";
import { givesItsPlace } from "./leafBlockLines";
import { blockKindTurns } from "./blockTurnRule";

function inlineFieldSlice(slice: Slice, schema: Schema, caption: boolean) {
  const parts: Fragment[] = [];
  let inlineRun: Node[] = [];
  const flush = () => { if (inlineRun.length) { parts.push(Fragment.fromArray(inlineRun)); inlineRun = []; } };
  const visit = (node: Node) => {
    if (node.isTextblock) { flush(); parts.push(node.content); }
    else if (node.isInline) inlineRun.push(node);
    else node.forEach(visit);
  };
  slice.content.forEach(visit);
  flush();
  let content = Fragment.empty;
  parts.forEach((part, index) => {
    if (index) content = content.append(Fragment.from(schema.nodes.hardBreak.create()));
    content = content.append(part);
  });
  // A caption takes a paste's first 100,000 characters (PASTE_CHARACTERS).
  if (caption) content = nativeRichTextToFragment(firstSpanCharacters(singleLineCaptionSpans(fragmentToNativeRichText(content)), PASTE_CHARACTERS), schema);
  return new Slice(content, 0, 0);
}

/**
 * Whether the caption the selection is in holds `slice` beside its other
 * words: a caption is a rich text of graphWireBounds.textCharacters, in the
 * spans one takes (spansTaken), as the server bounds it; a paste it can't
 * hold is refused.
 */
function captionTakes(state: EditorState, slice: Slice) {
  const { $from, $to } = state.selection, caption = $from.parent, start = $from.start();
  if (caption.type.name !== "nativeCaption") return true;
  const end = $to.parent === caption ? $to.pos - start : $from.pos - start;
  const around = caption.textBetween(0, $from.pos - start, "", "\ufffc") + caption.textBetween(end, caption.content.size, "", "\ufffc");
  return fitsField(around, slice.content.textBetween(0, slice.content.size, "", "\ufffc"), graphWireBounds.textCharacters)
    && spansTaken(fragmentToNativeRichText(caption.content.cut(0, $from.pos - start).append(slice.content).append(caption.content.cut(end))),
      () => fragmentToNativeRichText(caption.content));
}

/**
 * The paste rules the body's editor runs (its enablePasteRules). A paste's
 * Markdown is read once, by this paste's own reader: a line's marks by
 * pastedLine.ts, several lines' by markdownPaste.ts.
 * Tiptap's bold, italic, strike and code rules read again what that reader
 * left as words, by patterns of their own, and took the characters they
 * matched: "*「重要」**を読む", "a * b * c", "x ~~ d ~~ y" and "a **(b)**c"
 * pasted came in with marks and fewer stars or tildes (a drop of words ran
 * the same rules), where they stay as written now. The link rule stays: it
 * links a mail address among pasted words ("write foo@example.com now").
 */
export const NATIVE_PASTE_RULES = ["link"];

/**
 * What this paste read itself goes in as this, not as "paste": the link
 * paste rule then reads only what ProseMirror pastes as it is, never what
 * the reader has read.
 */
const READ_PASTE = "paste-read";

function pastedNode(schema: Schema, pasted: PastedBlock, instance = ""): Node {
  const kind = pasted.type === "child_page" || pasted.type === "child_database" ? "link_to_page" : pasted.type;
  // A page's copy or cut it names is the server's to make (blockClipboard.ts); the line links to the page.
  const { rich, text, copiedPage: _copied, cutPage: _cut, cutItem: _item, ...props } = (pasted.content ?? {}) as Record<string, unknown>;
  const spans = sanitizeTextSpans(rich) ?? (typeof text === "string" ? [{ text }] : pasted.plainText ? [{ text: pasted.plainText }] : []);
  const body = nativeTiptapBody({ type: kind as GraphBlockType, content: props }, spans, schema);
  const children = (pasted.children ?? []).map(child => pastedNode(schema, child, instance));
  const attrs = newNativeTiptapAttrs(kind, props, instance, pasted.id);
  queueBroughtFile(String(attrs.sourceId || attrs.id), pasted);
  return schema.nodes.nativeBlock.create(attrs, children.length ? [...body, schema.nodes.nativeChildren.create(null, children)] : body);
}

/**
 * What a page's title hands its body (pageBodyStart.ts): the blocks at the very
 * start, above what is there — a body of one empty line keeps it under them,
 * ("paste one⏎paste two" pasted at the title's end over an empty first line
 * makes [the pasted block, the empty line]).
 */
export function pasteAtDocStart(state: EditorState, blocks: readonly PastedBlock[]) {
  const { schema } = state;
  const nodes = blocks.map(block => pastedNode(schema, block));
  admitNativeTiptapSlice(new Slice(Fragment.fromArray(nodes), 0, 0));
  const tr = state.tr.insert(0, nodes);
  return { tr: tr.setMeta("uiEvent", READ_PASTE), blockIds: nodes.map(node => String(node.attrs.sourceId || node.attrs.id)) };
}

/** Existing native import policy creates a PM slice; PM owns paste/selection. */
export const NativeTiptapClipboard = Extension.create<{ onRefused(error: RangeError): void; onBlocksPasted?(ids: readonly string[], copied: boolean): void;
  onDatabasesPasted?(blocks: readonly PastedBlock[], place: ServerPastePlace): void;
  /** The page pasted in, whose workspace files of blocks copied in another are brought to, and which its own cut blocks come back to (pastedHere). */
  page?(): PastePage; }>({
  name: "nativeClipboard",
  addOptions: () => ({ onRefused(error) { throw error; } }),
  addProseMirrorPlugins() {
    let refused = false, typed = false, ownWords = false, asText = false;
    const refuse = (error: RangeError) => { refused = true; this.options.onRefused(error); };
    return [new Plugin({
      // A plain line ProseMirror pasted ends as typing it would (typedRuleAfter).
      appendTransaction: (transactions, _before, state) => {
        if (!typed || !transactions.some(tr => tr.getMeta("uiEvent") === "paste")) return null;
        typed = false;
        return state.selection.empty ? typedRuleAfter(state.tr) : null;
      },
      props: {
      // Text or HTML dropped from another app is read composed, as a paste's is (composedWords).
      transformPastedText: text => composedWords(text),
      transformPastedHTML: html => fieldPastedHtml(composedWords(html), EDITOR_PASTE_BOUNDS.richtext.maxHtmlCharacters, this.editor.schema),
      handleDOMEvents: {
        // Text dropped from outside the page is taken as a paste is, one too large refused whole (pasteSizeLimit.ts);
        // what is dragged within the editor is the page's own already.
        drop: (view, event) => {
          if (view.dragging || !event.dataTransfer) return false;
          try { admitPasteLines(event.dataTransfer); }
          catch (error) {
            if (!(error instanceof RangeError)) throw error;
            event.preventDefault(); this.options.onRefused(error); return true;
          }
          return false;
        },
        paste: (view, event) => {
          refused = false; typed = false;
          if (!event.clipboardData) return false;
          try { admitNativeTiptapClipboard(event.clipboardData); }
          catch (error) {
            if (!(error instanceof RangeError)) throw error;
            event.preventDefault(); refuse(error); return true;
          }
          // Words copied over a page's lines paste back as the editor's own
          // HTML of them (nativeTiptapCopiedWords), not the lines' HTML other
          // apps take; in code, as their text.
          const code = !view.editable || view.state.selection.$from.parent.type.spec.code;
          const own = code ? "" : readTextWithMime(event.clipboardData, LEAFEN_WORDS_MIME, EDITOR_CLIPBOARD_BOUNDS);
          if (own) {
            event.preventDefault();
            ownWords = true;
            try { view.pasteHTML(own, event); } finally { ownWords = false; }
            return true;
          }
          // Outside HTML its text loses nothing of is read as that text
          // alone, every way a paste reads text (pastedHtmlChoice.ts).
          if (code || !pastesTextOverHtml(event.clipboardData)) return false;
          event.preventDefault();
          asText = true;
          try { view.pasteText(event.clipboardData.getData("text/plain"), event); } finally { asText = false; }
          return true;
        },
      },
      transformPasted: slice => {
        try { admitNativeTiptapSlice(slice); }
        catch (error) {
          if (!(error instanceof RangeError)) throw error;
          refuse(error); return Slice.empty;
        }
        const point = this.editor.state.selection.$from;
        if (point.parent.type.name === "nativeTableCell" || point.parent.type.name === "nativeCaption") {
          const field = inlineFieldSlice(slice, this.editor.schema, point.parent.type.name === "nativeCaption");
          if (captionTakes(this.editor.state, field)) return field;
          refuse(new RangeError("The caption can't hold the paste.")); return Slice.empty;
        }
        const instance = nativeTiptapInstance(point.depth > 1 ? point.node(point.depth - 1) : null);
        const clone = (node: Node): Node => {
          if (node.type.name === "nativeBlock") {
            const props = node.attrs.props;
            const reference = node.attrs.kind === "synced_block" && (props.syncedBlockId || props.sourceId);
            const content = reference ? Fragment.from(node.firstChild!) : Fragment.fromArray(Array.from({ length: node.childCount }, (_, i) => clone(node.child(i))));
            return node.type.create(newNativeTiptapAttrs(node.attrs.kind, props, instance), content, node.marks);
          }
          return node.isLeaf ? node : node.copy(Fragment.fromArray(Array.from({ length: node.childCount }, (_, i) => clone(node.child(i)))));
        };
        return new Slice(Fragment.fromArray(Array.from({ length: slice.content.childCount }, (_, i) => clone(slice.content.child(i)))), slice.openStart, slice.openEnd);
      },
      handlePaste: (view, event, slice) => {
        if (refused) { refused = false; return true; }
        // Words copied over a page's lines, pasted onto an empty line, are those lines (pasteOwnBlocksOntoEmptyLine).
        if (ownWords) return pasteOwnBlocksOntoEmptyLine(view, slice);
        if (!this.editor.isEditable || !event.clipboardData || view.state.selection.$from.parent.type.spec.code) return false;
        const data = event.clipboardData;
        const html = asText ? "" : data.getData("text/html"), text = data.getData("text/plain");
        // PM owns its exact native slice; transformPasted above gives copies
        // fresh native identities instead of retaining a synced occurrence ID.
        if (html.includes("data-native-")) return pasteOwnBlocksOntoEmptyLine(view, slice);
        try {
          const point = view.state.selection.$from;
          const container = point.depth > 1 ? point.node(point.depth - 1) : null;
          const instance = nativeTiptapInstance(container);
          const here = this.options.page?.();
          const copied = here ? pastedHere(parseInternalPastedBlocks(data, EDITOR_PASTE_BOUNDS), here)
            : parseInternalPastedBlocks(data, EDITOR_PASTE_BOUNDS);
          const address = pastedAddress(text), url = address?.href ?? null;
          // A page's link its keys copied here goes in as the page's mention where the caret is, the caret after
          // it; over chosen words it links them, as any link does.
          const mention = url ? pageLinkMention(copied) : null;
          if (mention && view.state.selection.empty && point.parent.inlineContent) {
            const slice = new Slice(nativeRichTextToFragment(mention, view.state.schema), 0, 0);
            if (!captionTakes(view.state, slice)) { refuse(new RangeError("The caption can't hold the paste.")); return true; }
            view.dispatch(view.state.tr.replaceSelection(slice).setMeta("uiEvent", READ_PASTE).scrollIntoView());
            return true;
          }
          const internal = mention ? [] : copied;
          // One line of outside text is read as a pasted line (pastedLine.ts).
          const field = point.parent.type.name === "nativeTableCell" || point.parent.type.name === "nativeCaption";
          // A database's copied cells go in as their words with the mentions among them.
          const cells = !internal.length && !html ? tableClipboardWords(data) : null;
          const read = !internal.length && !html && !text.trimEnd().includes("\n") && point.parent.inlineContent
            ? cells ? { kind: "spans", spans: cells } as const : readPastedLine(text, EDITOR_PASTE_BOUNDS, !field) : null;
          // A link alone — a bare address, or a Markdown link named by its
          // words; at the caret, words around it, a space even, make it a
          // link among words with no menu.
          const spaced = !html && view.state.selection.empty && /^\s|\s$/u.test(text.replace(/[\r\n]+$/u, ""));
          const link = !internal.length && address && !spaced ? { text: address.words, href: address.href, url: address.href } : read?.kind === "link" ? read : null;
          // It goes in at the caret in a line of text or a table's cell, at
          // its start, its end or between words, as a link whose "붙여넣기
          // 형식" menu opens (PastedLinkMenu); not in a caption or code, a
          // Markdown link's alike.
          const line = point.parent.type.name === "nativeText" ? container
            : point.parent.type.name === "nativeTableCell" && point.depth > 2 ? point.node(point.depth - 2) : null;
          if (link && view.state.selection.empty && line?.type.name === "nativeBlock") {
            const at = view.state.selection.from;
            const tr = view.state.tr.replaceSelection(new Slice(nativeRichTextToFragment([{ text: link.text, link: link.href }], view.state.schema), 0, 0));
            const request = link.url ? { blockId: line.attrs.sourceId || line.attrs.id, url: link.url, text: link.text,
              from: tr.mapping.map(at, -1), to: tr.mapping.map(at, 1) } : null;
            view.dispatch(tr.setMeta("uiEvent", READ_PASTE).scrollIntoView());
            if (request) queueMicrotask(() => { if (!this.editor.isDestroyed) dispatchPastedUrlMenu(request); });
            return true;
          }
          // In a caption it is a link there, with no menu.
          if (link && view.state.selection.empty && point.parent.type.name === "nativeCaption") {
            const slice = new Slice(nativeRichTextToFragment([{ text: link.text, link: link.href }], view.state.schema), 0, 0);
            if (!captionTakes(view.state, slice)) { refuse(new RangeError("The caption can't hold the paste.")); return true; }
            view.dispatch(view.state.tr.replaceSelection(slice).setMeta("uiEvent", READ_PASTE).scrollIntoView());
            return true;
          }
          // A link pasted over chosen words links them, the caret after them, a Markdown link's too: a letter
          // typed next goes in right after the linked word.
          if (link && !view.state.selection.empty && point.sameParent(view.state.selection.$to) && point.parent.inlineContent) {
            const { from, to } = view.state.selection;
            const tr = view.state.tr.addMark(from, to, view.state.schema.marks.link.create({ href: link.href }));
            view.dispatch(tr.setSelection(TextSelection.create(tr.doc, to)).setMeta("uiEvent", READ_PASTE));
            return true;
          }
          // Words with Markdown go in where the caret is, their marks read (a
          // link too, over words of more than one line); plain words go in as
          // ProseMirror pastes them.
          if (read?.kind === "words") { typed = true; return false; }
          const spans = read?.kind === "spans" ? read.spans : read?.kind === "link" ? [{ text: read.text, link: read.href }] : null;
          if (spans) {
            const words = new Slice(nativeRichTextToFragment(spans, view.state.schema), 0, 0);
            const slice = field ? inlineFieldSlice(words, view.state.schema, point.parent.type.name === "nativeCaption") : words;
            if (!captionTakes(view.state, slice)) { refuse(new RangeError("The caption can't hold the paste.")); return true; }
            view.dispatch(view.state.tr.replaceSelection(slice).setMeta("uiEvent", READ_PASTE).scrollIntoView());
            return true;
          }
          // "---" anywhere but an empty line is words that end as typing them would.
          if (read?.kind === "divider") { if (pasteDivider(view, read.rest, instance)) return true; typed = true; return false; }
          if (field) {
            // Several lines of outside text in a cell or a caption have their
            // Markdown read as a line's is, one line break between them ("x
            // **a** y⏎z *b*" bold and italic in one cell); the link rule links
            // its addresses there (a mail address and "example.com", the same
            // paste).
            if (!internal.length && !html && text.trim()) {
              const spans = cells ?? parseInlineMarkdown(text.replace(/\r\n?/gu, "\n").replace(/\n+$/u, ""), EDITOR_PASTE_BOUNDS);
              const slice = inlineFieldSlice(new Slice(nativeRichTextToFragment(spans, view.state.schema), 0, 0), view.state.schema,
                point.parent.type.name === "nativeCaption");
              if (!captionTakes(view.state, slice)) { refuse(new RangeError("The caption can't hold the paste.")); return true; }
              view.dispatch(view.state.tr.replaceSelection(slice).setMeta("uiEvent", "paste").scrollIntoView());
              return true;
            }
            if (!internal.length) return false;
            const slice = new Slice(Fragment.fromArray(internal.map(block => pastedNode(view.state.schema, block, instance))), 0, 0);
            const words = inlineFieldSlice(slice, view.state.schema, point.parent.type.name === "nativeCaption");
            // A page's line has no words of its own: it goes in as its HTML names it, a mention.
            if (!words.size) return false;
            if (!captionTakes(view.state, words)) { refuse(new RangeError("The caption can't hold the paste.")); return true; }
            view.dispatch(view.state.tr.replaceSelection(words).setMeta("uiEvent", READ_PASTE).scrollIntoView());
            return true;
          }
          // Several lines read as Markdown, a plain line going on the block
          // before it.
          if (!internal.length && !html && !read && !text.trimEnd().includes("\n")) return false;
          // Chosen words stay and the copy goes after their last line (chosenEnd); a body with no line yet takes it.
          if (pastesServerBlocks(internal) && this.options.onDatabasesPasted) {
            const line = chosenEnd(view.state.selection).block, after = line?.type.name === "nativeBlock" ? line : container;
            const own = after?.type.name === "nativeBlock" ? after : null;
            this.options.onDatabasesPasted(internal, { afterId: own ? String(own.attrs.sourceId || own.attrs.id) : null,
              emptyLine: !!own && view.state.selection.empty && givesItsPlace(container), source: internalPasteSource(data, EDITOR_PASTE_BOUNDS) });
            return true;
          }
          const blocks = internal.length ? internal : html ? parsePastedHtml(html, EDITOR_PASTE_BOUNDS, text, notionCopy(data))
            : read?.kind === "blocks" ? read.blocks : cells ? [{ type: "paragraph" as const, content: { rich: cells } }] : parsePastedMarkdown(text, EDITOR_PASTE_BOUNDS, { softLineBreaks: true });
          if (!blocks.length) return false;
          // Outside HTML whose text is one line goes in the line (pastedLineSpans);
          // with more lines, its blocks go after it, one paragraph too
          // ('<p><b>가줄</b> 나줄</p>' with '가줄↵나줄').
          const inLine = !internal.length && html && !text.trimEnd().includes("\n");
          if (inLine && blocks[0].type !== "table" && (blocks.length > 1 || blocks[0].children?.length
            || LINE_KINDS.has(blocks[0].type) && text.trim())) {
            view.dispatch(view.state.tr.replaceSelection(new Slice(nativeRichTextToFragment(pastedLineSpans(blocks), view.state.schema), 0, 0))
              .setMeta("uiEvent", READ_PASTE).scrollIntoView());
            return true;
          }
          if (inLine && blocks.length === 1 && blocks[0].type === "paragraph" && !blocks[0].children?.length) {
            const node = pastedNode(view.state.schema, blocks[0], instance);
            view.dispatch(view.state.tr.replaceSelection(new Slice(node.firstChild!.content, 0, 0))
              .setMeta("uiEvent", READ_PASTE).scrollIntoView());
          } else {
            const nodes = blocks.map(block => pastedNode(view.state.schema, block, instance));
            const { selection } = view.state;
            const point = selection.$from;
            const container = point.depth > 1 ? point.node(point.depth - 1) : null;
            const emptyLine = selection.empty && givesItsPlace(container);
            // Chosen words stay, in one line or over several, and the blocks
            // go after where the choice ends (chosenEnd), chosen (outside
            // lines, Markdown, an equation alone and its own blocks over '둘째
            // 글' 1 → '끝 글' 1 or within '둘째 글'); words copied over lines go
            // in as words do. Undo brings the words back chosen as they were,
            // after outside text too.
            const chosenStay = !selection.empty && selection instanceof TextSelection;
            const tr = view.state.tr;
            if (selection.empty && !emptyLine || chosenStay) {
              // After the line, which stays whole wherever the caret is in it;
              // a body with no line
              // yet (a page just made) takes them where the caret stands
              // (2026-11-10: they threw and nothing was saved).
              const { at, block } = chosenEnd(selection), fragment = Fragment.fromArray(nodes);
              // Each new block has its own id and no line is split (blocksWithOwnIdsMeta).
              tr.insert(at, fragment).setMeta(blocksWithOwnIdsMeta, true);
              if (!block) tr.setSelection(Selection.near(tr.doc.resolve(at + fragment.size), -1));
            } else {
              if (emptyLine) takeEmptyLine(tr.setMeta(blocksWithOwnIdsMeta, true), nodes, !!blocks[0].id);
              else {
                const startLen = tr.steps.length;
                tr.replaceSelection(new Slice(Fragment.fromArray(nodes), 0, 0));
                selectionToInsertionEnd(tr, startLen, -1);
              }
            }
            // Copied blocks left chosen show themselves (choosePasted), not the caret's line.
            const copied = internal.length > 0 || (!!html && notionCopy(data) !== false), chosen = selection.empty || chosenStay;
            view.dispatch(copied && chosen ? tr.setMeta("uiEvent", READ_PASTE) : tr.setMeta("uiEvent", READ_PASTE).scrollIntoView());
            if (chosen) this.options.onBlocksPasted?.(nodes.map(node => String(node.attrs.sourceId || node.attrs.id)), copied);
            // Blocks from another page offer to sync with or link to where they came from (PastedBlocksMenu).
            const source = internal.length ? internalPasteSource(data, EDITOR_PASTE_BOUNDS) : null;
            if (source) dispatchPastedBlocksMenu({ blockIds: nodes.map(node => String(node.attrs.sourceId || node.attrs.id)), source });
          }
          return true;
        } catch (error) {
          // The caller reports refusal; no inadmissible rich payload falls
          // through into an unbounded HTML/Markdown parser.
          if (error instanceof RangeError) { this.options.onRefused(error); return true; }
          throw error;
        }
      },
      handleDrop: () => { const blocked = refused; refused = false; return blocked; },
    } })];
  },
});

/**
 * Blocks pasted onto an empty line take its place (givesItsPlace), the first
 * keeping its own kind, with the line's identity: put in at
 * the caret, the first one's words were joined into the line and took its
 * kind (a heading, a list item, a to-do or a quote pasted first came back a
 * plain paragraph). One of a kind that turns into no other (a linked view, a
 * file, a synced block) keeps its own identity, the line going: its Undo
 * turned a block that holds a database into a line, which the server
 * refuses, and the paste stayed. So does one cut from this page, which comes
 * back as the block it was (`returns`, cutBlocksBack.ts). The caret goes to
 * the end of the last.
 */
function takeEmptyLine(tr: Transaction, nodes: Node[], returns = false) {
  const point = tr.selection.$from, container = point.node(point.depth - 1), first = nodes[0];
  const blocks = !returns && blockKindTurns(first.attrs.kind as GraphBlockType)
    ? [first.type.create({ ...first.attrs, id: container.attrs.id, sourceId: container.attrs.sourceId }, first.content), ...nodes.slice(1)] : [...nodes];
  const from = point.before(point.depth - 1), fragment = Fragment.fromArray(blocks);
  tr.replaceWith(from, point.after(point.depth - 1), fragment);
  tr.setSelection(Selection.near(tr.doc.resolve(from + fragment.size), -1));
  nodes.splice(0, nodes.length, ...blocks);
}

/**
 * This editor's own copy of several blocks (its slice, given fresh
 * identities by transformPasted) pasted onto an empty line takes the line's
 * place as blocks from elsewhere do (takeEmptyLine), or goes after one that
 * holds blocks; words copied within one block, and a paste anywhere else, go
 * as the editor pastes its own.
 */
function pasteOwnBlocksOntoEmptyLine(view: EditorView, slice: Slice): boolean {
  const { selection } = view.state, point = selection.$from;
  const container = point.depth > 1 ? point.node(point.depth - 1) : null;
  // Lines copied from under another come in it, without its own words.
  let lines = slice.content;
  while (lines.childCount === 1 && lines.firstChild!.firstChild?.type.name === "nativeChildren") lines = lines.firstChild!.firstChild.content;
  const blocks = Array.from({ length: lines.childCount }, (_, index) => lines.child(index));
  if (!selection.empty || container?.type.name !== "nativeBlock" || container.attrs.kind !== "paragraph" || point.parent.content.size
    || blocks.length < 2 || blocks.some(block => block.type.name !== "nativeBlock")) return false;
  const tr = view.state.tr;
  if (givesItsPlace(container)) takeEmptyLine(tr, blocks);
  else {
    const at = point.after(point.depth - 1), fragment = Fragment.fromArray(blocks);
    tr.insert(at, fragment).setMeta(blocksWithOwnIdsMeta, true);
    tr.setSelection(Selection.near(tr.doc.resolve(at + fragment.size), -1));
  }
  view.dispatch(tr.scrollIntoView().setMeta("paste", true).setMeta("uiEvent", "paste"));
  return true;
}

/**
 * The block a paste of blocks goes after: the caret's line, or of the blocks
 * holding both ends of a choice, the one holding its end ('둘째 글' 1 → its
 * indented '끝 글' 1, or '앞 글' 1 → that '끝 글' 1, go after '둘째 글' and
 * its children; that '끝 글' 1 → '다음 글' 1 after '다음 글'). With no line
 * yet, where the caret stands.
 */
function chosenEnd(selection: Selection): { at: number; block: Node | null } {
  const { $from, $to } = selection;
  let depth = $from.sharedDepth($to.pos);
  while (depth > 0 && $to.node(depth).type.name !== "nativeChildren") depth--;
  return depth < $to.depth ? { at: $to.after(depth + 1), block: $to.node(depth + 1) } : { at: $to.pos, block: null };
}

/**
 * "---" pasted on an empty line makes it a divider, a line after it taking
 * the caret, as typing it does; further dashes go on that line ("----":
 * "-"). Anywhere else
 * it goes in as words, ending as typing them would ("-—").
 */
function pasteDivider(view: EditorView, rest: string, instance: string) {
  const { selection, schema } = view.state, point = selection.$from;
  const container = point.depth > 1 ? point.node(point.depth - 1) : null;
  if (!selection.empty || !container || !givesItsPlace(container)) return false;
  const divider = pastedNode(schema, { type: "divider", content: {} }, instance);
  const next = pastedNode(schema, { type: "paragraph", content: { rich: rest ? [{ text: rest }] : [] } }, instance);
  const from = point.before(point.depth - 1);
  const tr = view.state.tr.replaceWith(from, point.after(point.depth - 1), [
    divider.type.create({ ...divider.attrs, id: container.attrs.id, sourceId: container.attrs.sourceId }, divider.content), next]);
  // The caret ends the line after it, inside its block and its text.
  tr.setSelection(TextSelection.create(tr.doc, from + divider.nodeSize + next.nodeSize - 2));
  view.dispatch(tr.setMeta("uiEvent", READ_PASTE).scrollIntoView());
  return true;
}

/** The mention a page's link copied by its keys holds (copyPageLinkAsMention): one line of nothing but a page's, or a database's, mention. */
export function pageLinkMention(blocks: readonly PastedBlock[]): TextSpan[] | null {
  if (blocks.length !== 1) return null;
  const [{ type, content, children }] = blocks, rich = content?.rich as TextSpan[] | undefined;
  if (type !== "paragraph" || children?.length || !Array.isArray(rich) || rich.length !== 1) return null;
  const [{ mention, pageId, databaseId }] = rich;
  return mention === "page" && pageId || mention === "database" && databaseId ? rich : null;
}
