// The bots among the people read, by their IDs as bots (B…): a message an
// app posted under another name says no one wrote it, only which bot it came
// by, and is drawn with that bot's picture where it was given none.
const bots = new Map<string, string>();

/** Keeps which of some people read are whose bots. */
export function keepBots(people: { id: string; profile?: { bot_id?: string } }[]) {
  for (const one of people) if (one.profile?.bot_id) bots.set(one.profile.bot_id, one.id);
}

/** The person a bot is, "" for one not read. */
export const personOfBot = (bot?: string): string => (bot ? (bots.get(bot) ?? "") : "");
