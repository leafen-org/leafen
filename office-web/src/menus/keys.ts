// Shortcuts as they are written for the person's computer: ⌘+Shift+V on a Mac, Ctrl+Shift+V elsewhere.
import { t } from "../i18n";

export const onMac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);

/** A Mac's keys by their names: ⌘, Ctrl, Option in the screen's words, Shift, Enter and the arrows. */
const macNames = (part: string): string =>
  ({ Mod: "⌘", Cmd: "⌘", Alt: t("keys.option"), Up: "↑", Down: "↓", Left: "←", Right: "→", Escape: "Esc" } as Record<string, string>)[part] ?? part;
/** The order the keys held are written in: Ctrl, ⌘, Option, Shift. */
const heldOrder = ["Ctrl", "Mod", "Cmd", "Alt", "Shift"];
/**
 * Keys written right after a ⌘ before them, as ⌘Z, ⌘\ and Ctrl+⌘A, and a Hangul file's key after another held one
 * (⌘K,H); others after a + (⌘+], ⌘+=, ⌘+Enter, ⌘+F3).
 */
const againstCommand = /^(?:[A-Z0-9\\/.,;'`]|[A-Z],[A-Z])$/u;
/** The keys a screen reader says by name in the toolbar's buttons: the word for a comma where ⌘+Shift+, is shown. */
const spokenNames: Record<string, Parameters<typeof t>[0]> = { ",": "keys.comma", ".": "keys.period", "\\": "keys.backslash", "[": "keys.leftBracket", "]": "keys.rightBracket" };

// The presses before the one now, but those of a modifier alone: a shortcut of two presses, one after the other ("Ctrl+Mod+O
// Ctrl+Mod+U", as Review suggested edits), is pressed with its last where the one before it was its first.
const before: { event: KeyboardEvent; at: number }[] = [];
if (typeof window !== "undefined") {
  window.addEventListener("keydown", (event) => {
    if (["Control", "Meta", "Alt", "Shift"].includes(event.key) || before.at(-1)?.event === event) return;
    before.push({ event, at: event.timeStamp });
    if (before.length > 3) before.shift();
  }, true);
}
/** Within this long of the first, the second press of a shortcut of two. */
const secondWithin = 2_000;

/** Whether a key press is these keys, by where the key is rather than what it types: ⌥/ types ÷ on a Mac. */
export function pressed(keys: string, event: KeyboardEvent): boolean {
  const presses = keys.split(" ");
  if (presses.length > 1) {
    const last = [...before].reverse().find((one) => one.event !== event);
    return pressed(presses[presses.length - 1], event) && Boolean(last) && event.timeStamp - last!.at < secondWithin && pressed(presses[presses.length - 2], last!.event);
  }
  const parts = keys.split("+").map((part) => part || "+");
  const key = parts.pop() ?? "";
  const wants = (part: string) => parts.includes(part);
  const mod = wants("Mod") || wants("Cmd");
  if (event.altKey !== wants("Alt") || event.shiftKey !== wants("Shift")) return false;
  if (event.metaKey !== (onMac && mod) || event.ctrlKey !== ((!onMac && mod) || wants("Ctrl"))) return false;
  const code = /^[A-Z]$/u.test(key) ? `Key${key}` : /^\d$/u.test(key) ? `Digit${key}`
    : ({ "/": "Slash", "=": "Equal", "-": "Minus", "`": "Backquote", "\\": "Backslash", "[": "BracketLeft", "]": "BracketRight", ",": "Comma", ".": "Period" } as Record<string, string>)[key];
  return code ? event.code === code : event.key === (["Up", "Down", "Left", "Right"].includes(key) ? `Arrow${key}` : key);
}

/** Shortcuts of two presses: Ctrl+⌘ with each on a Mac, Ctrl+Alt elsewhere ("Ctrl+Mod+O Ctrl+Mod+U"). */
export const twoPresses = (first: string, second: string): string => (onMac ? `Ctrl+Mod+${first} Ctrl+Mod+${second}` : `Ctrl+Alt+${first} Ctrl+Alt+${second}`);

/** Whether a press is the first of a shortcut of two: the page takes it, which the engine would take as another (⌃⌘A, Select all). */
export const firstOfTwo = (keys: string, event: KeyboardEvent): boolean => keys.includes(" ") && pressed(keys.split(" ")[0], event);

/**
 * Keys as the menus and the toolbar write them: on a Mac ⌘+Option+Shift+H, ⌘Z and Ctrl+⌘A Ctrl+⌘H, elsewhere
 * Ctrl+Alt+Shift+H. `spoken`, as a button's name says them to a screen reader: its punctuation in words.
 */
export function shownKeys(keys: string, spoken = false): string {
  if (keys.includes(" ")) return keys.split(" ").map((one) => shownKeys(one, spoken)).join(" ");
  const parts = keys.split("+").map((part) => part || "+");
  const key = parts.pop() ?? "";
  const said = spoken && spokenNames[key] ? t(spokenNames[key]) : key;
  if (!onMac) return [...parts.map((part) => (part === "Mod" || part === "Cmd" ? "Ctrl" : part)), said].join("+");
  const held = [...parts].sort((one, other) => heldOrder.indexOf(one) - heldOrder.indexOf(other)).map(macNames);
  const last = macNames(said);
  if (held.at(-1) === "⌘" && againstCommand.test(key)) return [...held.slice(0, -1), `⌘${last}`].join("+");
  return [...held, last].join("+");
}
