import type { GraphBlock } from "@/contentGraph";
import { editorBlockChildren } from "./editorGraphModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { nativeEditorScope, nativeEditorScopeKey } from "./nativeEditorUndoScopes";

/**
 * The line a page with none makes for the caret: its first, an empty
 * paragraph. Written on, it is a step of the page's history of its own, as a
 * click's line after a page's last is: what is typed on it goes with the
 * first ⌘Z, the empty line with the next, and the page is as it was before
 * the press — a plain page's starter or a row page's start hint back (a
 * press under a page's title or in a row page's empty body, "abc" typed, ⌘Z
 * twice). Left as it was made, it stands for the empty line the page holds
 * before anything is written and is no step: ⌘Z or the page menu's "실행
 * 취소" takes back what came before it, a title just typed, and leaves it
 * (unwrittenFirstLine.ts). None when the page has lines or can't be written,
 * nor on a page just made that nothing has changed yet (untouchedNewPage).
 */
export function pageFirstLine(adapter: NativeEditorGraphAdapter): GraphBlock | null {
  if (editorBlockChildren(adapter.graph, null).length || untouchedNewPage(adapter)) return null;
  const made = adapter.insertAfter(null, "paragraph");
  if (made) nativeEditorScope(nativeEditorScopeKey(adapter))?.firstLine(made.id);
  return made;
}

/**
 * A press on a page's body that holds no line yet, on its text's own box (a
 * line high, the room around it below), is the room's: the page's end,
 * which puts the first line down and the caret on it before anything is
 * typed, as a press just below it does; its mousedown is kept from the
 * engine. The engine took it, held the caret in no line, and the first
 * letter typed made the line with it, one ⌘Z then taking all but that
 * letter. A nested editor's (a synced block's) keeps its own.
 */
export function emptyBodyPress(event: PointerEvent): "below" | null {
  const target = event.target;
  if (event.button !== 0 || !(target instanceof HTMLElement) || !target.matches("[data-native-editor-content]")
    || target.firstElementChild || target.closest('[data-editor-nested="true"]')) return null;
  event.preventDefault();
  return "below";
}

/**
 * Whether a press at (x, y) lands off the own box of a page's body that
 * holds no line yet (`surface`, the body's region): in its frame's margins,
 * beside its column, under its room or past it. Such a press makes no first
 * line and puts no caret down — what is typed next goes nowhere — as only a
 * press on the body's own room starts its writing. A body with lines takes
 * a press below them in its margins too, for a line at its end.
 */
export function pressOffEmptyBody(surface: HTMLElement | null | undefined, x: number, y: number): boolean {
  if (!surface || surface.querySelector("[data-native-editor-content]")?.firstElementChild) return false;
  const box = surface.getBoundingClientRect();
  return x < box.left || x > box.right || y < box.top || y > box.bottom;
}

/**
 * A page just made whose title was never written, nor anything else of it
 * changed (its first revision, no title): a press under its title makes no
 * line, and what is typed then goes nowhere (a page made from the sidebar,
 * pressed at once just under its title, a letter typed). One whose title
 * was written — emptied again or not — makes it.
 */
function untouchedNewPage(adapter: NativeEditorGraphAdapter) {
  const page = adapter.moveContext?.pages.find((candidate) => candidate.id === adapter.pageId);
  return Boolean(page && page.kind !== "database" && page.revision === 0 && !page.title);
}
