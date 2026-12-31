import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/** Whether the page is only read for its lock, which its reader could take off. */
export const heldByPageLock = (adapter: Pick<NativeEditorGraphAdapter, "readOnly" | "database">) =>
  Boolean(adapter.readOnly) && adapter.database.lockableUnderPageLock === true;

/** Marks a control, a bar of them or a block's own room as one whose press is its block's (`data-press-to-block`), its page's lock holding it, or not. */
export const heldMark = (adapter: Pick<NativeEditorGraphAdapter, "readOnly" | "database">) => heldByPageLock(adapter) ? "" : undefined;

/**
 * Whether a press on a to-do's box here is its block's: on a page only read,
 * for its lock or because it is shared with this person to read or comment
 * on, not while they suggest edits, nor for a visitor, who chooses no block.
 */
export const pressChoosesTodo = (adapter: Pick<NativeEditorGraphAdapter, "readOnly" | "session" | "fixedBody" | "database">, suggesting: boolean) =>
  heldByPageLock(adapter) || Boolean(adapter.readOnly && adapter.session) && !adapter.fixedBody && !suggesting;

/**
 * A page only read leaves a to-do's box drawn but doing nothing, and its lock
 * the rest of its controls — a callout's icon, what an empty tab offers — for
 * someone who could unlock it. A press on one is its block's, which it
 * chooses, where a press on the rest of such a page chooses nothing: the
 * control lets the press through to its block
 * (EditorBlockSelection.module.css) and is found here by its place.
 * So is a press in a marked room itself, as the one round a code block's lines.
 */
const HELD = ":is(:disabled[data-press-to-block], [data-press-to-block] :disabled)";

export function pressesHeldControl(pressed: Element, x: number, y: number): boolean {
  if (pressed.matches("[data-press-to-block]")) return true;
  const controls = pressed.closest("[data-block-id]")?.querySelectorAll(HELD) ?? [];
  return Array.from(controls).some((control) => {
    const box = control.getBoundingClientRect();
    return x >= box.left && x < box.right && y >= box.top && y < box.bottom;
  });
}
