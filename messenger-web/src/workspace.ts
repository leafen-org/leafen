// What the messenger reads of its workspace on opening and when it changes:
// its people's names, the conversations the reader sees, and what waits
// unread in them.
import { readMyPrefs } from "./myPrefs";
import { callMethod, list } from "./api";
import { readEvery } from "./every";
import { keepBots } from "./botPeople";
import { keepOutsiders } from "./outsiders";
import { keepMentionNames, setNameRules, shownName } from "./quick";
import type { Counts, RawChannel } from "./raw";
import { readPeople } from "./readPeople";

type Person = { id: string; name?: string; real_name?: string; deleted?: boolean; is_bot?: boolean; is_external?: boolean; profile?: { bot_id?: string } };

/** Who is no one to pick or talk to: those who left, and the bots. */
export type Gone = Map<string, "left" | "bot">;

// The page's first reading takes the preferences its screens asked for as it opened.
let first = true;

// Null when any of it couldn't be read: a failure is never an empty workspace.
export async function readWorkspace(): Promise<{
  names: Record<string, string>;
  gone: Gone;
  channels: RawChannel[];
  waiting: Counts;
  calling: Counts;
} | null> {
  const mine = readMyPrefs(first);
  first = false;
  const [users, conversations, counts, prefs] = await Promise.all([
    readPeople<Person>(),
    // Archived channels too: one opened from the channel browser is shown as
    // archived; the sidebar leaves them out but for the one open.
    readEvery<RawChannel>("conversations.list", "channels", { types: "public_channel,private_channel,im,mpim" }),
    callMethod("client.counts"),
    // How names show (quick.ts), before they are written.
    callMethod("team.prefs.get"),
    // …and the reader's own choice of them (myPrefs.ts keeps it).
    mine,
  ]);
  if (prefs.ok) setNameRules(prefs.prefs as Record<string, unknown>);
  if (!users.ok || !conversations.ok || !counts.ok) return null;
  const people = users.items;
  // Every name, a departed person's too, for the messages they left; who
  // has left (deleted) or is a bot is no one to pick or talk to.
  const names: Record<string, string> = {};
  const gone: Gone = new Map();
  keepMentionNames(people);
  keepOutsiders(people);
  keepBots(people);
  for (const user of people) {
    names[user.id] = shownName(user);
    if (user.deleted || user.is_bot) gone.set(user.id, user.is_bot ? "bot" : "left");
  }
  return { names, gone, channels: conversations.items, ...countsOf(counts) };
}

// What waits unread in each conversation, and what calls on the reader there.
function countsOf(counts: Parameters<typeof list>[0]): { waiting: Counts; calling: Counts } {
  const waiting: Counts = {};
  const calling: Counts = {};
  for (const field of ["channels", "ims", "mpims"]) {
    for (const count of list<{ id: string; unread_count?: number; mention_count?: number }>(counts, field) ?? []) {
      waiting[count.id] = count.unread_count ?? 1;
      calling[count.id] = count.mention_count ?? 0;
    }
  }
  return { waiting, calling };
}

/** The counts alone, null when they couldn't be read. */
export async function readCounts(): Promise<{ waiting: Counts; calling: Counts } | null> {
  const counts = await callMethod("client.counts");
  return counts.ok ? countsOf(counts) : null;
}
