// Each page change goes once: the page sends a change again only once no
// request of it is out and none was answered. A change goes from several
// parts of the page, and each sent it by itself: as the page goes, in a
// request that outlives it (nativePageMutationLeaving.ts), and whichever part
// was about to send it then — the store's turn going on as the page goes, a
// write made as it goes (nativePageMutationBrowser.ts) — the same change going
// two or three times within a few milliseconds (2026-12-07: 1,000 lines an
// Undo took out, 101 KB, went out twice as the Mac app reloaded the page); and
// a turn of the store's lane that stopped waiting for a slow server's answer
// left its request out for that answer (nativeLaneLateAnswers.ts), and the
// next turn sent the change again beside it (2026-12-07: a line's change sent
// by a page reloaded while the server answered in 8 s went again 7 s later;
// 1,000 deleted lines the server took 10 s to make went twice; in the Windows
// app the parts of 30,000 lines reloaded so went two or three times). The
// server takes a change once by its mutation, but each one sent again is
// read, checked and answered again, on a server already slow.
//
// So a change whose request is out already isn't sent again: whoever asks
// hears that request's answer, and once it ends without one (failed, cut, or
// past its deadline — apiTransport.ts writeDeadline) the next ask sends it
// anew. One the server answered isn't sent again either: whoever asks hears
// that answer. The browser's other pages of the app are held to it too: the
// tabs take turns sending what the device keeps, and a tab whose turn came
// while another's request of a change was still out sent it beside it, each
// part of a big paste reloaded so going twice (2026-12-07, a tab beside the
// reloaded one, the server answering in 8 s). A page sends a change under its
// lock (a Web Lock by its mutation), waits while another page has it out,
// and tells the others each answer it hears; one they answered it doesn't
// send. Only as the page goes is a request out from before it went,
// which the page's going may cut off, sent again, and only while the browser
// has room for it to outlive the page (lib/leavingRequests.ts): a larger one
// would go as an ordinary request, cut off as the first, and its copy written
// down as the page went goes once it opens again.

import { heldByStoppedTab } from "./deviceStoreLaneWatch";
import { outlivingHasRoom } from "./leavingRequests";
import { pageLeaving } from "./pageLeaving";

type Out = { sent: Promise<unknown>; asPageGoes: boolean };

// The send out now for each change, by its mutation, every page's change transport of this page together.
const out = new Map<string, Out>();
// The server's answer to each change it took, by its mutation, the newest few hundred: this page's and the others'.
const answered = new Map<string, unknown>();
const ANSWERS_KEPT = 512;
const outLock = (mutationId: string) => `leafen:change-out:${mutationId}`;
let answers: BroadcastChannel | null | undefined;

// What hears each answer this page heard or another told it (pagePlainTextUnsent.ts).
const answerListeners = new Set<(mutationId: string, answer: unknown) => void>();

function remember(mutationId: string, answer: unknown) {
  answered.delete(mutationId);
  answered.set(mutationId, answer);
  if (answered.size > ANSWERS_KEPT) answered.delete(answered.keys().next().value as string);
  for (const listener of [...answerListeners]) listener(mutationId, answer);
}

/** Hears each change's answer this page hears, or another page of the app tells it; returns the stop. */
export function onChangeAnswered(listener: (mutationId: string, answer: unknown) => void): () => void {
  answersChannel();
  answerListeners.add(listener);
  return () => { answerListeners.delete(listener); };
}

/** The server's answer to a change it took, as this page heard it or another page told it; undefined where neither did. */
export function changeAnswer(mutationId: string): unknown {
  return answered.get(mutationId);
}

// What the browser's pages of the app tell each other: the answers they heard, from when the page has a change
// transport. Outside a browser (a script running this module) the channel keeps no process alive.
function answersChannel() {
  if (answers !== undefined) return answers;
  answers = typeof BroadcastChannel === "function" ? new BroadcastChannel("leafen:change-answers") : null;
  answers?.addEventListener("message", (event: MessageEvent) => {
    const heardThere = event.data as { mutationId?: unknown; answer?: unknown } | null;
    if (typeof heardThere?.mutationId === "string") remember(heardThere.mutationId, heardThere.answer);
  });
  (answers as { unref?: () => void } | null)?.unref?.();
  return answers;
}

