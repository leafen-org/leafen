// How much has come of each file a page opens: told by what reads its bytes, asked by what the page shows till the file is
// drawn — the two meet here, as a file's bytes may be asked for before the page has drawn anything of its own.
import { useEffect, useState } from "react";
import { bytesComing, longComing, STALLED_MS, type Come } from "./bytesComing";

type Coming = Come & { at: number };
const files = new Map<string, Coming>();

/** What the pages of this server in this browser tell each other of the line to it by, whatever each was built with. */
const LINE = "leafen-line";
/** "whose": asked by what would read ahead; "taken": something someone waits for comes, said as it begins and to who asks. */
type Said = "whose" | "taken";

/** Takes the line for something someone waits for, till the answer is called: nothing is read ahead meanwhile, here or in another tab. */
export function takeLine(): () => void {
  if (typeof BroadcastChannel === "undefined") return () => undefined;
  const line = new BroadcastChannel(LINE);
  line.onmessage = ({ data }: MessageEvent<Said>) => data === "whose" && line.postMessage("taken" satisfies Said);
  line.postMessage("taken" satisfies Said);
  return () => line.close();
}

/** Has the line for something someone waits for, till it is there or failed. */
export function hasLine<Done>(work: Promise<Done>): Promise<Done> {
  return work.finally(takeLine());
}

/** How long an answer is waited for — a busy page's later one is heard too, where the line is followed —, and how long after one it is asked again. */
const ANSWERED_MS = 200;
const ASK_AGAIN_MS = 1_000;

const lineTaken = () => new Promise<boolean>((done) => {
  if (typeof BroadcastChannel === "undefined") return done(false);
  const line = new BroadcastChannel(LINE);
  const say = (taken: boolean) => (window.clearTimeout(none), line.close(), done(taken));
  const none = window.setTimeout(() => say(false), ANSWERED_MS);
  line.onmessage = ({ data }: MessageEvent<Said>) => data === "taken" && say(true);
  line.postMessage("whose" satisfies Said);
});

let waiting: Promise<void> | null = null;

/**
 * Settles once nothing someone waits for comes any more, here or in another tab: what is read ahead, for a file that may
 * be opened, shares the line with it, and a large file, or the first editor opened, took twice as long.
 */
export function lineFree(): Promise<void> {
  return (waiting ??= (async () => {
    while (await lineTaken()) await new Promise((again) => window.setTimeout(again, ASK_AGAIN_MS));
  })().finally(() => (waiting = null)));
}

/** Follows the line: `free` settles once nothing someone waits for comes, asked as this begins and told as something begins to. */
function followLine(): { free: () => Promise<void>; over: () => void } {
  let taken: Promise<void> | null = null;
  const follow = () => void (taken ??= lineFree().then(() => void (taken = null)));
  const line = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel(LINE);
  if (line) line.onmessage = ({ data }: MessageEvent<Said>) => data === "taken" && follow();
  follow();
  return { free: async () => taken ?? undefined, over: () => line?.close() };
}

let line: ReturnType<typeof followLine> | null = null;
let last = Promise.resolve();
let left = 0;

/**
 * Reads what `ask` answers through, its bytes let go as they come, for the browser to keep: behind whatever someone waits
 * for, stopping where it is as that begins to come and going on once it has; one after another, as what of one is on its
 * way still comes. Settles once it came or failed.
 */
export function readBehind(ask: () => Promise<Response>): Promise<void> {
  const { free } = (line ??= followLine());
  left += 1;
  const read = async () => {
    await free();
    const reader = (await ask()).body?.getReader();
    while (reader && !(await reader.read()).done) await free();
  };
  return (last = last.then(read).catch(() => undefined).finally(() => {
    left -= 1;
    if (!left) (line?.over(), line = null);
  }));
}

/** The whole body of an answer that is the file `of` names, told of as it comes. */
export async function fileComing(of: string, answer: Response): Promise<Uint8Array<ArrayBuffer>> {
  const mine: Coming = { come: 0, there: 0, at: performance.now() };
  files.set(of, mine);
  const come = takeLine();
  try {
    return await bytesComing(answer, (come, there) => void Object.assign(mine, { come, there, at: performance.now() }));
  } finally {
    come();
    // Another reading of it may have begun meanwhile, this one let go of.
    if (files.get(of) === mine) files.delete(of);
  }
}

/** How often what has come is looked at: said as it grows, not at each of its thousands of pieces. */
const LOOK_MS = 250;

/** How much has come of a file, and whether nothing more does; null where it has all come, or comes in a moment. */
export function useFileComing(of: string): (Come & { stalled: boolean }) | null {
  const [now, setNow] = useState<(Come & { stalled: boolean }) | null>(null);
  useEffect(() => {
    let long = longComing();
    let was = files.get(of);
    const look = () => {
      const file = files.get(of);
      // Asked for anew: weighed anew.
      if (file !== was) long = longComing();
      was = file;
      if (!file) return setNow(null);
      const stalled = performance.now() - file.at > STALLED_MS;
      setNow(long(file.come, file.there) || stalled ? { come: file.come, there: file.there, stalled } : null);
    };
    look();
    const timer = window.setInterval(look, LOOK_MS);
    return () => window.clearInterval(timer);
  }, [of]);
  return now;
}
