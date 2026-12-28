import type { Pressed, Taken } from "./keptKeys";
/** An engine's control, as far as writing in it goes: its commands, what it says of itself, and whether the keys wait for what it was told before them. */
type Control = { execute: (command: string, params?: object) => Promise<unknown>; request: (method: string, params?: object) => Promise<unknown>; uiInspect: () => Promise<unknown>;
  pastes?: { settled: () => Promise<void> } };
/**
 * Whether there is one place alone to write in a file, the one its editor opens at, so that a press before anything of the
 * file was drawn could be for no other: a document with nothing in it, a workbook of one empty sheet.
 */
export function onePlace(control: Control, kind: "docx" | "xlsx" | "pptx"): Promise<boolean>;
/**
 * Gives the editor the keyboard and puts in it what was kept. `show` goes to a place pressed and answers whether it is
 * there; `windowOver` whether something over the page has the keys; `stands` answers once the menus over the editor are
 * there to answer their shortcuts, before which the keys aren't let go of; `rests`, once nothing is being typed where they are kept.
 */
export function editorTakes(control: Control, canvas: HTMLCanvasElement, kind: "docx" | "xlsx" | "pptx", kept: Pressed[],
  show: (place: object | null) => Promise<boolean>, windowOver?: () => boolean, stands?: () => Promise<void>, rests?: () => Promise<void>): Promise<Taken>;
