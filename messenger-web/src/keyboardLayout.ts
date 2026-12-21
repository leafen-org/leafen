// The keyboard layouts the shortcuts' letters may be read by, as Slack's
// 환경설정 › 언어 및 지역 › 키보드 레이아웃 lists them (English (US) as one
// comes). On a layout whose letters stand elsewhere than a US keyboard's —
// German's, French's — a letter's shortcut is the key that writes the
// letter; on any other it is the key where the letter stands on a US
// keyboard, so a keyboard writing other letters (Korean, Japanese…) runs it
// from the same key.
import { prefNow } from "./myPrefs";

export const KEYBOARD_LAYOUTS: [string, string][] = [
  ["pt-BR", "Brazilian"], ["pt-BR-abnt", "Brazilian (ABNT)"], ["de", "Deutsch"], ["en-GB", "English (UK)"], ["", "English (US)"],
  ["es", "Español"], ["fr", "Français"], ["it", "Italiano"], ["zh-Hant", "倉頡以及注音"], ["zh-Hans", "拼音"], ["ja", "日本語"], ["ko", "한국어"],
];

// The layouts whose letters stand elsewhere than a US keyboard's.
const MOVED = new Set(["de", "fr"]);

/** The key a shortcut reads, as a KeyboardEvent's code: a letter's by the
 * reader's layout, any other key's where it stands. */
export function shortcutCode(event: { code: string; key: string }): string {
  if (MOVED.has(prefNow("keyboard_layout")) && /^[a-z]$/i.test(event.key) && event.code.startsWith("Key")) return `Key${event.key.toUpperCase()}`;
  return event.code;
}

/** What a key pressed on its own says, in lower case: its letter, the one standing there on a US keyboard where the
 * keyboard writes others (P where Korean writes ㅔ); any other key's name. */
export function letterKey(event: { code: string; key: string }): string {
  const letter = /^Key([A-Z])$/.exec(shortcutCode(event))?.[1];
  return letter && event.key.length === 1 && !/^[a-z]$/i.test(event.key) ? letter.toLowerCase() : event.key.toLowerCase();
}

// The key that opens and closes the shortcuts pane with ⌘ where "/" is not a
// key of its own, as Slack's: German's ö, French's comma.
const PANE: Record<string, string> = { de: "ö", fr: "," };

/** That key as the reader's layout names it. */
export const paneKey = () => PANE[prefNow("keyboard_layout")] ?? "/";

/** Whether a key is that one. */
export const isPaneKey = (event: { code: string; key: string }) => {
  const key = paneKey();
  return key === "/" ? event.code === "Slash" || event.key === "/" : event.key.toLowerCase() === key;
};

/** Whether the layout has "[" and "]" as keys of their own: back and forward
 * are said by them too. */
export const hasBrackets = () => !MOVED.has(prefNow("keyboard_layout"));
