// Sending a message with files, as Slack's files.completeUploadExternal, and
// one that forwards others: what was put in the box beside its words, the words
// (and rich text) with it, in a conversation or a thread there. It stands there from the press on, its
// pictures as the box showed them, until the server's message takes its place,
// known by the ID given it here, and is kept on this device until the server
// answers, as any sent is (outgoing.ts). Answers what went wrong, null when
// it went, or goes on from where it is kept.
import { randomUUID } from "@leafen/shared-web/browserCrypto";

import { noteSending } from "./lastSent";
import type { ShownFile } from "./MessageFiles";
import { deliver, noAnswer, rowGone, whyNotSent } from "./outgoing";
import type { ShownMessage } from "./Message";
import type { RawMessage } from "./raw";
import type { SentFile } from "./unansweredSends";
import { forwardedIn, partsOf } from "./waitingFiles";
import { setWaitingRows, type Waiting } from "./waitingRows";

export type { SentFile, ShownFile };

let going: Waiting[] = [];
const change = (next: Waiting[]) => setWaitingRows("files", (going = next));

// What hears the server's message for one sent here, as it answers.
let posted: ((to: { channel: string; thread?: string }, message: RawMessage) => void) | null = null;
export function onFilesPosted(hear: typeof posted) {
  posted = hear;
}

/** The pictures sent from this page, by their files' IDs, as they are here: shown on without being fetched. */
export const picturesHere = new Map<string, string>();

// One with no answer may have gone all the same: its files go again under the ID they went under.
const unsure = new Map<string, string>();

// A file on its way as a message shows it where there is no picture of it here.
const shownKept = ({ id, name, size, title, alt_txt }: SentFile): ShownFile => ({
  id, name, size, title, alt: alt_txt ?? "", url: picturesHere.get(id) ?? "", mimetype: picturesHere.has(id) ? "image/png" : "", download: "", user: "", link: "",
});

/** What a message on its way goes with, as its row shows it: its files, and the messages it forwards. */
export function shownWith(sent: SentFile[] | undefined, shown = partsOf(sent).files.map(shownKept)): Pick<ShownMessage, "files" | "shared"> {
  const shared = forwardedIn(sent);
  return { ...(shown.length > 0 && { files: shown }), ...(shared.length > 0 && { shared }) };
}

/** broadcast: a thread's reply said in its conversation too. */
export async function sendFiles(
  channel: string, thread: string | undefined, text: string, blocks: string | undefined, files: SentFile[], shown?: ShownFile[], broadcast = false,
): Promise<string | null> {
  // Files go once, whatever is said with them; a message may be forwarded again with other words.
  const same = [...files.map((file) => file.id), ...(files.every((file) => file.forward) ? [channel, thread, text] : [])].join();
  const client = unsure.get(same) ?? randomUUID();
  unsure.delete(same);
  for (const file of shown ?? []) if (file.mimetype.startsWith("image/")) picturesHere.set(file.id, file.url);
  const at = Date.now(), seen = shownWith(files, shown);
  const message = {
    ts: (at / 1000).toFixed(6), client, sending: true, user: "", name: "", text, blocks: blocks ? JSON.parse(blocks) : undefined, ...seen,
    ...(thread ? { thread } : {}), ...(broadcast ? { subtype: "thread_broadcast" } : {}),
  };
  change([...going, { client, channel, thread: thread ?? "", broadcast, message }]);
  // A conversation's own message is the one unsent by now, a thread's reply none.
  const heard = thread ? undefined : noteSending({ channel, text, blocks, files, shown: seen.files, at });
  const on = deliver(client, { channel, thread: thread ?? "", broadcast, text, blocks, files, at });
  const answer = await on.answer;
  const sent = answer.ok ? (answer.message as RawMessage | undefined) : undefined;
  if (sent) posted?.({ channel, thread }, sent);
  heard?.(sent?.ts ?? null);
  const told = await on.settled;
  if (!told.ok && !told.elsewhere && noAnswer(told.error)) unsure.set(same, client);
  rowGone(told, () => change(going.filter((one) => one.client !== client)));
  return whyNotSent(told);
}
