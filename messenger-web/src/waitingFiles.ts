// The files that wait to go with what is written, as a box, its draft and a
// message scheduled with them hold them (internal/messenger/files_waiting.go):
// uploads yet to be made files, files there are already, canvases and lists put
// in from the file window (FileAttach.tsx), which show as their cards alone and
// go as their links, each on a line of its own after the words, and the
// messages it forwards (internal/messenger/forwards.go), each by its card.
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { canvasPath, listPath, teamHere } from "./address";
import type { WaitingForward } from "./draftsWire.generated";
import { joinWords } from "./joinedWords";
import type { SharedOriginal } from "./Message";
import { richBlocks, toText, type RichElement } from "./richtext";
import { sharedOf } from "./sharedOriginals";
import type { SentFile } from "./unansweredSends";

/** A file waiting in a draft or a scheduled message, as the server keeps it. */
export type WaitingFile = {
  id: string;
  name: string;
  size: number;
  title?: string;
  // What a picture shows, in words.
  alt_txt?: string;
  media?: { subtype: string; duration_ms: number; audio_wave_samples: number[] };
  thumb?: string;
  // What a canvas or a list is, which goes as its link.
  given?: "canvas" | "list";
  // One there was already, another's perhaps.
  picked?: boolean;
  // Its kind, and where its bytes are.
  mimetype?: string;
  url?: string;
  // Not a file but a message to forward: its ID is where that stands (forwardID).
  forward?: Forwarding;
};
/** What is known of a message to forward: its card — none where it was
 * deleted since, or can't be read any more — and whether it has files, which go
 * with it. */
export type Forwarding = { card?: SharedOriginal; files?: boolean };

// A message to forward by where it stands, as the ID of what waits in a box.
const forwardID = ({ channel_id, ts }: WaitingForward) => `${channel_id}/${ts}`;
const standsAt = (id: string): WaitingForward => ({ channel_id: id.split("/")[0] ?? "", ts: id.split("/")[1] ?? "" });

/** What waits in a draft or a scheduled message, as the server answers it. */
export const waitingIn = (raw: { files?: unknown[]; forwards?: WaitingForward[] }): WaitingFile[] => [
  ...((raw.files as WaitingFile[] | undefined) ?? []),
  ...(raw.forwards ?? []).map((one) => {
    const card = sharedOf(one.attachments, [])[0];
    return { id: forwardID(one), name: card?.authorName || one.ts, size: 0, forward: { ...(card && { card }), ...(Array.isArray(one.attachments?.[0]?.files) && { files: true }) } };
  }),
];

/** Those among them that go beside the words, as a message takes them: the files, and the messages forwarded. */
export const goingFiles = (files: WaitingFile[]): SentFile[] =>
  files.filter((one) => !one.given).map(({ id, name, size, title, alt_txt, media, thumb, forward }) => ({
    id, name, size, title: title || name, ...(alt_txt && { alt_txt }), ...(media && { media }), ...(thumb && { thumb }), ...(forward && { forward }),
  }));

/** Whether files are shared as they go: their own, or a forwarded message's. */
export const sharesFiles = (files: WaitingFile[]): boolean => files.some((one) => (one.forward ? one.forward.files : !one.given));

/** The files among what goes, and the messages it forwards, as the methods name them. */
export const partsOf = <One extends { id: string; forward?: Forwarding }>(files: One[] = []): { files: One[]; forwards: WaitingForward[] } => ({
  files: files.filter((one) => !one.forward), forwards: files.filter((one) => one.forward).map((one) => standsAt(one.id)),
});

/** The messages what goes forwards, as they show in it. */
export const forwardedIn = (files: SentFile[] = []): SharedOriginal[] => files.flatMap((one) => one.forward?.card ?? []);

/** All of them as chat.scheduleMessage takes them, nothing where there are none. */
export const waitingArgs = (all: WaitingFile[]): { files?: string; forwards?: string } => {
  const { files, forwards } = partsOf(all);
  return {
    ...(files.length > 0 && { files: JSON.stringify(files.map((one) => (one.given ? { id: one.id } : goingFiles([one])[0]))) }),
    ...(forwards.length > 0 && { forwards: JSON.stringify(forwards) }),
  };
};

/** All of them as a draft keeps them, in place of those it has. */
export const keptArgs = (all: WaitingFile[]): { files: string; forwards: string } => {
  const { files, forwards } = partsOf(all);
  return { files: JSON.stringify(files), forwards: JSON.stringify(forwards) };
};

const addressOf = (one: WaitingFile) => `${linkOrigin()}${(one.given === "list" ? listPath : canvasPath)(teamHere(), one.id)}`;

/** The words of what is written with the links of the canvases and lists waiting beside it after them. */
export const withGiven = (words: RichElement[], files: WaitingFile[]): RichElement[] =>
  files.filter((one) => one.given).reduce((all, one) => joinWords(all, [{ type: "rich_text_section", elements: [{ type: "link", url: addressOf(one) }] }]), words);

/** The same of words kept as text and blocks. */
export function saidWithGiven(text: string, blocks: string | undefined, files: WaitingFile[]): { text: string; blocks?: string } {
  if (!files.some((one) => one.given)) return { text, ...(blocks ? { blocks } : {}) };
  const kept = blocks ? richBlocks(JSON.parse(blocks)).flatMap((block) => block.elements) : [];
  const words = kept.length || !text.trim() ? kept : [{ type: "rich_text_section" as const, elements: [{ type: "text" as const, text }] }];
  const all = withGiven(words, files);
  return { text: toText(all), blocks: JSON.stringify([{ type: "rich_text", elements: all }]) };
}
