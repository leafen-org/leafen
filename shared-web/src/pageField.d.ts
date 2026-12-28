import type { Command } from "./keptKeys";
/** The field what is typed before an editor can take it is kept in (keptKeys.js). */
export const KEPT: string;
export const FIELDS: string;
/** Whether the person is in a field of the page's own, and not in the editor whose canvas or frame `editor` is. */
export function inPageField(editor: Element): boolean;
/** Once they are in none, or the editor has gone. */
export function leftPageField(editor: Element): Promise<void>;
/** Presses a key, or a shortcut, on `on`, as it was pressed. */
export function pressKey(on: Element, pressed: { key: string; shiftKey?: boolean } | Command): void;
/** How long a shortcut of the page's may take to open the box or the window it opens. */
export const opensMs: number;
/** Writes in the box a shortcut opened, which has the keys now, what was typed after it. */
export function writeInBox(one: string | { key: string; shiftKey: boolean }): void;
