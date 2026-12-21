// Shortcuts as the person's computer writes them: ⌘⇧V on a Mac, Ctrl+Shift+V elsewhere.
export const onMac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);

const marks: Record<string, string> = { Mod: "⌘", Cmd: "⌘", Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Enter: "↩", Up: "↑", Down: "↓" };

// The presses before the one now, but those of a modifier alone: a shortcut of two presses, one after the other ("Ctrl+Mod+O
// Ctrl+Mod+U", as the original's Review suggested edits), is pressed with its last where the one before it was its first.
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
  const code = /^[A-Z]$/u.test(key) ? `Key${key}` : /^\d$/u.test(key) ? `Digit${key}` : ({ "/": "Slash", "=": "Equal", "-": "Minus", "`": "Backquote", "\\": "Backslash" } as Record<string, string>)[key];
  return code ? event.code === code : event.key === (key === "Up" || key === "Down" ? `Arrow${key}` : key);
}

/** The original's shortcuts of two presses: Ctrl+⌘ with each on a Mac, Ctrl+Alt elsewhere ("Ctrl+Mod+O Ctrl+Mod+U"). */
export const twoPresses = (first: string, second: string): string => (onMac ? `Ctrl+Mod+${first} Ctrl+Mod+${second}` : `Ctrl+Alt+${first} Ctrl+Alt+${second}`);

/** Whether a press is the first of a shortcut of two: the page takes it, which the engine would take as another (⌃⌘A, Select all). */
export const firstOfTwo = (keys: string, event: KeyboardEvent): boolean => keys.includes(" ") && pressed(keys.split(" ")[0], event);

export function shownKeys(keys: string): string {
  if (keys.includes(" ")) return keys.split(" ").map(shownKeys).join(" ");
  const parts = keys.split("+").map((part) => part || "+");
  if (onMac) return parts.map((part) => marks[part] ?? part).join("");
  return parts.map((part) => (part === "Mod" || part === "Cmd" ? "Ctrl" : part)).join("+");
}
