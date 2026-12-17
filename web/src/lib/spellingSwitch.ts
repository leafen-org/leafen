/**
 * Whether spelling is marked as one writes in this page: the Windows app's
 * one switch for all its text, "맞춤법 검사 비활성화" and "맞춤법 검사 활성화"
 * in the right press's menu (lib/desktopTextMenu.ts). The page's body takes it
 * from the page's root; a field that asks for its spelling marked itself — a
 * page's title, a cell while it is written in — would win over the root, so it
 * asks for it here (spellcheckAttribute) and its editor takes the switch again
 * as it turns (followSpelling). Elsewhere it stays on: a browser's spelling is
 * its own, and the Mac app's web view turns all of its spelling off itself.
 */
let marked = true;
const followers = new Set<() => void>();

/** Whether spelling is marked as one writes. */
export function spellingMarked(): boolean {
  return marked;
}

/** The "spellcheck" of a field that wants its spelling marked, or not: marked only while the switch is on. */
export function spellcheckAttribute(wanted: boolean): "true" | "false" {
  return wanted && marked ? "true" : "false";
}

/** Turns the switch, for the page's root and every field that marks its spelling itself. */
export function setSpellingMarked(on: boolean): void {
  document.documentElement.spellcheck = on;
  if (on === marked) return;
  marked = on;
  for (const follow of followers) follow();
}

/** Calls `follow` each time the switch turns, until the returned stop is called. */
export function followSpelling(follow: () => void): () => void {
  followers.add(follow);
  return () => { followers.delete(follow); };
}
