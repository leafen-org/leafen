import type { Fragment } from "@tiptap/pm/model";
import type { TextSpan } from "@/lib/types";
import { fragmentToNativeRichText } from "./nativeTiptapInline";

/**
 * The run a block spaces with: blocks of one run next to each other stand 1px
 * apart instead of 6, so a list or a set of page links reads as one, and a
 * run block's own first and last children of a run carry its run on
 * (EditorBlocks.module.css, `data-run`).
 * - "list": bulleted, numbered, to-do and toggle items, of any of the kinds;
 * - "page": page blocks, links to pages, full-page databases, and a line that
 *   is only a link (linkOnlyLine) — such a line between two page blocks runs
 *   on with them;
 * - "button": buttons.
 */
export type BlockRun = "list" | "page" | "button";

const LIST_RUN = new Set<string>(["bulleted_list_item", "numbered_list_item", "to_do", "toggle"]);
const PAGE_RUN = new Set<string>(["child_page", "link_to_page", "child_database"]);

/** A space as a line's words count it: any Unicode separator. */
const SEPARATOR = /\p{Z}/u;

/**
 * Whether a line's words are only a link: one mention, or a mention and one
 * run of words after it that holds a space somewhere; or words all linked to
 * one address, with nothing but spaces between them ("@page", "@page and
 * more", a linked word — not "words then @page", not a link inside words,
 * not an equation).
 */
export function linkOnlyLine(spans: readonly TextSpan[]) {
  const [first, second, ...rest] = spans;
  if (first?.mention && !rest.length && (!second || SEPARATOR.test(second.text))) return true;
  let address = "";
  for (const span of spans) {
    if ([...span.text].every(character => SEPARATOR.test(character))) continue;
    if (!span.link || (address && span.link !== address)) return false;
    address = span.link;
  }
  return address !== "";
}

/**
 * A block's run by its kind, a line's by the words it holds (read only for a
 * line). A sub-page its reader may not open isn't drawn (the server marks it
 * pageLinkUnavailable) and runs with nothing: the page blocks beside it stand
 * on their own, the hidden block ending the run (a page block beside it, or
 * two on either side of it, each stands 40 high, not 35).
 */
export function blockRunOf(type: string, spans: () => readonly TextSpan[] | null, content?: Readonly<Record<string, unknown>> | null): BlockRun | undefined {
  if (type === "child_page" && content?.pageLinkUnavailable === true) return undefined;
  if (LIST_RUN.has(type)) return "list";
  if (PAGE_RUN.has(type)) return "page";
  if (type === "button") return "button";
  if (type !== "paragraph") return undefined;
  const words = spans();
  return words?.length && linkOnlyLine(words) ? "page" : undefined;
}

/** A block's run, a line's read from the words it holds now. */
export function blockRun(type: string, words: Fragment | null, content?: Readonly<Record<string, unknown>> | null): BlockRun | undefined {
  return blockRunOf(type, () => {
    if (!words?.size) return null;
    try {
      return fragmentToNativeRichText(words);
    } catch {
      return null;
    }
  }, content);
}