// An answer this page heard: kept, and told the others once.
function told(mutationId: string, answer: unknown) {
  if (!answered.has(mutationId)) {
    try {
      answersChannel()?.postMessage({ mutationId, answer });
    } catch {
      // One that can't be told goes again from another page, the server taking it once.
    }
  }
  remember(mutationId, answer);
}

if (typeof window !== "undefined") {
  // Shown again from the back-forward cache, what goes as it goes next goes anew; what went as it went may never be
  // answered (a request that outlives a page has no deadline), and goes again when asked.
  window.addEventListener("pageshow", () => {
    for (const [mutationId, request] of out) {
      if (request.asPageGoes) out.delete(mutationId);
    }
  });
}

// Its answer, or the asker's giving up.
function heard(sent: Promise<unknown>, signal?: AbortSignal): Promise<unknown> {
  if (!signal) return sent;
  if (signal.aborted) return Promise.reject(signal.reason);
  return new Promise((resolve, reject) => {
    const stop = () => reject(signal.reason);
    signal.addEventListener("abort", stop, { once: true });
    sent.then(resolve, reject).finally(() => signal.removeEventListener("abort", stop));
  });
}

// Sent under the change's lock, held till its answer is told: while another page has it out, this one waits, and
// hears the answer that page told if it got one — told as its lock went, given a moment to arrive. As the page goes
// there's no time to wait: it goes at once. Nor does a change whose lock a page holds that held the sending lane and
// didn't answer when asked (deviceStoreLaneWatch.ts heldByStoppedTab): stopped with the change out, it holds the lock till
// it runs again, and every change behind it waited so (2026-12-08: a tab stopped as it wrote a paste's parts, one out,
// and the tab beside that took its lane over sent nothing of the 29 left in two minutes); the server takes it once.
const TOLD_ARRIVES_MS = 100;
function sentUnderLock<Result>(mutationId: string, signal: AbortSignal | undefined, send: () => Promise<Result>): Promise<Result> {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (!locks || pageLeaving()) return send();
  const name = outLock(mutationId);
  const sendHolding = async () => {
    const answer = await send();
    told(mutationId, answer);
    return answer;
  };
  try {
    return locks.request(name, { ifAvailable: true }, async (lock) => (lock || await heldByStoppedTab(name) ? sendHolding()
      : locks.request(name, signal ? { signal } : {}, async () => {
        await new Promise((arrived) => { setTimeout(arrived, TOLD_ARRIVES_MS); });
        return answered.has(mutationId) ? answered.get(mutationId) as Result : sendHolding();
      }))) as Promise<Result>;
  } catch {
    return send();
  }
}

/** A page change's transport that sends each change once (see above). */
export function sendsOnce<Input extends { mutationId: string }, Result>(
  send: (input: Input, signal?: AbortSignal) => Promise<Result>,
): (input: Input, signal?: AbortSignal) => Promise<Result> {
  answersChannel();
  return (input, signal) => {
    const { mutationId } = input;
    if (answered.has(mutationId)) return heard(Promise.resolve(answered.get(mutationId)), signal) as Promise<Result>;
    const going = pageLeaving();
    const before = out.get(mutationId);
    if (before && !(going && !before.asPageGoes && outlivingHasRoom(JSON.stringify(input)))) {
      return heard(before.sent, signal) as Promise<Result>;
    }
    const sent = sentUnderLock(mutationId, signal, () => send(input, signal));
    const request: Out = { sent, asPageGoes: going };
    out.set(mutationId, request);
    const settled = () => { if (out.get(mutationId) === request) out.delete(mutationId); };
    sent.then((answer) => { told(mutationId, answer); settled(); }, settled);
    return sent;
  };
}
