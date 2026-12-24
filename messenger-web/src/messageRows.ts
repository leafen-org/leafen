// The rows of a conversation's list one goes to by the keys: its messages and
// the messenger's own lines among them.
import type { MouseEvent } from "react";

import { narrow } from "./phone";

export const MESSAGE_ROWS = ".m-message[data-ts], .m-line-row[data-ts]";

const rowsWith = (row: HTMLElement) => [...(row.closest('[role="list"], .m-thread-body')?.querySelectorAll<HTMLElement>(MESSAGE_ROWS) ?? [])];

/** Goes to the row above (-1) or below (1). */
export function stepRow(row: HTMLElement, step: 1 | -1) {
  const all = rowsWith(row);
  all[all.indexOf(row) + step]?.focus();
}

/** The row that has the keys once this one is gone: the one before it, else the one after. */
export function rowBeside(row: HTMLElement | null | undefined): HTMLElement | null {
  if (!row) return null;
  const all = rowsWith(row);
  const at = all.indexOf(row);
  return all[at - 1] ?? all[at + 1] ?? null;
}

/** Where a right-click asks for a row's own menu; null where the browser's is wanted — on words chosen, a link, a field — or a menu
 * of what was pressed on. */
export function menuAsked(event: MouseEvent<HTMLElement>): { x: number; y: number } | null {
  if (event.defaultPrevented || narrow() || window.getSelection()?.isCollapsed === false) return null;
  if ((event.target as Element).closest("a, input, textarea, video, audio, [contenteditable], [data-person], .m-tools, .m-menu, [role=dialog]")) return null;
  event.preventDefault();
  return { x: event.clientX, y: event.clientY };
}
