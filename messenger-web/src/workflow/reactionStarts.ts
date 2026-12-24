// The workflows a reaction starts, by the channels they watch and the emojis:
// said where a reaction is picked and on one put there, so nobody starts one
// without knowing. Kept from the last list of workflows read (useSlash.ts).
import { listed } from "../namesSaid";
import type { Words } from "../words";
import type { WorkflowObject } from "../workflowsWire.generated";

let starts: { title: string; channels: Set<string>; emojis: Set<string> }[] = [];

export function noteReactionStarts(workflows: Pick<WorkflowObject, "title" | "reacts">[]) {
  starts = workflows.flatMap(({ title, reacts }) => (reacts ? [{ title, channels: new Set(reacts.channels), emojis: new Set(reacts.emojis) }] : []));
}

/** The names of those an emoji starts in a channel, whatever its skin tone. */
const startedBy = (channel: string | undefined, emoji: string): string[] => {
  const name = emoji.replace(/^:|:$/g, "").split("::")[0]!;
  return channel ? starts.flatMap((one) => (one.channels.has(channel) && one.emojis.has(name) ? [one.title] : [])) : [];
};

/** That an emoji starts workflows in a channel, in words; "" where it starts none. */
export function startsSaid(t: Words, channel: string | undefined, emoji: string): string {
  const names = startedBy(channel, emoji);
  return names.length > 0 ? t("reactionStarts", { workflow: listed(names) }) : "";
}
