// Whether a reply goes to its conversation too, as the thread's box is ticked:
// for one reply, with files or without, now or later — the tick goes with it,
// and is back with one that didn't go, its words back in the box.
import { useState } from "react";

import type { Said } from "./scheduled";
import type { SentFile, ShownFile } from "./sendFiles";

type Sent = Promise<string | null> | void;
type Send = (text: string, alsoChannel: boolean, blocks?: string) => Sent;
type SendFiles = (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[], alsoChannel?: boolean) => Promise<string | null>;

type Schedule = (said: Said, at: Date) => Sent;

/** starts: ticked as it opens (a scheduled reply edited). */
export function useAlsoChannel(onSend: Send | undefined, onSendFiles: SendFiles | undefined, onSchedule: Schedule | undefined, starts = false) {
  const [on, set] = useState(starts);
  const gone = async (also: boolean, go: () => Sent): Promise<string | null> => {
    set(false);
    const why = (await go()) ?? null;
    if (why && also) set(true);
    return why;
  };
  return {
    on,
    set,
    send: onSend && ((text: string, also: boolean, blocks?: string) => gone(also, () => onSend(text, also, blocks))),
    sendFiles: onSendFiles && ((text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[]) => gone(on, () => onSendFiles(text, blocks, files, shown, on))),
    schedule: onSchedule && ((said: Said, at: Date) => gone(on, () => onSchedule(said, at))),
  };
}
