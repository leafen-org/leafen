import { Extension, getTextBetween, getTextSerializersFromSchema } from "@tiptap/core";
import { Fragment, Slice, type Node, type Schema } from "@tiptap/pm/model";
import { Plugin, type EditorState } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { LEAFEN_BLOCKS_MIME, LEAFEN_WORDS_MIME, writeTextWithMime } from "@/lib/clipboard";
import { copiedBlockContent, copiedWords } from "@/lib/clipboardServer";
import { EDITOR_CLIPBOARD_BOUNDS } from "./editorClipboardPolicy";
import type { TextSpan } from "@/lib/types";
import { closedLinesChosen } from "./closedToggleLines";
import { copiedLinkWords } from "./addressWords";
import { fragmentToNativeRichText, nativeRichTextToFragment } from "./nativeTiptapInline";
import { nativeAtomShownText, nodeLink, shownWordsSerializer } from "./nativeTiptapSchema";
import { escapeHtml } from "./richtextHtmlEscaping";
import { removeTitleBodyChoice, titleBodyCopy, titleHeadingHtml } from "./titleBodyChoice";

// Words of a line, as a copy gives them around suggested edits (copiedWords);
// a line with no suggestion stays the very nodes it was.
function copiedInline(content: Fragment, schema: Schema, asBlocks: boolean, code: boolean): Fragment {
  try {
    const spans = fragmentToNativeRichText(content);
    if (!spans.some((span) => span.suggestion !== undefined || span.suggestionId !== undefined || span.suggestionBefore !== undefined)) return content;
    return nativeRichTextToFragment(copiedWords(spans, asBlocks), schema, code);
  } catch {
    return content;
  }
}

function copiedFragment(fragment: Fragment, schema: Schema, asBlocks: boolean, code = false): Fragment {
  if (fragment.firstChild?.isInline) return copiedInline(fragment, schema, asBlocks, code);
  const nodes: Node[] = [];
  fragment.forEach((node) => {
    if (node.isLeaf) { nodes.push(node); return; }
    const content = copiedFragment(node.content, schema, asBlocks, node.type.spec.code === true);
    // A block copied is no part of a suggestion: a suggested line, or a suggested break's (copiedBlockContent).
    const props = node.type.name === "nativeBlock" && node.attrs.props ? copiedBlockContent(node.attrs.props as object) : null;
    nodes.push(props && props !== node.attrs.props ? node.type.create({ ...node.attrs, props }, content, node.marks) : node.copy(content));
  });
  return Fragment.fromArray(nodes);
}

// Whether a copy's words run over more than one line of text.
function overLines(fragment: Fragment) {
  let lines = 0;
  fragment.descendants((node) => {
    if (node.isTextblock) lines += 1;
    return lines < 2 && !node.isTextblock;
  });
  return lines > 1;
}

/** A line words copied over lines run over: its block, and the words of it chosen when not all (null). */
export type CopiedLine = { id: string; words: TextSpan[] | null };

/** The words chosen, with the lines of a closed toggle chosen whole at their end: a cut takes those too. */
function chosenRange(state: EditorState, titled = false) {
  const { from, to } = state.selection;
  return { from, to: closedLinesChosen(state, titled)?.to ?? to };
}

function chosenSlice(state: EditorState) {
  const { from, to } = chosenRange(state);
  return to === state.selection.to ? state.selection.content() : state.doc.slice(from, to, true);
}

// The lines a choice of words runs over, each by its block: one whose words
// it runs through, a block holding where it starts left out; a table whole.
function chosenLines(state: EditorState, titled: boolean) {
  const { from, to } = chosenRange(state, titled);
  const lines: (CopiedLine & { table?: true })[] = [];
  state.doc.nodesBetween(from, to, (node, pos) => {
    if (node.type.name !== "nativeBlock") return !node.isTextblock;
    const id = String(node.attrs.sourceId || node.attrs.id);
    if (node.attrs.kind === "table") {
      lines.push({ id, words: null, table: true });
      return false;
    }
    const body = node.firstChild, start = pos + 1;
    if (!body || start + body.nodeSize <= from || start >= to) return true;
    const size = body.content.size, cutFrom = Math.max(0, from - start - 1), cutTo = Math.min(size, to - start - 1);
    lines.push({ id, words: body.isTextblock && (cutFrom > 0 || cutTo < size) ? fragmentToNativeRichText(body.content.cut(cutFrom, cutTo)) : null });
    return true;
  });
  return lines;
}

/**
 * What words copied over lines give other apps: the lines as text and as HTML.
 * `blocks`, with a sub-page or a database among them, gives a page here the
 * lines as Leafen blocks for the text the copy goes with, under the page's
 * `title` when that was chosen with them.
 */
