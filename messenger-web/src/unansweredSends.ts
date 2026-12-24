// What the reader sent that the server hasn't answered yet, kept on this
// device from the press until it does: a page closed while a message is on
// its way leaves it here for the next one (leftSends.ts), under the ID its
// sender's screen gave it, which the server takes once however often it
// comes. Kept under the account that wrote it and gone with a sign-out by
// hand, as the words in the boxes are (deviceDrafts.ts,
// shared-web/writtenHere.ts). Each change is one transaction whichever tab
// makes it: of two, one alone has a message to delete or to give back.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, readWritten } from "@leafen/shared-web/writtenHere";

import type { Forwarding } from "./waitingFiles";

/** A file a message goes with, up on the server already: what its upload is completed with, and what tells it here. A
 * clip says what it is too. */
export type SentFile = {
  id: string;
  name: string;
  size: number;
  title: string;
  // What a picture shows, in words.
  alt_txt?: string;
  media?: { subtype: string; duration_ms: number; audio_wave_samples: number[] };
  thumb?: string;
  // Not a file but a message it forwards.
  forward?: Forwarding;
};

/** A message on its way: where it goes, its words and files, and when it was
 * sent, by this device's clock; when a page last began to send it again, and
 * why the server took neither it nor its words as a draft. */
export type Unanswered = {
  channel: string; thread: string; broadcast: boolean; text: string; blocks?: string; files?: SentFile[]; at: number; going?: number; refused?: string;
};

const NAME = "leafen-messenger-unanswered-sends";
// How long after it was written one still goes by itself. Later, its writer
// may have forgotten it: they say whether it goes.
const BY_ITSELF_MS = 10 * 60_000;
// How long one begun by a page that then closed is taken to be on its way.
const ON_ITS_WAY_MS = 60_000;

// Whether a moment is no longer ago than that — one to come is as if long ago: the clock was set back.
const within = (moment: number | undefined, ms: number) => moment !== undefined && Date.now() >= moment && Date.now() - moment <= ms;

/** The account signed in now. */
export const signedIn = (): string => loadSession()?.user.id ?? "";

/** Whether a message still goes to the server by itself. */
export const goesByItself = (sent: Unanswered): boolean => !sent.refused && within(sent.at, BY_ITSELF_MS);

/** Keeps a message by its ID until the server answers it; whether it is kept. */
export function holdSend(by: string, client: string, sent: Unanswered): Promise<boolean> {
  return by ? changeWritten<Unanswered>(NAME, by, (all) => void (all[client] = sent)) : Promise.resolve(false);
}

/** An account's messages here, in the order they were sent. */
export async function leftUnanswered(by: string): Promise<[client: string, sent: Unanswered][]> {
  return by ? Object.entries(await readWritten<Unanswered>(NAME, by)).sort(([, a], [, b]) => a.at - b.at) : [];
}

// Changes one that is still here — null takes it away, itself leaves it as it is —; whether it was changed.
async function change(by: string, client: string, how: (sent: Unanswered) => Unanswered | null): Promise<boolean> {
  let changed = false;
  await changeWritten<Unanswered>(NAME, by, (all) => {
    const sent = all[client];
    const next = sent && how(sent);
    if (!sent || next === sent) return;
    changed = true;
    if (next) all[client] = next;
    else delete all[client];
  });
  return changed;
}

/** Lets go of a message the server has, or whose words are elsewhere. */
export const letGoOfSend = (by: string, client: string) => change(by, client, () => null);

/** Takes a message away to be sent no more, unless a page is sending it now. */
export const dropSend = (by: string, client: string) => change(by, client, (sent) => (within(sent.going, ON_ITS_WAY_MS) ? sent : null));

/** Takes one the server refused to give its words back to their box, unless another tab sends it or has given them back: it stays here as refused until they are kept there. */
export const takeBack = (by: string, client: string, why: string) =>
  change(by, client, (sent) => (sent.refused || within(sent.going, ON_ITS_WAY_MS) ? sent : { ...sent, refused: why }));

/** Begins to send one again; not one deleted in another tab, nor one too old by now. */
export const beginSend = (by: string, client: string) => change(by, client, (sent) => (goesByItself(sent) ? { ...sent, going: Date.now() } : sent));

/** One begun had no answer: it waits. */
export const stillWaits = (by: string, client: string) => change(by, client, (sent) => ({ ...sent, going: undefined }));

/** The server refused it: whether this tab is the first told so, which gives its words back. */
export const refuseSend = (by: string, client: string, why: string) => change(by, client, (sent) => (sent.refused ? sent : { ...sent, going: undefined, refused: why }));

/** Its writer says that it goes after all. */
export const sendAnew = (by: string, client: string) => change(by, client, (sent) => ({ ...sent, at: Date.now(), going: undefined, refused: undefined }));

// One browser's tabs hear of what another did with a message left here — with
// the message itself where it is sent or deleted, its words nobody's draft any more.
const tabs = typeof BroadcastChannel === "function" ? new BroadcastChannel(NAME) : null;
export const tellTabs = (gone?: Unanswered) => tabs?.postMessage(gone ?? null);
export function onTabsTold(hear: (gone: Unanswered | null) => void): () => void {
  const told = (event: MessageEvent<Unanswered | null>) => hear(event.data);
  tabs?.addEventListener("message", told);
  return () => tabs?.removeEventListener("message", told);
}
