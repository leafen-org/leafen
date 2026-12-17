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
