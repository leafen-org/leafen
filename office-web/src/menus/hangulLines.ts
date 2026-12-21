// What the Hangul editor's menu bar and toolbar are made of: lines that run
// rhwp-studio's own commands (its menus' `data-cmd`s) through its automation
// surface, and the office's few of its own the studio's toolbox does without
// a command (ext:leafen-…, studio-menus.js in the app). A line the original
// has a name for takes the original's; one it hasn't, the studio's own name
// for its command, in the screen's language. A line is greyed where the
// studio's own menu would grey it.
import coverage from "./hangul-command-coverage.json";
import type { MessageKey } from "../i18n";
import type { Here, Line } from "./types";

type Named = { label: string; ko: string; keys?: string };
const names = coverage.hwp as Record<string, Named>;

/** A command's name as the studio gives it, without the letter its own menu reaches it by nor the dots of a window. */
export function studioName(command: string, korean: boolean): string {
  const named = names[command];
  const name = (korean ? named?.ko : named?.label) || named?.label || command;
  return name.replace(/\s*\([A-Z]\)/gu, "").replace(/\s*(\.\.\.|…)$/u, "");
}

/**
 * A command's shortcut as the studio answers it, in the menus' way of writing keys: Ctrl is ⌘ on a Mac, as the
 * studio's own, a key after another held one ("Ctrl+K+H", Ctrl+K then H) is written after a comma, as its others, and
 * its + is the key it is on (=).
 */
export const studioKeys = (command: string): string | undefined =>
  names[command]?.keys?.replace(/^(Ctrl\+[A-Z])\+([A-Z])$/u, "$1,$2").replace(/\+\+$/u, "+=").replace(/Ctrl\+/gu, "Mod+").replace(/\s+/gu, "") || undefined;

/** The studio's names of a header's or a footer's templates, and of the pages they are for. */
export const templates = coverage.templates as Record<"isHeader" | "isFooter", { label: string; ko: string }[]>;
export const sides = coverage.sides as { to: string; label: string; ko: string }[];

/** What the studio says of where the person is (studio-menus.js), as the menus' Here keeps it in its view. */
export type StudioView = {
  enabled?: Record<string, boolean>;
  on?: Record<string, boolean>;
  styles?: { id: number; name: string; englishName: string }[];
  styleId?: number;
  zoom?: number;
  ruler?: boolean;
  /** In a header, a footer or a note, or over several cells chosen whole; and there, in a table's cell or in a text box. */
  apart?: boolean;
  boxed?: boolean;
  para?: { lineSpacing?: number; lineSpacingType?: string; spacingBefore?: number; spacingAfter?: number; keepWithNext?: boolean; keepLines?: boolean; widowOrphan?: boolean; pageBreakBefore?: boolean };
};
export const viewOf = (here: Here) => here.view as StudioView;

/** Greyed where the studio's own menu greys the command: where it says it may not run now. */
export const greyed = (command: string) => (here: Here) => viewOf(here).enabled?.[command] === false;
/** Ticked where the studio's own menu marks its line. */
export const ticked = (command: string) => (here: Here) => Boolean(viewOf(here).on?.[command]);

/** A line the original names, running a command of the studio's. */
export const studio = (label: MessageKey, command: string, params?: object, more: Partial<Exclude<Line, "line">> = {}): Line =>
  ({ label, do: (doing) => doing.run(command, params), off: greyed(command), keys: studioKeys(command), ...more });

/** The lines the original has no name for, named as the studio names them. */
export const studioLines = (korean: boolean) => (command: string, params?: object, more: Partial<Exclude<Line, "line">> = {}): Line =>
  ({ label: "menu.item", text: studioName(command, korean), do: (doing) => doing.run(command, params), off: greyed(command), keys: studioKeys(command), ...more });

/** Line spacing as the original lists it, as the studio's paragraph shape has it: a percentage of the line. */
export const spacingValues: [MessageKey | null, string, number][] = [["format.single", "", 100], [null, "1.15", 115], [null, "1.5", 150], ["format.double", "", 200]];
export const spacingOn = (value: number) => (here: Here) => {
  const para = viewOf(here).para;
  return para?.lineSpacingType === "Percent" && para.lineSpacing === value;
};

/** The space the original adds before or after a paragraph (12pt), as the studio stores a paragraph's lengths: twice its HWPUNITs. */
export const paragraphSpace = 12 * 100 * 2;

/** The marks the studio's own bulleted lists offer, as its toolbox's list of them. */
export const bulletMarks = ["●", "■", "◆", "▶", "○", "□", "◇", "▷", "★", "☆", "♠", "♣", "♥", "♦", "✓", "→", "-", "·"];
