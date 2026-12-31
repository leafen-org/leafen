import { DOMSerializer, type Schema } from "@tiptap/pm/model";
import { clipboardHtmlFragment } from "@/lib/clipboardHtml";
import { MENTION_SERVER_ATTRIBUTE, isServerMention, otherClipboardServer } from "@/lib/clipboardServer";
import type { TextSpan } from "@/lib/types";
import { EDITOR_PASTE_BOUNDS } from "./editorClipboardPolicy";
import { nativeRichTextToFragment } from "./nativeTiptapInline";
import { htmlToSpans } from "./richtextHtmlRead";

const MARKED = "[data-mention], [data-equation]";
// Leafen's own copy: of blocks, or one naming the server its mentions are on
// (a simple table's cells, a database's rows, the app's words copied in the browser).
const COPY = `[data-leafen-copy], [${MENTION_SERVER_ATTRIBUTE}]`;

/** The mentions and equations a Leafen copy names in its HTML. */
const copiedMarks = (root: ParentNode) => [...root.querySelectorAll<HTMLElement>(MARKED)].filter((marked) => marked.closest(COPY) !== null);

/** Whether pasted HTML is a Leafen copy with a mention or an equation in it, which its text only names. */
export function holdsCopiedMentions(root: ParentNode) {
  return copiedMarks(root).length > 0;
}

/**
 * The mentions and equations of a Leafen copy (mentionMarks names them in the
 * HTML it gives), made what a field of words holds: a comment, a database's
 * text and a title keep them as the page's body keeps the blocks'. As words
 * they named a page to one who may not see it. What the copy names on another
 * server, or on one it doesn't say, stays the words and links it came as.
 */
export function readCopiedMentions(root: ParentNode, schema: Schema) {
  let serializer: DOMSerializer | null = null;
  for (const marked of copiedMarks(root)) {
    const server = marked.closest(`[${MENTION_SERVER_ATTRIBUTE}]`)?.getAttribute(MENTION_SERVER_ATTRIBUTE) ?? null;
    const here = server !== null && otherClipboardServer(server) === null;
    if (!here && isServerMention(marked.dataset.mention)) continue;
    const alone = document.createElement("span");
    alone.append(marked.cloneNode(true));
    const [span, more] = htmlToSpans(alone, EDITOR_PASTE_BOUNDS.richtext);
    if (more || !span?.mention && !span?.equation) continue;
    const { color: _color, background: _background, ...kept }: TextSpan = span;
    serializer ??= DOMSerializer.fromSchema(schema);
    marked.replaceWith(serializer.serializeFragment(nativeRichTextToFragment([kept], schema)));
  }
}

/** Pasted HTML as an engine parses it (clipboardHtmlForEngine), a Leafen copy's with its mentions; none past the bound. */
export function fieldPastedHtml(html: string, maxCharacters: number, schema: Schema) {
  try {
    const container = document.createElement("div");
    container.append(clipboardHtmlFragment(html, maxCharacters));
    readCopiedMentions(container, schema);
    return container.innerHTML;
  } catch (error) {
    if (error instanceof RangeError) return "";
    throw error;
  }
}
