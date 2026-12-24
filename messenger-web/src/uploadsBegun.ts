// The files begun to be put up from this page's boxes, by name, kept on this
// device until each is up or taken out of its box. Their bytes are the
// page's alone: closed meanwhile, it leaves the name, and the box says which
// file isn't up as it opens again, to be chosen anew — never as if it had
// not been there. Kept as the words in the boxes are (shared-web/writtenHere.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { changeWritten, readWritten } from "@leafen/shared-web/writtenHere";

import { pageReader } from "./api";

/** One begun: the box it is in, by its place, its name, the page that puts it up, and whether it can be chosen anew — a
 * clip recorded here can't. */
type Begun = { place: string; name: string; page: string; anew: boolean };

const NAME = "leafen-messenger-begun-uploads";
const PAGE = randomUUID();
// How long another tab has to say that it is there.
const ANSWER_MS = 1_000;
const whose = () => (loadSession() ? pageReader() : "");

// A page that is there still puts up what it began: asked by its name, it says so.
const tabs = typeof BroadcastChannel === "function" ? new BroadcastChannel(NAME) : null;
tabs?.addEventListener("message", (event: MessageEvent<{ asks?: string }>) => event.data?.asks === PAGE && tabs.postMessage({ here: PAGE }));
function isThere(page: string): Promise<boolean> {
  if (!tabs) return Promise.resolve(false);
  return new Promise((done) => {
    const heard = (event: MessageEvent<{ here?: string }>) => event.data?.here === page && end(true);
    const end = (there: boolean) => {
      window.clearTimeout(timer);
      tabs.removeEventListener("message", heard);
      done(there);
    };
    const timer = window.setTimeout(() => end(false), ANSWER_MS);
    tabs.addEventListener("message", heard);
    tabs.postMessage({ asks: page });
  });
}

/** Keeps the name of a file begun in a place's box; the ID it goes by until it ends. */
export function uploadBegun(place: string, name: string, anew: boolean): string {
  const id = randomUUID(), by = whose();
  if (by) void changeWritten<Begun>(NAME, by, (all) => void (all[id] = { place, name, page: PAGE, anew }));
  return id;
}

/** One is up, or is no longer its box's. */
export function uploadEnded(id: string | undefined): void {
  const by = whose();
  if (id && by) void changeWritten<Begun>(NAME, by, (all) => void delete all[id]);
}

/** Those a page that is gone left unfinished in a place's box: this page's from now on, so one tab alone says them. */
export async function uploadsLeft(place: string): Promise<{ id: string; name: string; anew: boolean }[]> {
  const by = whose();
  if (!by) return [];
  const others = Object.values(await readWritten<Begun>(NAME, by)).filter((one) => one.place === place && one.page !== PAGE);
  const gone = new Set<string>();
  await Promise.all([...new Set(others.map((one) => one.page))].map(async (page) => void ((await isThere(page)) || gone.add(page))));
  if (gone.size === 0) return [];
  const left: { id: string; name: string; anew: boolean }[] = [];
  await changeWritten<Begun>(NAME, by, (all) => {
    for (const [id, one] of Object.entries(all)) {
      if (one.place !== place || !gone.has(one.page)) continue;
      all[id] = { ...one, page: PAGE };
      left.push({ id, name: one.name, anew: one.anew });
    }
  });
  return left;
}
