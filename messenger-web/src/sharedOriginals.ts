// The messages a message forwards, from the Web API's share attachments: whose
// each is, where and when it was written, what it says, and what it forwarded
// in turn.
import type { SharedOriginal } from "./Message";
import type { ShownFile } from "./MessageFiles";

type Card = Record<string, unknown>;
const cardsIn = (attachments: unknown): Card[] => (Array.isArray(attachments) ? (attachments as Card[]).filter((one) => one?.is_share === true) : []);
const filesOn = (card: Card) => new Set(Array.isArray(card.files) ? (card.files as { id?: string }[]).map((file) => String(file.id)) : []);

/** The messages a message's attachments carry, their files those of the message (files) each names. */
export function sharedOf(attachments: unknown, files: ShownFile[]): SharedOriginal[] {
  return cardsIn(attachments).map((share) => {
    const blocks = Array.isArray(share.message_blocks) ? (share.message_blocks[0] as { message?: { blocks?: unknown } })?.message?.blocks : undefined;
    const carried = sharedOf(share.attachments, files);
    return {
      channelID: String(share.channel_id ?? ""),
      channelName: typeof share.channel_name === "string" ? share.channel_name : undefined,
      ts: String(share.ts ?? ""),
      author: String(share.author_id ?? ""),
      authorName: String(share.author_name ?? ""),
      text: String(share.text ?? ""),
      blocks,
      private: share.is_private === true,
      files: files.filter((file) => filesOn(share).has(file.id)),
      ...(carried.length > 0 && { carried }),
    };
  });
}

/** The files shown with a message forwarded, not again with the one that forwards it. */
export function shownInShares(attachments: unknown): Set<string> {
  return new Set(cardsIn(attachments).flatMap((one) => [...filesOn(one), ...shownInShares(one.attachments)]));
}
