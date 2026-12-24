// What the live line didn't carry. A screen reads what it shows as it opens
// and is connected after, so whatever changed in between reached it by no
// event; and nothing did while the line was down. What a screen read is asked
// for again only for that: as the line first comes up, where the server's
// hello says it sent the reader such an event since the page opened — nothing,
// as a rule —, and all of it as the line comes back.
import { everUnanswered } from "./api";
import type { LiveEvent } from "./live";

// This runs as the page does, before anything of the workspace is asked for.
const opened = performance.now();

/** The kinds of event sent since the page opened, as the line's first hello
 * tells; null for all there are, when the server hasn't been up that long and
 * can't know, or something asked for meanwhile got no answer. */
export function sentSinceOpened(hello: LiveEvent): string[] | null {
  if (everUnanswered()) return null;
  if (!hello.lately || typeof hello.lately !== "object") return [];
  const ago = performance.now() - opened;
  if (Number(hello.up_for) < ago) return null;
  return Object.entries(hello.lately as Record<string, number>).filter(([, sent]) => sent < ago).map(([kind]) => kind);
}

/** Whether an event is the line coming up after what some kinds of event tell
 * of may have changed unheard (useLiveLine.ts writes which, null for all). */
export function unheard(event: LiveEvent, kinds: RegExp): boolean {
  if (event.type !== "hello") return false;
  return !Array.isArray(event.unheard) || event.unheard.some((kind) => kinds.test(String(kind)));
}

/** What changes a conversation's messages, those pinned and their files. */
export const SAID = /^(message|reaction_|pin_|file_)/;
