import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/** Whether the page is only read for its lock, which its reader could take off. */
export const heldByPageLock = (adapter: Pick<NativeEditorGraphAdapter, "readOnly" | "database">) =>
  Boolean(adapter.readOnly) && adapter.database.lockableUnderPageLock === true;

/**
 * A page's lock leaves a to-do's box and a code block's language and wrap
 * drawn but doing nothing for someone who could unlock it. A press on one is
 * its block's, which it chooses, where a press on the rest of a page only
 * read chooses nothing: the control lets the press through to its block
 * ([data-held-by-lock] in the editor's styles) and is found here by its place.
 */
const HELD = ":is(:disabled[data-held-by-lock], [data-held-by-lock] :disabled)";

export function pressesHeldControl(pressed: Element, x: number, y: number): boolean {
  const controls = pressed.closest("[data-block-id]")?.querySelectorAll(HELD) ?? [];
  return Array.from(controls).some((control) => {
    const box = control.getBoundingClientRect();
    return x >= box.left && x < box.right && y >= box.top && y < box.bottom;
  });
}
