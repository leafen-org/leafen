// The keys of an editor of documents that the browser has too. ⌘[ makes letters smaller and goes back a page, ⌘L aligns a
// paragraph and gives the keys to the address, Ctrl+J on Windows justifies and opens the downloads. An engine does what such
// a key says and leaves it to the browser all the same, which does its own then: the document is left for the page before
// it, or what is typed on goes to the address. So the browser is kept from it as the key comes, before any engine hears it,
// with the keys in the document. An engine's own shortcuts are kept from it wherever one is started (office-editor
// ui/own-keys.js), and those of the office's menus, a reload's among them, in the office (office-web menus/keptFromBrowser.ts).

export const onMac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);

/** The same keys written either way (Cmd or Mod, the modifiers in any order) as one. */
export const sameKeys = (keys) => {
  const parts = keys.split("+").map((part) => (part === "Cmd" ? "Mod" : part || "+"));
  const key = parts.pop() ?? "";
  return [...parts.sort(), key.toUpperCase()].join("+");
};
/**
 * Keys that no page in a tab has: the browser opens and closes tabs and windows with them, and turns to the next tab,
 * and the computer to the next program. Neither the menus nor the Keyboard shortcuts window say one for anything.
 */
const noPages = new Set([
  "Mod+N", "Mod+T", "Mod+W", "Mod+Shift+N", "Mod+Shift+T", "Mod+Shift+W", "Mod+Tab", "Mod+Shift+Tab", "Ctrl+Tab", "Ctrl+Shift+Tab", "Ctrl+PageUp", "Ctrl+PageDown",
  ...(onMac ? ["Mod+Q", "Mod+H", "Mod+M", "Mod+Shift+[", "Mod+Shift+]"] : ["Mod+PageUp", "Mod+PageDown", "Ctrl+Alt+Tab", "Ctrl+Alt+Shift+Tab"]),
].map(sameKeys));
export const keptByBrowser = (keys) => noPages.has(sameKeys(keys));

const codes = { "/": "Slash", "=": "Equal", "-": "Minus", "`": "Backquote", "\\": "Backslash", "[": "BracketLeft", "]": "BracketRight", ",": "Comma", ".": "Period" };
/** Whether one key press is these keys ("Mod+Shift+V"), by where the key is rather than what it types: ⌥/ types ÷ on a Mac. */
export function pressedOnce(keys, event) {
  const parts = keys.split("+").map((part) => part || "+");
  const key = parts.pop() ?? "";
  const wants = (part) => parts.includes(part);
  const mod = wants("Mod") || wants("Cmd");
  // Not a Mac: AltGr comes as Ctrl and Alt held, and writes the layout's letters, as } on the key of 0.
  if (!onMac && event.ctrlKey && event.altKey && event.getModifierState("AltGraph")) return false;
  if (event.altKey !== wants("Alt") || event.shiftKey !== wants("Shift")) return false;
  if (event.metaKey !== (onMac && mod) || event.ctrlKey !== ((!onMac && mod) || wants("Ctrl"))) return false;
  const code = /^[A-Z]$/u.test(key) ? `Key${key}` : /^\d$/u.test(key) ? `Digit${key}` : codes[key];
  return code ? event.code === code : event.key === (["Up", "Down", "Left", "Right"].includes(key) ? `Arrow${key}` : key);
}

/**
 * Those a browser does nothing by but in the box the letters are written in — it copies and pastes only as the keys are
 * pressed —, and its whole screen, which stays the person's to ask for; and those of letters only without Shift: ⌘⇧A looks for a tab.
 */
const inBox = /^(?:KeyV|Insert|Delete|Backspace|Enter|NumpadEnter|Tab|Space|Escape|Home|End|PageUp|PageDown|F11)$/u, unshifted = /^Key[ACXZ]$/u;

/** Whether a browser may do something of its own by a press. With Alt it does on Windows and Linux: Alt+← goes back a page; ⌥ on a Mac writes. */
function browserHas({ code, ctrlKey, metaKey, altKey, shiftKey }) {
  const alt = altKey && !onMac && !ctrlKey && !metaKey;
  if (code.startsWith("Arrow")) return alt;
  return (ctrlKey || metaKey || alt || /^F\d+$/u.test(code)) && !inBox.test(code) && (shiftKey || !unshifted.test(code));
}

const kept = new WeakSet();
/** Whether the browser alone was kept from a press, which nothing on the page has taken by that. */
export const keptFromBrowser = (event) => kept.has(event);

/** Has the presses that are the editor's (`editors`) be the editor's alone from now on. Answers what ends that. */
export function editorsAlone(editors) {
  const press = (event) => {
    if (event.defaultPrevented || !browserHas(event) || !editors(event)) return;
    kept.add(event);
    event.preventDefault();
  };
  window.addEventListener("keydown", press, true);
  return () => window.removeEventListener("keydown", press, true);
}
