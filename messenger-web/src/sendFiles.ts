// Sending a message with files, as Slack's files.completeUploadExternal:
// the files put in the box, its words (and rich text) with them, in a
// conversation or a thread there. It stands there from the press on, its
// pictures as the box showed them, until the server's message takes its place,
// known by the ID given it here, and is kept on this device until the server
// answers, as any sent is (outgoing.ts). Answers what went wrong, null when
// it went, or goes on from where it is kept.
import type { ShownFile } from "./MessageFiles";
import { deliver, noAnswer, rowGone, whyNotSent } from "./outgoing";
import type { RawMessage } from "./raw";
import type { SentFile } from "./unansweredSends";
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

/** A file on its way as a message shows it where there is no picture of it here. */
export const shownKept = ({ id, name, size, title, alt_txt }: SentFile): ShownFile => ({
  id, name, size, title, alt: alt_txt ?? "", url: picturesHere.get(id) ?? "", mimetype: picturesHere.has(id) ? "image/png" : "", download: "", user: "", link: "",
});

export async function sendFiles(channel: string, thread: string | undefined, text: string, blocks: string | undefined, files: SentFile[], shown?: ShownFile[]): Promise<string | null> {
  const same = files.map((file) => file.id).join();
  const client = unsure.get(same) ?? crypto.randomUUID();
  unsure.delete(same);
  for (const file of shown ?? []) if (file.mimetype.startsWith("image/")) picturesHere.set(file.id, file.url);
  const at = Date.now(), seen = shown ?? files.map(shownKept);
  const message = { ts: (at / 1000).toFixed(6), client, sending: true, user: "", name: "", text, blocks: blocks ? JSON.parse(blocks) : undefined, files: seen, ...(thread ? { thread } : {}) };
  change([...going, { client, channel, thread: thread ?? "", broadcast: false, message }]);
  const on = deliver(client, { channel, thread: thread ?? "", broadcast: false, text, blocks, files, at });
  const answer = await on.answer;
  if (answer.ok && answer.message) posted?.({ channel, thread }, answer.message as RawMessage);
  const told = await on.settled;
  if (!told.ok && !told.elsewhere && noAnswer(told.error)) unsure.set(same, client);
  rowGone(told, () => change(going.filter((one) => one.client !== client)));
  return whyNotSent(told);
}
