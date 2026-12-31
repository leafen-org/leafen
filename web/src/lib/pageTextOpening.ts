import { awaitLocalBox, localLockPending } from "./localLock";
import { retryWhenServerMayAnswer, triesInRow } from "./serverReach";

/*
 * What a page's text opens with: its copy on this device (ygoRecoveryLog.ts),
 * or, where that can't be read or doesn't answer, the server's words. The
 * copy failing alone left the page with no text at all, though the server had
 * it: a page with words looked like one just made, "시작하기" under its title,
 * and a database's page showed no database (2026-12-29).
 *
 * The page opens without its copy only once the server's words came. Its
 * blocks may be drawn from this device before, and a line whose words aren't
 * here yet reads as an empty one. Till then it says that it couldn't be opened,
 * and both are asked again.
 *
 * The copy is left as it is. What is written meanwhile goes after what it
 * holds, which is neither read nor changed for that, and what it holds that
 * the server lacks goes into the page once it can be read
 * (`takeCopyLater`).
 */

/** How long a copy may give nothing before the server's words are taken instead; once it gives some it is waited for, however long it is. */
const COPY_ANSWERS_MS = 3_000;
/** How long the server may be over them before the page says it can't be opened; they are waited for still. */
const SERVER_ANSWERS_MS = 10_000;
/** How long after one try to read the copy of an open page the next goes; the last again and again. */
const COPY_AGAIN_MS = [5_000, 15_000, 60_000] as const;

const never = new Promise<never>(() => undefined);
const wait = (ms: number) => new Promise<null>((resolve) => { window.setTimeout(resolve, ms, null); });

export type PageTextOpening = { from: "copy"; compactable?: boolean } | { from: "server" };

/** One of the two, asked: `opens` settles with what opens the page alone, `none` once it came to nothing, which `again` asks anew. */
function asked(ask: (again: boolean) => Promise<PageTextOpening | null>) {
  const one = { opens: never as Promise<PageTextOpening>, none: never as Promise<null>, again: () => {} };
  const go = (again: boolean) => {
    one.again = () => {};
    const answer = ask(again).catch(() => null);
    one.opens = answer.then((opening) => opening ?? never);
    one.none = answer.then((opening) => opening ? never : (one.again = () => go(true), null));
  };
  go(false);
  return one;
}

/**
 * Settles with what the page's text opens with. `readCopy` reads the copy
 * into it, tells as some of it `came`, and says whether compacting it would
 * change it; `serverHas` says whether the server's words came, asked anew
 * where `again`; `unopened` is told each time neither did. Never settles once
 * `signal` aborts.
 */
export async function openPageText({ userId, readCopy, serverHas, unopened, signal }: {
  userId: string;
  readCopy: (came: () => void) => Promise<boolean | undefined>;
  serverHas: (again: boolean) => Promise<boolean>;
  unopened: () => void;
  signal: AbortSignal;
}): Promise<PageTextOpening> {
  let comes = false;
  const copy = asked(() => readCopy(() => { comes = true; }).then((compactable) => ({ from: "copy", compactable })));
  // The time the person takes to open the lock is none of the copy's.
  const unlocked = localLockPending(userId) ? awaitLocalBox(userId).then(() => undefined, () => undefined) : Promise.resolve();
  const first = await Promise.race([copy.opens, copy.none, unlocked.then(() => wait(COPY_ANSWERS_MS)).then(() => (comes ? never : null))]);
  if (first) return first;
  const server = asked((again) => serverHas(again).then((has) => (has ? { from: "server" } : null)));
  // Heard all along: the server back while one of the two was being asked would be missed, and the page wait half a minute more.
  let mayAnswer = false, heard = () => {};
  const stop = retryWhenServerMayAnswer(() => { mayAnswer = true; heard(); }, triesInRow());
  signal.addEventListener("abort", stop, { once: true });
  for (;;) {
    let opening = await Promise.race([copy.opens, server.opens, server.none, wait(SERVER_ANSWERS_MS)]);
    if (!opening && !signal.aborted) {
      unopened();
      opening = await Promise.race([copy.opens, server.opens, new Promise<null>((resolve) => {
        heard = () => resolve(null);
        if (mayAnswer) heard();
      })]);
    }
    if (signal.aborted) return never;
    if (opening) {
      stop();
      return opening;
    }
    mayAnswer = false;
    copy.again();
    server.again();
  }
}

/** Has the copy of a page opened without it `take`n into the page, tried till it can be read. */
export async function takeCopyLater(take: () => Promise<unknown>, signal: AbortSignal): Promise<void> {
  for (let turn = 0; ; turn += 1) {
    await wait(COPY_AGAIN_MS[Math.min(turn, COPY_AGAIN_MS.length - 1)]);
    if (signal.aborted) return;
    try {
      await take();
      return;
    } catch {
      // Not yet: it is tried again.
    }
  }
}