export type CopiedLines = { markdown: string; html: string; blocks?(text: string, title?: string): string };

/**
 * Words copied or cut in the page's text — a range of them, not all of a
 * line's ⌘A chose (wholeLineCopied) — come with no suggestion on them and
 * suggested formatting as it was before: within a line, words suggested in
 * or away as words; over
 * lines, as the lines were before their suggestions (copiedWords), which
 * are no part of one. Text dragged within the page moves with its
 * suggestions.
 */
export const NativeTiptapCopiedWords = Extension.create<{ linesCopy(lines: readonly CopiedLine[], cut?: boolean): CopiedLines | null }>({
  name: "nativeCopiedWords",
  addOptions: () => ({ linesCopy: () => null }),
  addProseMirrorPlugins() {
    // Other apps take words over lines as a copy of the lines they run over
    // gives them (copiedLines); within a line or a table, its mentions as
    // their chips show them (nativeAtomShownText).
    const over = (state: EditorState, cut = false, titled = false) => {
      const many = overLines(chosenSlice(state).content), lines = chosenLines(state, titled);
      if (!lines.length || lines.length === 1 && (!many || lines[0].table)) return null;
      const copied = this.options.linesCopy(lines, cut);
      // One line's words with what is no line of text stay the editor's own, but for a sub-page or a database.
      return many || copied?.blocks ? copied : null;
    };
    const text = (state: EditorState) => {
      const lines = over(state);
      if (lines) return lines.markdown;
      const textSerializers = { ...getTextSerializersFromSchema(state.schema), nativeAtom: ({ node }: { node: Node }) => nativeAtomShownText(node.attrs),
        text: ({ node, pos, range }: { node: Node; pos: number; range: { from: number; to: number } }) =>
          copiedLinkWords(node.text!.slice(Math.max(range.from, pos) - pos, range.to - pos), nodeLink(node)) };
      return [...state.selection.ranges].sort((a, b) => a.$from.pos - b.$from.pos)
        .map(({ $from, $to }) => getTextBetween(state.doc, { from: $from.pos, to: $to.pos }, { textSerializers })).join("\n\n");
    };
    let copying = false;
    // Words over lines give other apps the lines' HTML, and
    // a page here the editor's own HTML of them (LEAFEN_WORDS_MIME), which
    // pastes them back as they were (nativeTiptapClipboard) — with a sub-page
    // or a database among them, the lines as blocks (CopiedLines.blocks), as
    // copying those blocks gives them. Words chosen on
    // from the page's title (titleBodyChoice) come with the title's part
    // first, as a first heading.
    const copy = (view: EditorView, event: Event) => {
      // Cut only where the words go: a reader's ⌘X copies.
      const cut = event.type === "cut" && view.editable;
      const data = (event as ClipboardEvent).clipboardData, titled = data ? titleBodyCopy(this.editor) : null;
      const lines = data ? over(view.state, cut, titled !== null) : null;
      if (data && (lines || titled)) {
        const markdown = lines?.markdown ?? text(view.state), html = lines?.html ?? `<p>${escapeHtml(markdown)}</p>`;
        const words = titled ? `# ${titled.words}\n\n${markdown}` : markdown;
        const blocks = lines?.blocks?.(words, titled?.words);
        let own = blocks ?? "";
        copying = blocks === undefined;
        try { if (copying) own = view.serializeForClipboard(titled?.slice ?? chosenSlice(view.state)).dom.innerHTML; } finally { copying = false; }
        if (writeTextWithMime(data, words, blocks === undefined ? LEAFEN_WORDS_MIME : LEAFEN_BLOCKS_MIME, own,
          titled ? titleHeadingHtml(html, titled.words) : html, EDITOR_CLIPBOARD_BOUNDS)) {
          event.preventDefault();
          if (cut && !(titled && removeTitleBodyChoice())) {
            view.dispatch(view.state.tr.deleteSelection().scrollIntoView().setMeta("uiEvent", "cut"));
          }
          return true;
        }
      }
      copying = true;
      queueMicrotask(() => { copying = false; });
      return false;
    };
    return [new Plugin({ props: {
      handleDOMEvents: { copy, cut: copy },
      clipboardTextSerializer: (_slice, view) => text(view.state),
      clipboardSerializer: shownWordsSerializer(this.editor.schema),
      transformCopied: (slice, view) => {
        if (!copying) return slice;
        copying = false;
        return new Slice(copiedFragment(slice.content, view.state.schema, overLines(slice.content)), slice.openStart, slice.openEnd);
      },
    } })];
  },
});
