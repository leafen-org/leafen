// The code channels a message was the start of, as the Web API's message
// carries them: an attachment each (agent_channel_unfurl), and a line under its
// words (a context block, its ID the channel's after ORIGIN_STATUS) — drawn
// together by CodeChannelCard.tsx, apart from what an app drew.

/** The card's attachment, as Slack's agent_channel_unfurl; its name is empty to whoever doesn't read the channel. */
export type CodeChannel = { channel_id: string; channel_name: string; is_private?: boolean; agent_bot_user_id?: string; joinable_from_channel_id?: string };

/** The block a code channel's origin message is given, its channel's ID after it. */
export const ORIGIN_STATUS = "agent_channel_origin_status_";

type Block = { type?: string; block_id?: string; elements?: { type?: string; text?: string }[] };
const isStatus = (block: unknown) => typeof (block as Block)?.block_id === "string" && (block as Block).block_id!.startsWith(ORIGIN_STATUS);

/** A message's blocks but its code channels' lines, which this card draws. */
export const withoutOrigin = (blocks: unknown): unknown => (Array.isArray(blocks) && blocks.some(isStatus) ? blocks.filter((block) => !isStatus(block)) : blocks);

/** The code channels a message's attachments name. */
export function codeChannelsOf(attachments: unknown): CodeChannel[] | undefined {
  const found = (Array.isArray(attachments) ? attachments : []).map((one) => one?.agent_channel_unfurl as CodeChannel | undefined).filter((one) => one?.channel_id);
  return found.length ? (found as CodeChannel[]) : undefined;
}
