// The message ⌘Z in an empty box unsends (Unsend.tsx): the reader's last one,
// from whichever box, noted from the press on — one with files as it goes
// (sendFiles.ts).
import type { ShownFile } from "./MessageFiles";
import type { SentFile } from "./unansweredSends";

/** A message the reader sent from a box, kept to unsend it from the press on:
 * its words and files, when, and its ts once the server has taken it — null
 * where it wasn't taken. */
export type Sent = { channel: string; text: string; blocks?: string; files?: SentFile[]; shown?: ShownFile[]; at: number; ts: Promise<string | null> };

// The reader's last message sent, from whichever box: the one ⌘Z unsends.
export const lastSent: { current: Sent | null } = { current: null };

/** Notes a message the reader is sending from a box as the one ⌘Z unsends,
 * as it goes; what it gives back is told the message's ts as the server
 * takes it, or null where it doesn't — then nothing is left to unsend. */
export function noteSending(sent: Omit<Sent, "ts">): (ts: string | null) => void {
  let settle: (ts: string | null) => void = () => undefined;
  const one: Sent = { ...sent, ts: new Promise((resolve) => (settle = resolve)) };
  lastSent.current = one;
  let told = false;
  return (ts) => {
    if (told) return;
    told = true;
    settle(ts);
    if (ts === null && lastSent.current === one) lastSent.current = null;
  };
}
