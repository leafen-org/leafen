import { serverScopedName } from "./serverOrigin";
import { keptStretch, type KeptStretch } from "./textWaitOnOtherTabs";

// Which tab here sends a page's text: a tab with the page open sends it
// through its own room (collaboration.ts) and, when a background sender here
// finds it open, takes into it what the page's copy holds that the room may
// lack (`take`); the text of pages open in no tab here goes in the background
// (keptPageTextSend.ts), as does a page another tab kept a while on end
// without answering (withPageClosedEverywhere).

function pageTextLockName(userId: string, pageId: string) {
  return serverScopedName(`leafen:page-text:${JSON.stringify([userId, pageId])}`);
}

// The pages open in this tab, by their lock's name, each with what takes into
// its room what its copy holds that the room may lack.
const openHere = new Map<string, Set<() => void>>();
// How long a tab with the page open has to answer: a live one answers at its
// next task, even hidden; one stopped in the debugger or stuck never does.
const OPEN_ANSWER_MS = 600;
const openChannelName = () => serverScopedName("leafen:page-text-open");
let answering: BroadcastChannel | null = null;

// Answers another tab here asking whether a page is open in this one, and
// has the page take its copy's text.
function answerOpenAsks() {
  if (answering || typeof BroadcastChannel === "undefined") return;
  answering = new BroadcastChannel(openChannelName());
  answering.onmessage = (event: MessageEvent) => {
    const asked = event.data as { open?: unknown; id?: unknown } | null;
    if (typeof asked?.open !== "string" || typeof asked.id !== "string") return;
    const takes = openHere.get(asked.open);
    if (!takes?.size) return;
    answering?.postMessage({ openHere: asked.id });
    for (const take of takes) take();
  };
}

// Whether another tab here has the page open and answers: it takes the copy's text.
async function openInAnsweringTab(name: string): Promise<boolean> {
  if (typeof BroadcastChannel === "undefined") return false;
  const channel = new BroadcastChannel(openChannelName());
  const id = `${Date.now()}:${Math.random()}`;
  try {
    return await new Promise<boolean>((resolve) => {
      const timer = setTimeout(() => resolve(false), OPEN_ANSWER_MS);
      channel.onmessage = (event: MessageEvent) => {
        if ((event.data as { openHere?: unknown } | null)?.openHere !== id) return;
        clearTimeout(timer);
        resolve(true);
      };
      channel.postMessage({ open: name, id });
    });
  } finally {
    channel.close();
  }
}

/**
 * Notes, for every tab here, that this tab has the page's text open and
 * sends it through its own room; `take` puts what the page's copy holds that
 * the room may lack — such as what another tab here wrote and left — into it,
 * when a background sender here, this tab's or another's, finds the page open
 * (withPageClosedEverywhere). Returns what lets it go.
 */
export function holdPageTextOpen(userId: string, pageId: string, take: () => void = () => undefined): () => void {
  const name = pageTextLockName(userId, pageId);
  let takes = openHere.get(name);
  if (!takes) openHere.set(name, takes = new Set());
  const held = () => take();
  takes.add(held);
  answerOpenAsks();
  let release = () => {};
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (locks) {
    const open = new Promise<void>((resolve) => { release = resolve; });
    void locks.request(name, { mode: "shared" }, () => open).catch(() => undefined);
  }
  return () => {
    release();
    takes.delete(held);
    if (takes.size === 0 && openHere.get(name) === takes) openHere.delete(name);
    // Asks are answered only while a page is open here.
    if (openHere.size === 0) {
      answering?.close();
      answering = null;
    }
  };
}

// The pages whose text another tab here was found keeping as this tab asked, on end.
const keptElsewhere = new Map<string, KeptStretch>();

/**
 * Runs send with the page's text kept by no other tab here — open in none,
 * sent from none — and tells whether it ran: "open" when the page is open in
 * this tab or in another that answers, whose room sends it, taking what the
 * copy holds that the room may lack; false while another tab keeps it
 * without answering, to be asked again: what that tab sends is the page's
 * copy as it read it, not what was written here since. Once the page stayed
 * kept so a while on end (textWaitOnOtherTabs.ts), it runs all the same: the
 * tab keeping it may never let go, and the room takes twice what it has once
 * (2026-12-10: a tab stopped as it sent a page's text kept it from every
 * other tab, and a line written there a second before leaving stayed on this
 * device alone, asked once and given up). A tab that has the page open and
 * answers isn't such a tab: sent all the same, a page open in a tab went
 * again through a room of its own every few seconds while someone wrote in
 * it, its whole copy read each time (2026-12-10). Without locks in the
 * browser it runs unless open in this tab.
 */
export async function withPageClosedEverywhere(userId: string, pageId: string, send: () => Promise<void>): Promise<boolean | "open"> {
  const name = pageTextLockName(userId, pageId);
  const takes = openHere.get(name);
  if (takes?.size) {
    keptElsewhere.delete(name);
    for (const take of takes) take();
    return "open";
  }
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (!locks) {
    await send();
    return true;
  }
  const ran = await locks.request(name, { ifAvailable: true }, async (lock) => {
    if (!lock) return false;
    keptElsewhere.delete(name);
    await send();
    return true;
  });
  if (ran) return true;
  if (await openInAnsweringTab(name)) {
    keptElsewhere.delete(name);
    return "open";
  }
  const stretch = keptElsewhere.get(name) ?? keptStretch();
  keptElsewhere.set(name, stretch);
  if (!stretch.kept()) return false;
  await send();
  return true;
}
