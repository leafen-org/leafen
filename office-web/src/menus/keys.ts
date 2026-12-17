// Shortcuts as the person's computer writes them: ⌘⇧V on a Mac, Ctrl+Shift+V elsewhere.
export const onMac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);

const marks: Record<string, string> = { Mod: "⌘", Cmd: "⌘", Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Enter: "↩", Up: "↑", Down: "↓" };

/** Whether a key press is these keys, by where the key is rather than what it types: ⌥/ types ÷ on a Mac. */
export function pressed(keys: string, event: KeyboardEvent): boolean {
  const parts = keys.split("+").map((part) => part || "+");
  const key = parts.pop() ?? "";
  const wants = (part: string) => parts.includes(part);
  const mod = wants("Mod") || wants("Cmd");
  if (event.altKey !== wants("Alt") || event.shiftKey !== wants("Shift")) return false;
  if (event.metaKey !== (onMac && mod) || event.ctrlKey !== ((!onMac && mod) || wants("Ctrl"))) return false;
  const code = /^[A-Z]$/u.test(key) ? `Key${key}` : /^\d$/u.test(key) ? `Digit${key}` : ({ "/": "Slash", "=": "Equal", "-": "Minus", "`": "Backquote", "\\": "Backslash" } as Record<string, string>)[key];
  return code ? event.code === code : event.key === key;
}

export function shownKeys(keys: string): string {
  const parts = keys.split("+").map((part) => part || "+");
  if (onMac) return parts.map((part) => marks[part] ?? part).join("");
  return parts.map((part) => (part === "Mod" || part === "Cmd" ? "Ctrl" : part)).join("+");
}
